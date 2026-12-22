package main

import (
	"flag"
	"fmt"

	"github.com/andycondon/loremason/internal/cli"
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
			if !*dryRun {
				unlock, err := w.Lock()
				if err != nil {
					return err
				}
				defer unlock()
			}
			return writePages(env, w, *dryRun)
		}
	},
}

// writePages writes and deletes the pages as the records say, or with dryRun
// only plans it, and prints each page it skipped or kept and each change. A
// skipped page fails the command, after the other pages are done; a kept one
// doesn't.
func writePages(env *cli.Env, w *workspace.Workspace, dryRun bool) error {
	x, _, err := openGraph(env, w)
	if err != nil {
		return err
	}
	defer x.Close()
	plan, err := page.Plan(w.Root, x)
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
