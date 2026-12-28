package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/words"
	"github.com/andycondon/loremason/packs/sparky/margin"
)

var marginCmd = &cli.Command{
	Name:    "margin",
	Summary: "compute a chain's voltage and current margins, from the supply to each load",
	Args:    []string{"chain"},
	Setup: func(fs *flag.FlagSet) cli.Action {
		return func(env *cli.Env, args []string) error {
			w, err := open(env)
			if err != nil {
				return err
			}
			res, err := check.Run(w.Root, types(), w.Config.Allow)
			if err != nil {
				return err
			}
			c, err := margin.Find(res.Graph, args[0], res.Broken())
			if err != nil {
				return err
			}
			r := margin.Check(c)
			printMargin(env.Stdout, r)
			if r.Result != margin.Pass {
				return cli.ErrFailed
			}
			return nil
		}
	},
}

// printMargin writes the report: the chain, a line for each step with its
// problems and warnings under it, the chain's own problems, and the result.
func printMargin(out io.Writer, r margin.Report) {
	n := r.Chain.Node
	fmt.Fprintf(out, "%s\ncurrent  %s\n\n", words.RecordLine(n.ID, n.Kind.Name, n.Status(), n.Fields.Text("title")), orUnknown(r.Chain.Current.Raw))
	var wl, wr, wt int
	for _, s := range r.Steps {
		e := s.Element
		wl = max(wl, len(e.Node.Local))
		wr = max(wr, len(e.Role.String()))
		wt = max(wt, len(e.Title()))
	}
	for _, s := range r.Steps {
		e := s.Element
		fmt.Fprintf(out, "  %-*s  %-*s  %-*s  %s\n", wl, e.Node.Local, wr, e.Role, wt, e.Title(), stepFigures(s))
		for _, p := range s.Problems {
			fmt.Fprintf(out, "      %s\n", problemLine(p))
		}
		for _, w := range s.Warnings {
			fmt.Fprintf(out, "      WARNING: %s\n", w)
		}
	}
	for _, p := range r.Problems {
		fmt.Fprintf(out, "%s\n", problemLine(p))
	}
	fmt.Fprintf(out, "\nresult: %s\n", resultLine(r))
}

// problemLine writes a problem under its own status, such as "SHORT: …".
func problemLine(p margin.Problem) string {
	return strings.ToUpper(p.Status.String()) + ": " + p.Text
}

// orUnknown writes a value as written, or ? when it is empty.
func orUnknown(s string) string {
	if s == "" {
		return "?"
	}
	return s
}

// quantity writes a quantity, or ? when it isn't known.
func quantity(q *margin.Quantity) string {
	if q == nil {
		return "?"
	}
	return q.String()
}

// current writes the current through a step, with its rating when it has one.
func current(s margin.Step) string {
	out := "current " + quantity(s.Current)
	if s.Rating != nil {
		out += " of " + s.Rating.String()
	}
	return out
}

// stepFigures writes what follows a step's title: the numbers the check used.
func stepFigures(s margin.Step) string {
	e := s.Element
	switch e.Role {
	case margin.Supply:
		return fmt.Sprintf("%s  %s  %s", quantity(s.In), s.How, current(s))
	case margin.Series:
		return fmt.Sprintf("drop %s (%s)  leaves %s  %s", quantity(s.Drop), s.How, quantity(s.Out), current(s))
	case margin.Load:
		return fmt.Sprintf("%s  %s", loadFigures(s), current(s))
	}
	return current(s)
}

// loadFigures writes what reaches a load and what it needs: on its own rail,
// then in total when it gives a total. A load that gives only a total has no
// need or margin on its own rail to write.
func loadFigures(s margin.Step) string {
	e := s.Element
	out := quantity(s.In) + " reaches it"
	if e.Voltage != nil || e.Total == nil {
		needs := "?"
		if e.Voltage != nil {
			needs = e.Voltage.Raw
		}
		out += fmt.Sprintf("  needs %s (%s)  margin %s", needs, s.How, quantity(s.Margin))
	}
	if e.Total != nil {
		out += fmt.Sprintf("  %s in total reaches it  needs %s (%s)  margin %s", quantity(s.Total), e.Total.Raw, s.TotalHow, quantity(s.TotalMargin))
	}
	return out
}

// resultLine writes the result and the elements that decided it, and how many
// warnings there are when there are any.
func resultLine(r margin.Report) string {
	out := statusLine(r)
	if n := r.Warnings(); n > 0 {
		out += ", with " + words.Plural(n, "warning")
	}
	return out
}

// statusLine writes the result and the elements that decided it, without the
// warnings.
func statusLine(r margin.Report) string {
	var short, unchecked []string
	for _, s := range r.Steps {
		name := s.Element.Name()
		switch s.Status {
		case margin.Short:
			short = append(short, name)
		case margin.NotChecked:
			unchecked = append(unchecked, name)
		}
	}
	switch r.Result {
	case margin.Pass:
		return r.Result.String()
	case margin.Short:
		out := r.Result.String() + " at " + strings.Join(short, ", ")
		if len(unchecked) > 0 {
			out += "; not checked: " + strings.Join(unchecked, ", ")
		}
		return out
	}
	out := r.Result.String()
	if len(unchecked) > 0 {
		out += ": " + strings.Join(unchecked, ", ")
	}
	return out
}
