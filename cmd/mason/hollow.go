package main

import (
	"flag"
	"fmt"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/vcs"
)

var hollowCmd = &cli.Command{
	Name:    "hollow",
	Summary: "replace a task's content with a link to the issue that now holds it",
	Args:    []string{"task ID"},
	Setup: func(fs *flag.FlagSet) cli.Action {
		trackedIn := fs.String("tracked-in", "", "the `artifact` for the issue that holds the task's content")
		return func(env *cli.Env, args []string) error {
			if *trackedIn == "" {
				return cli.Usagef("hollow needs --tracked-in, the artifact for the issue")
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
			task, err := res.Graph.Lookup(args[0])
			if err != nil {
				return err
			}
			artifact, err := res.Graph.Lookup(*trackedIn)
			if err != nil {
				return cli.Usagef("--tracked-in: %v", err)
			}
			plan, err := pinning.Hollow(task, artifact, res.Broken(), today(), vcs.Commit(w.Root, task.File.Path))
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
			// Re-pin what the new content changed and regenerate the pages. The first write is done, so a
			// failure here leaves the task hollow and sync to finish.
			finish := func(err error) error {
				return fmt.Errorf("%s is hollow, but pinning its links or writing the pages failed: %v; run `mason sync` to finish", task.ID, err)
			}
			sr, err := syncWorkspace(env, w, syncOpts{})
			if err != nil {
				return finish(err)
			}
			if sr.Conflicts != nil {
				fmt.Fprintln(env.Stdout, sr.Conflicts)
				return cli.ErrFailed
			}
			return nil
		}
	},
}
