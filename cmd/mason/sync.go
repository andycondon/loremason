package main

import (
	"errors"
	"flag"
	"fmt"
	"time"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/page"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/vcs"
	"github.com/andycondon/loremason/internal/workspace"
)

var syncCmd = newSyncCmd(nil)

// newSyncCmd makes the sync command. between, when not nil, is called after
// the plan's edits are prepared and before they are committed: the moment a
// file can change under sync. The registered command passes nil; a test
// passes a function that edits a file there.
func newSyncCmd(between func()) *cli.Command {
	return &cli.Command{
		Name:    "sync",
		Summary: "pin links, record fingerprints and regenerate the pages",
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
				nothing, err := syncWorkspace(env, w, *dryRun, between)
				if nothing {
					fmt.Fprintln(env.Stdout, "nothing to sync")
				}
				return err
			}
		},
	}
}

// syncWorkspace pins links, records fingerprints and regenerates the pages,
// saying what it did (or would do, for a dry run). The caller holds the lock
// when it isn't a dry run. nothing is true when there was nothing to do and
// nothing was skipped. It returns cli.ErrFailed when a file was skipped, or
// changed while the command ran. between, when not nil, is called after the
// edits are prepared and before they are committed.
func syncWorkspace(env *cli.Env, w *workspace.Workspace, dryRun bool, between func()) (nothing bool, err error) {
	res, x, err := load(w.Root, w.Config.Allow)
	if err != nil {
		return false, err
	}
	defer x.Close()
	warnCache(env, x)
	plan := pinning.Sync(res.Graph, res.Broken(), today())
	pages, _, err := page.Plan(w.Root, x)
	if err != nil {
		return false, err
	}
	printWarnings(env, plan)
	for _, path := range plan.Skipped {
		fmt.Fprintf(env.Stdout, "%s: skipped, since it has errors; see `mason validate`\n", path)
	}
	for _, s := range pages.Skipped {
		fmt.Fprintln(env.Stdout, s)
	}
	skipped := false
	verb := ""
	if dryRun {
		verb = "would "
	}
	for _, a := range plan.Actions {
		fmt.Fprintf(env.Stdout, "%s: %s%s\n", a.Path, verb, a.What)
	}
	for _, a := range pages.Actions {
		fmt.Fprintf(env.Stdout, "%s: %s%s\n", a.Path, verb, a.What)
	}
	if !dryRun {
		var changed *pinning.ChangedError
		err := commit(w.Root, plan, between)
		if errors.As(err, &changed) {
			// The pages follow the records, so they aren't written either.
			fmt.Fprintln(env.Stdout, changed)
			return false, cli.ErrFailed
		} else if err != nil {
			return false, err
		}
		if err := pages.Apply(w.Root); err != nil {
			return false, err
		}
	}
	skipped = skipped || len(plan.Skipped) > 0 || len(pages.Skipped) > 0
	if skipped {
		return false, cli.ErrFailed
	}
	return plan.Empty() && pages.Empty(), nil
}

// commit prepares the plan's edits, calls between if it isn't nil, then
// commits them: pinning.Apply with a place to stand between its two steps.
func commit(root string, plan *pinning.Plan, between func()) error {
	pr, err := pinning.Prepare(root, plan)
	if err != nil {
		return err
	}
	if between != nil {
		between()
	}
	return pr.Commit()
}

var reviseCmd = &cli.Command{
	Name:    "revise",
	Summary: "open a new revision before changing a record's meaning",
	Args:    []string{"record ID"},
	Setup: func(fs *flag.FlagSet) cli.Action {
		breaking := fs.Bool("breaking", false, "the new revision removes or narrows something")
		nonBreaking := fs.Bool("non-breaking", false, "the new revision only adds or clarifies")
		return func(env *cli.Env, args []string) error {
			if *breaking == *nonBreaking {
				return cli.Usagef("say whether the change is --breaking (it removes or narrows something) or --non-breaking (it only adds or clarifies)")
			}
			w, err := open(env)
			if err != nil {
				return err
			}
			unlock, err := w.Lock()
			if err != nil {
				return err
			}
			defer unlock()
			res, err := check.Run(w.Root, registry.Load(), w.Config.Allow)
			if err != nil {
				return err
			}
			n, err := res.Graph.Lookup(args[0])
			if err != nil {
				return err
			}
			plan, err := pinning.Revise(n, *breaking, res.Broken(), today(), vcs.Commit(w.Root, n.File.Path))
			if err != nil {
				return err
			}
			printWarnings(env, plan)
			if err := pinning.Apply(w.Root, plan); err != nil {
				return err
			}
			for _, a := range plan.Actions {
				fmt.Fprintln(env.Stdout, a)
			}
			return nil
		}
	},
}

func today() string { return time.Now().Format(time.DateOnly) }

func printWarnings(env *cli.Env, p *pinning.Plan) {
	for _, w := range p.Warnings {
		env.Warnf("%s", w)
	}
}
