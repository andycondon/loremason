package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/workspace"
	"github.com/andycondon/loremason/packs/sparky/circuit"
	"github.com/andycondon/loremason/packs/sparky/kicad"
)

var acceptCmd = &cli.Command{
	Name:    "accept",
	Summary: "show what a drawing would change in an intended circuit, and write it once approved",
	Args:    []string{"schematic"},
	Detail: "It writes only after a person types yes at a terminal, and it never changes the\n" +
		"schematic. A part that is new in the drawing needs its line of the bill of\n" +
		"materials, given with --line. It exits 0 when the file was written or there was\n" +
		"nothing to change, and 1 when changes weren't written.",
	Setup: func(fs *flag.FlagSet) cli.Action {
		lines := map[string]string{}
		given := []string{} // the --line values, in order
		fs.Func("line", "the BOM line of a new part, as `part=line`; may be repeated", func(s string) error {
			part, line, _ := strings.Cut(s, "=")
			if part == "" || line == "" || strings.Contains(line, "=") {
				return errors.New("give a part and its BOM line, such as R11=bom_3k7m2q")
			}
			if _, ok := lines[part]; ok {
				return fmt.Errorf("%s is given a BOM line twice", part)
			}
			lines[part] = line
			given = append(given, s)
			return nil
		})
		return func(env *cli.Env, args []string) error {
			r, res, err := judge(env, args[0])
			if err != nil {
				return err
			}
			if len(r.Faults) > 0 {
				printCheck(env.Stdout, r, nil, circuit.Records{})
				return cli.ErrFailed
			}
			drawing, err := kicad.Read(context.Background(), args[0])
			if err != nil {
				return err
			}
			p := circuit.Propose(r, drawing, lines, res.Graph, res.Broken())

			fmt.Fprintf(env.Stdout, "intended circuit  %s\n\n", r.Circuit.Path)
			if len(p.Blocked) > 0 {
				printBlocked(env.Stdout, p.Blocked, partWithoutLine(r.Circuit, drawing, lines))
				return cli.ErrFailed
			}
			if len(p.Changes) == 0 {
				fmt.Fprintln(env.Stdout, "nothing to accept: the drawing already matches the intended circuit")
				return nil
			}
			fmt.Fprintln(env.Stdout, "what accepting the drawing would change:")
			for _, c := range p.Changes {
				fmt.Fprintln(env.Stdout, c)
			}

			if !personCanApprove() {
				command, err := acceptCommand(args[0], given)
				if err != nil {
					return err
				}
				fmt.Fprintf(env.Stdout, "\nnothing was written: a person has to approve these changes, in a terminal of their own\n"+
					"that no agent started. To approve them, run this there:\n  %s\n",
					command)
				return cli.ErrFailed
			}
			fmt.Fprint(env.Stdout, "\nEverything shown is accepted at once, so a slip made in the same drawing would be\n"+
				"written too. Type yes to write these changes: ")
			yes := typedYes()
			fmt.Fprintln(env.Stdout)
			if !yes {
				fmt.Fprintln(env.Stdout, "nothing was written")
				return cli.ErrFailed
			}
			if err := circuit.Save(r.Circuit, p.Text); err != nil {
				return err
			}
			fmt.Fprintf(env.Stdout, "wrote %s; now run `sparky check %s`\n", r.Circuit.Path, workspace.ShellQuote(args[0]))
			return nil
		}
	},
}

// printBlocked writes why nothing can be accepted, and how to give a BOM line
// when missing, a new part's reference, isn't "".
func printBlocked(out io.Writer, blocked []string, missing string) {
	fmt.Fprintln(out, "nothing can be accepted yet:")
	for _, b := range blocked {
		fmt.Fprintln(out, b)
	}
	if missing != "" {
		fmt.Fprintf(out, "\ngive a new part its BOM line with --line, as in --line %s=<BOM line>\n", missing)
	}
}

// partWithoutLine is the first part that is new in the drawing and has no line
// in lines, or "".
func partWithoutLine(c circuit.Circuit, d circuit.Drawing, lines map[string]string) string {
	for _, p := range d.Parts {
		known := slices.ContainsFunc(c.Parts, func(q circuit.Part) bool { return q.Ref == p.Ref })
		if !known && lines[p.Ref] == "" {
			return p.Ref
		}
	}
	return ""
}

// acceptCommand is the command that was run, for a person to run in a fresh
// terminal: it goes to the current folder, and names the workspace when
// workspaceEnv does.
func acceptCommand(schematic string, lines []string) (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	words := []string{"cd", workspace.ShellQuote(dir), "&&"}
	if v := os.Getenv(workspaceEnv); v != "" {
		words = append(words, workspaceEnv+"="+workspace.ShellQuote(v))
	}
	words = append(words, program, "accept", workspace.ShellQuote(schematic))
	for _, l := range lines {
		words = append(words, "--line", workspace.ShellQuote(l))
	}
	return strings.Join(words, " "), nil
}
