package main

import (
	"flag"
	"fmt"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/page"
	"github.com/andycondon/loremason/internal/workspace"
)

// pagesCmd is the only command that writes the initiative pages.
var pagesCmd = &cli.Command{
	Name:    "pages",
	Summary: "write each initiative's page from the records, and delete the pages of initiatives that are gone",
	Setup: func(fs *flag.FlagSet) cli.Action {
		dryRun := fs.Bool("dry-run", false, "say what would change, and change nothing")
		return func(env *cli.Env, _ []string) error {
			w, err := open(env)
			if err != nil {
				return err
			}
			p, shown, err := pageIssues(env, w, *dryRun)
			if err != nil {
				return err
			}
			if !*dryRun {
				unlock, err := w.Lock()
				if err != nil {
					return err
				}
				defer unlock()
			}
			return writePages(env, w, p, shown, *dryRun)
		}
	},
}

// pageIssues returns how each promoted task's issue stands, by task ID, and the
// provider that holds what is known of them. It reads the issues as mason where
// does. A dry run asks no one and records nothing, so it goes by the states last
// fetched. It must be called without the workspace lock, since refreshed takes
// that lock to record a first acknowledgement and would wait on itself for ever.
func pageIssues(env *cli.Env, w *workspace.Workspace, dryRun bool) (observe.Provider, map[string]observe.Shown, error) {
	x, p, err := openGraph(env, w)
	if err != nil {
		return nil, nil, err
	}
	defer x.Close()
	ts, err := x.Tracked("")
	if err != nil {
		return nil, nil, err
	}
	if dryRun {
		held := p.Held(targets(ts))
		for _, l := range held.Warnings {
			env.Warnf("%s", l)
		}
		return p, held.Shown, nil
	}
	rep, _, closeIndex, err := refreshed(env, w, p, x, ts, false)
	defer closeIndex()
	if err != nil {
		return nil, nil, err
	}
	return p, rep.Shown, nil
}

// writePages writes and deletes the pages as the records say, or with dryRun
// only plans it, and prints each page it skipped or kept and each change. A
// skipped page fails the command, after the other pages are done; a kept one
// doesn't.
func writePages(env *cli.Env, w *workspace.Workspace, p observe.Provider, shown map[string]observe.Shown, dryRun bool) error {
	// The graph is read again now the lock is held. pageIssues has printed the
	// warnings.
	x, err := openIndex(w.Root, types(), w.Config.Allow, p)
	if err != nil {
		return err
	}
	defer x.Close()
	plan, err := page.Plan(w.Root, x, shown)
	if err != nil {
		return err
	}
	for _, s := range plan.Skipped {
		fmt.Fprintln(env.Stdout, s)
	}
	for _, k := range plan.Kept {
		fmt.Fprintln(env.Stdout, k)
	}
	if !dryRun {
		if err := plan.Apply(w.Root); err != nil {
			return fmt.Errorf("writing the pages stopped part way: %w; some may be written or deleted already; run `mason pages` again", err)
		}
	}
	for _, a := range plan.Actions {
		what := a.What
		if dryRun {
			what = "would " + what
		}
		fmt.Fprintf(env.Stdout, "%s: %s\n", a.Path, what)
	}
	if len(plan.Skipped) > 0 {
		return cli.ErrFailed
	}
	if plan.Empty() && len(plan.Kept) == 0 {
		fmt.Fprintln(env.Stdout, "nothing to do")
	}
	return nil
}
