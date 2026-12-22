package main

import (
	"errors"
	"flag"
	"fmt"
	"time"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/pinning"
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
		Summary: "pin links and record fingerprints",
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
				res, err := syncWorkspace(env, w, syncOpts{DryRun: *dryRun, Between: between})
				var changed *pinning.ChangedError
				if errors.As(err, &changed) {
					fmt.Fprintln(env.Stdout, changed)
					return cli.ErrFailed
				}
				if err != nil {
					return err
				}
				if res.Conflicts != nil {
					fmt.Fprintln(env.Stdout, res.Conflicts)
					return cli.ErrFailed
				}
				if res.Skipped {
					return cli.ErrFailed
				}
				if res.Nothing {
					fmt.Fprintln(env.Stdout, "nothing to sync")
				}
				return nil
			}
		},
	}
}

// syncOpts says how syncWorkspace runs. ActionsOnly prints the actions and
// nothing else: no plan warnings, no skipped lines. The actions print only
// after the writes are done, so a sync that fails claims none.
type syncOpts struct {
	DryRun      bool   // say what would change, and change nothing
	Between     func() // when not nil, called after the edits are prepared and before they are committed
	ActionsOnly bool
}

// syncResult is what a sync that finished did.
type syncResult struct {
	Nothing bool // nothing to do and nothing skipped
	Skipped bool // some records were left alone, since they have errors
	// Conflicts, when not nil, are artifacts whose tracked records hold
	// different old acknowledgements; they were left alone. The caller says so.
	Conflicts *pinning.AckConflictError
}

// syncWorkspace pins links and records fingerprints, saying what it did (or
// would do, for a dry run). The caller holds the lock when it isn't a dry
// run. It returns an error only when it didn't finish: a *pinning.ChangedError
// from committing the records, or any other error from reading the workspace
// or the commit.
func syncWorkspace(env *cli.Env, w *workspace.Workspace, o syncOpts) (syncResult, error) {
	// Opening the index is what tells the graph what the issue cache holds.
	res, x, err := load(w)
	if err != nil {
		return syncResult{}, err
	}
	defer x.Close()
	if !o.ActionsOnly {
		warnCache(env, x)
	}
	plan := pinning.Sync(res.Graph, res.Broken(), today())
	if !o.ActionsOnly {
		plan.Warn(env.Warnf)
		for _, path := range plan.Skipped {
			fmt.Fprintf(env.Stdout, "%s: skipped, since it has errors; see `mason validate`\n", path)
		}
	}
	verb := ""
	if o.DryRun {
		verb = "would "
	}
	printActions := func() {
		for _, a := range plan.Actions {
			fmt.Fprintf(env.Stdout, "%s: %s%s\n", a.Path, verb, a.What)
		}
	}
	if !o.ActionsOnly {
		printActions()
	}
	if !o.DryRun {
		if err := commit(w.Root, plan, o.Between); err != nil {
			return syncResult{}, err
		}
	}
	if o.ActionsOnly {
		// Printed once the writes are done, so a failed sync claims none.
		printActions()
	}
	skipped := len(plan.Skipped) > 0
	var conflicts *pinning.AckConflictError
	if len(plan.Conflicts) > 0 {
		conflicts = &pinning.AckConflictError{Conflicts: plan.Conflicts}
	}
	return syncResult{Nothing: conflicts == nil && !skipped && plan.Empty(), Skipped: skipped, Conflicts: conflicts}, nil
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

// commitOf finds the commit that holds a record as it is now: git, through
// the vcs adapter. Tests stand in a stub, so a fast test runs no program.
var commitOf = vcs.Commit

var reviseCmd = &cli.Command{
	Name:    "revise",
	Summary: "open a new revision before changing a record's meaning",
	Args:    []string{"record ID"},
	Setup: func(fs *flag.FlagSet) cli.Action {
		breaking := fs.Bool("breaking", false, "the new revision removes or narrows something")
		nonBreaking := fs.Bool("non-breaking", false, "the new revision only adds or clarifies")
		reopen := fs.Bool("reopen", false, "change an accepted PRD or one of its requirements, putting the PRD back to proposed")
		return func(env *cli.Env, args []string) error {
			if *breaking == *nonBreaking {
				return cli.Usagef("say whether the change is --breaking (it removes or narrows something) or --non-breaking (it only adds or clarifies)")
			}
			// The trail a reopened record gets (a requirement's PRD).
			key, actor, err := sessionAndActor()
			if err != nil {
				return err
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
			res, err := check.Run(w.Root, types(), w.Config.Allow)
			if err != nil {
				return err
			}
			n, err := res.Graph.Lookup(args[0])
			if err != nil {
				return err
			}
			if !*reopen {
				if err := pinning.CheckLocked(n); err != nil {
					return err
				}
			}
			plan, err := pinning.Revise(n, *breaking, res.Broken(), today(), commitOf(w.Root, n.File.Path), pinning.Trail{Session: key, Actor: actor})
			if err != nil {
				return err
			}
			plan.Warn(env.Warnf)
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
