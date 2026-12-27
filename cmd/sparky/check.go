package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/vcs"
	"github.com/andycondon/loremason/internal/words"
	"github.com/andycondon/loremason/packs/sparky/circuit"
	"github.com/andycondon/loremason/packs/sparky/kicad"
)

var checkCmd = &cli.Command{
	Name:    "check",
	Summary: "check a board's intended circuit against the records, and its drawing against both",
	Args:    []string{"schematic"},
	Detail: "With --swap it then says whether a part swap is finished. It reads the list of matched\n" +
		"pins beside the schematic (board.kicad_sch has it in board.swap.yaml), and compares the\n" +
		"intended circuit with the one last committed: the text at HEAD in the repository that the\n" +
		"file is in, so what is staged or only on disk doesn't count. It exits 0 only when the\n" +
		"swap is finished.",
	Setup: func(fs *flag.FlagSet) cli.Action {
		swap := fs.Bool("swap", false, "also say whether a part swap is finished, against the last committed intended circuit")
		return func(env *cli.Env, args []string) error {
			r, res, err := judge(env, args[0])
			if err != nil {
				return err
			}
			// Read before anything is printed: without the list or the earlier
			// circuit there is no swap to report on.
			var matches circuit.Matches
			var before vcs.Committed
			if *swap {
				if matches, err = circuit.ReadMatches(args[0]); err != nil {
					return err
				}
				if before, err = vcs.LastCommitted(r.Circuit.Path); err != nil {
					return fmt.Errorf("a swap is checked against the last committed intended circuit: %w", err)
				}
			}
			// With a fault the drawing isn't read: its pins and its parts'
			// records can't be looked up until the file is right.
			var differences []string
			var records circuit.Records
			if len(r.Faults) == 0 {
				drawing, err := kicad.Read(context.Background(), args[0])
				if err != nil {
					return err
				}
				differences = circuit.Compare(r, drawing)
				records = circuit.CompareRecords(r, drawing)
			}
			printCheck(env.Stdout, r, differences, records)
			if *swap {
				s := circuit.CheckSwap(circuit.Parse(before.Text), r, matches, res.Graph)
				printSwap(env.Stdout, before, matches, s, differences, records)
				if !s.Finished(differences, records) {
					return cli.ErrFailed
				}
				return nil
			}
			if len(r.Faults) > 0 || len(differences) > 0 || len(records.Differences) > 0 {
				return cli.ErrFailed
			}
			return nil
		}
	},
}

// judge reads the intended circuit beside schematic and judges it against the
// workspace's records.
func judge(env *cli.Env, schematic string) (circuit.Report, *check.Result, error) {
	var none circuit.Report
	// Read first, so a missing file is reported without a workspace.
	c, err := circuit.Read(schematic)
	if err != nil {
		return none, nil, err
	}
	w, err := open(env)
	if err != nil {
		return none, nil, err
	}
	res, err := check.Run(w.Root, types(), w.Config.Allow)
	if err != nil {
		return none, nil, err
	}
	return circuit.Check(c, res.Graph, res.Broken()), res, nil
}

// printCheck writes the report: the file that was read, then each fault with
// its line, or the two comparisons of the drawing, then the result. The first
// comparison is with the intended circuit, and ends with the parts whose pins
// aren't checked by name. The second is with the records, its differences and
// then its warnings. With a fault the drawing was compared with neither.
func printCheck(out io.Writer, r circuit.Report, differences []string, records circuit.Records) {
	fmt.Fprintf(out, "intended circuit  %s\n", r.Circuit.Path)
	faulted := len(r.Faults) > 0
	if faulted {
		fmt.Fprintln(out)
		for _, f := range r.Faults {
			fmt.Fprintf(out, "line %d: %s\n", f.At, f.Text)
		}
	} else {
		fmt.Fprintf(out, "\nthe drawing against the intended circuit:\n")
		for _, d := range differences {
			fmt.Fprintln(out, d)
		}
		if len(differences) == 0 {
			fmt.Fprintln(out, "no differences")
		}
	}
	if len(r.ByNumber) > 0 {
		fmt.Fprintln(out)
		for _, p := range r.ByNumber {
			fmt.Fprintf(out, "%s's pins aren't checked by name: %s\n", p.Part, p.Why)
		}
	}
	if !faulted {
		fmt.Fprintf(out, "\nthe drawing against the records (part numbers, datasheet links and footprints):\n")
		for _, d := range records.Differences {
			fmt.Fprintln(out, d)
		}
		if len(records.Differences) == 0 {
			fmt.Fprintln(out, "no differences")
		}
		for _, w := range records.Warnings {
			fmt.Fprintf(out, "warning: %s\n", w)
		}
	}
	fmt.Fprintf(out, "\nresult: %s\n", checkResult(len(r.Faults), len(differences), records))
}

// printSwap writes what --swap adds after printCheck's report: the list, the
// commit that the earlier circuit is from, each match, the faults, the connected
// old pins that nothing replaces, and the result.
func printSwap(out io.Writer, before vcs.Committed, m circuit.Matches, s circuit.Swap, differences []string, records circuit.Records) {
	fmt.Fprintf(out, "\nlist of matched pins  %s\n", m.Path)
	fmt.Fprintf(out, "intended circuit from before the swap  commit %s, %s, by %s: %s\n",
		before.Hash, before.Date, before.Author, before.Subject)
	if len(m.Pins) > 0 {
		fmt.Fprintln(out)
		for _, p := range m.Pins {
			fmt.Fprintf(out, "%s replaces %s\n", p.New, p.Old)
		}
	}
	if len(s.Faults) > 0 {
		fmt.Fprintf(out, "\nthe swap's faults:\n")
		for _, f := range s.Faults {
			fmt.Fprintln(out, f)
		}
	}
	if len(s.Dropped) > 0 {
		fmt.Fprintf(out, "\nto review, not faults: connected old pins that no new pin replaces:\n")
		for _, d := range s.Dropped {
			fmt.Fprintln(out, d)
		}
	}
	fmt.Fprintf(out, "\nswap result: %s\n", swapResult(s, differences, records))
}

// swapResult says in one line whether the swap is finished, and if not, why not.
func swapResult(s circuit.Swap, differences []string, records circuit.Records) string {
	if s.Finished(differences, records) {
		return "the swap is finished"
	}
	if n := len(s.Faults); n > 0 {
		return "the swap fails, with " + words.Plural(n, "fault")
	}
	var failed []string
	if len(differences) > 0 {
		failed = append(failed, "the intended circuit")
	}
	if len(records.Differences) > 0 {
		failed = append(failed, "the records")
	}
	return "the swap isn't finished: the drawing doesn't pass the comparison with " + strings.Join(failed, " or with ")
}

// checkResult says in one line what the check found: the faults, or an answer
// for each of the two comparisons and the number of warnings.
func checkResult(faults, differences int, records circuit.Records) string {
	if faults > 0 {
		fixed := "they are"
		if faults == 1 {
			fixed = "it is"
		}
		return fmt.Sprintf("%s in the intended circuit; the drawing wasn't compared with it or with the records, and will be once %s fixed",
			words.Plural(faults, "fault"), fixed)
	}
	intended := "the drawing has the same parts and connects the same pins as the intended circuit, " +
		"with the same values where the circuit gives them"
	if differences > 0 {
		intended = words.Plural(differences, "difference") + " between the drawing and the intended circuit"
	}
	recorded := "no differences from the records"
	if n := len(records.Differences); n > 0 {
		recorded = words.Plural(n, "difference") + " from the records"
	}
	if n := len(records.Warnings); n > 0 {
		recorded += ", " + words.Plural(n, "warning")
	}
	return intended + "; " + recorded
}
