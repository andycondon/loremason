package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/margin"
	"github.com/andycondon/loremason/internal/registry"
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
			res, err := check.Run(w.Root, registry.Load(), w.Config.Allow)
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
// problems under it, the chain's own problems, and the result.
func printMargin(out io.Writer, r margin.Report) {
	n := r.Chain.Node
	fmt.Fprintf(out, "%s  chain  -  %s\ncurrent  %s\n\n", n.ID, n.Fields.Text("title"), r.Chain.Current.Raw)
	var wl, wr, wt int
	for _, s := range r.Steps {
		wl = max(wl, len(localID(s)))
		wr = max(wr, len(s.Element.Role.String()))
		wt = max(wt, len(stepTitle(s)))
	}
	for _, s := range r.Steps {
		fmt.Fprintf(out, "  %-*s  %-*s  %-*s  %s\n", wl, localID(s), wr, s.Element.Role, wt, stepTitle(s), stepFigures(s))
		word := "NOT CHECKED: "
		if s.Status == margin.Short {
			word = "SHORT: "
		}
		if s.Status != margin.Pass {
			for _, p := range s.Problems {
				fmt.Fprintf(out, "      %s%s\n", word, p.Text)
			}
		}
	}
	for _, p := range r.Problems {
		fmt.Fprintf(out, "NOT CHECKED: %s\n", p.Text)
	}
	fmt.Fprintf(out, "\nresult: %s\n", resultLine(r))
}

func localID(s margin.Step) string   { return s.Element.Node.Fields.Text("id") }
func stepTitle(s margin.Step) string { return s.Element.Node.Fields.Text("title") }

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
		needs := "?"
		if e.Voltage != nil {
			needs = e.Voltage.Raw
		}
		return fmt.Sprintf("%s reaches it  needs %s (%s)  %s", quantity(s.In), needs, s.How, current(s))
	}
	return current(s)
}

// resultLine writes the result and the elements that decided it.
func resultLine(r margin.Report) string {
	var short, unchecked []string
	for _, s := range r.Steps {
		name := fmt.Sprintf("%s (%s)", localID(s), stepTitle(s))
		switch s.Status {
		case margin.Short:
			short = append(short, name)
		case margin.NotChecked:
			unchecked = append(unchecked, name)
		}
	}
	switch r.Result {
	case margin.Pass:
		return "pass"
	case margin.Short:
		out := "short at " + strings.Join(short, ", ")
		if len(unchecked) > 0 {
			out += "; not checked: " + strings.Join(unchecked, ", ")
		}
		return out
	}
	out := "not checked"
	if len(unchecked) > 0 {
		out += ": " + strings.Join(unchecked, ", ")
	}
	return out
}
