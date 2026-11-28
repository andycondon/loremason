package main

import (
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/registry"
)

var recheckCmd = &cli.Command{
	Name:    "recheck",
	Summary: "show what changed in a link's target, or record that the link still holds",
	Args:    []string{"record", "target"},
	Setup: func(fs *flag.FlagSet) cli.Action {
		reason := fs.String("m", "", "why the links still hold; writes the evidence and re-pins them")
		return func(env *cli.Env, args []string) error {
			w, err := open(env)
			if err != nil {
				return err
			}
			res, err := check.Run(w.Root, registry.Load())
			if err != nil {
				return err
			}
			rec, err := res.Graph.Lookup(args[0])
			if err != nil {
				return err
			}
			target, err := res.Graph.Lookup(args[1])
			if err != nil {
				return err
			}
			edges := rec.LinksTo(target)
			// Plan with a stand-in for the evidence, to learn before writing
			// anything whether there's a re-check to make and it can hold.
			if _, err := pinning.Recheck(edges, graph.Ref{Name: "ev_pending"}); err != nil {
				if err == pinning.ErrNoConcern {
					return fmt.Errorf("the link from %s to %s needs no re-check", rec.ID, target.ID)
				}
				return err
			}
			if *reason == "" {
				for _, e := range edges {
					if e.Concerns() != 0 {
						printChange(env.Stdout, e)
					}
				}
				return nil
			}
			typ, err := registry.Load().Find("evidence")
			if err != nil {
				return err
			}
			now := time.Now()
			clean, err := graph.CleanTitle(fmt.Sprintf("Re-check of %s against %s@r%d", rec.ID, target.ID, target.Current().Rev))
			if err != nil {
				return err
			}
			actv, err := attachSession(env, w, typ, now)
			if err != nil {
				return err
			}
			rel, err := graph.Create(w.Root, typ, clean, now, graph.CreateOptions{GeneratedBy: actv, About: []string{rec.ID}, Body: *reason})
			if err != nil {
				return err
			}
			path := filepath.Join(w.Root, filepath.FromSlash(rel))
			plan, err := pinning.Recheck(edges, graph.Ref{Name: strings.TrimSuffix(filepath.Base(rel), ".md")})
			if err == nil {
				err = pinning.Apply(w.Root, plan)
			}
			if err != nil {
				return errorsJoin(err, os.Remove(path))
			}
			fmt.Fprintln(env.Stdout, path)
			for _, a := range plan.Actions {
				fmt.Fprintln(env.Stdout, a)
			}
			return nil
		}
	},
}

// errorsJoin is err, noting a failure to clean up after it.
func errorsJoin(err, cleanup error) error {
	if cleanup != nil {
		return fmt.Errorf("%w (and the evidence couldn't be removed: %v)", err, cleanup)
	}
	return err
}

// printChange prints what a re-check of the link needs to judge.
func printChange(w io.Writer, e *graph.Edge) {
	c := e.Change()
	head := fmt.Sprintf("%s %s %s: %s", e.From.ID, e.Name, e.Target.ID, c.Concerns)
	if c.From > 0 && c.From < c.To {
		head += fmt.Sprintf(", pinned r%d, now r%d (%s)", c.From, c.To, changeKinds(c.Between))
	}
	fmt.Fprintln(w, head)
	switch {
	case c.Before != nil:
		printWording(w, fmt.Sprintf("r%d", c.From), c.Before)
		printWording(w, fmt.Sprintf("r%d", c.To), c.After)
	case c.Commit != "":
		fmt.Fprintf(w, "  r%d is in commit %s; see git diff %s -- %s\n", c.From, c.Commit, c.Commit, e.Target.File.Path)
	case c.From > 0 && c.From < c.To:
		fmt.Fprintf(w, "  r%d's text isn't in a commit; see git log -- %s\n", c.From, e.Target.File.Path)
	}
	if len(c.DoubtedBy) > 0 {
		fmt.Fprintln(w, "  doubted by:")
		for _, n := range c.DoubtedBy {
			fmt.Fprintf(w, "    %s  %s\n", n.ID, n.Fields.Text("title"))
		}
	}
}

// changeKinds says whether the revisions between were breaking: "breaking"
// for one, "r2 breaking, r3 non-breaking" for several.
func changeKinds(revs []graph.Revision) string {
	kind := func(r graph.Revision) string {
		if r.Breaking {
			return "breaking"
		}
		return "non-breaking"
	}
	if len(revs) == 1 {
		return kind(revs[0])
	}
	var parts []string
	for _, r := range revs {
		parts = append(parts, fmt.Sprintf("r%d %s", r.Rev, kind(r)))
	}
	return strings.Join(parts, ", ")
}

// printWording prints a revision's meaning fields, one line each by name.
func printWording(w io.Writer, rev string, fields map[string]record.Out) {
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		fmt.Fprintf(w, "  %s %s: %s\n", rev, name, strings.TrimSpace(fmt.Sprint(fields[name].Plain())))
	}
}
