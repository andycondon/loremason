package main

import (
	"errors"
	"flag"
	"fmt"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/registry"
)

var statusCmd = newStatusCmd(nil, nil)

// newStatusCmd makes the status command. between, when not nil, is called
// after the edits are prepared and before they are committed, as newSyncCmd's
// is: a test passes a function that edits a file there. syncBetween is the
// same for the sync that follows the writes.
func newStatusCmd(between, syncBetween func()) *cli.Command {
	return &cli.Command{
		Name:     "status",
		Summary:  "set the status of one or more records, leaving a trail on each",
		Args:     []string{"status", "record ID"},
		Variadic: true,
		Setup: func(fs *flag.FlagSet) cli.Action {
			return func(env *cli.Env, args []string) error {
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
				reg := registry.Load()
				before, err := check.Run(w.Root, reg, w.Config.Allow)
				if err != nil {
					return err
				}
				judge := func(p *pinning.Plan) (diag.List, []string, error) {
					pr, err := pinning.Prepare(w.Root, p)
					if err != nil {
						return nil, nil, err
					}
					d, err := check.Added(w.Root, reg, w.Config.Allow, before, pr.Overlay())
					return d.Added, d.Changed, err
				}
				sp, err := pinning.SetStatus(before.Graph, args[1:], args[0], pinning.Trail{Session: key, Actor: actor}, reg.StatusSetTypes(), before.Broken(), judge)
				if err != nil {
					return err
				}
				wrote := false
				for _, o := range sp.Outcomes {
					if o.Result == pinning.Changed {
						wrote = true
					}
				}
				if wrote {
					if err := commit(w.Root, sp.Plan, between); err != nil {
						var changed *pinning.ChangedError
						if !errors.As(err, &changed) {
							return fmt.Errorf("writing the records failed: %v; they may be partly written; run `mason validate`", err)
						}
						wrote = false
						for i := range sp.Outcomes {
							if sp.Outcomes[i].Result == pinning.Changed {
								sp.Outcomes[i].Result = pinning.ChangedMeanwhile
							}
						}
					}
				}
				failed := false
				for _, o := range sp.Outcomes {
					who := o.Name
					if o.Node != nil && o.Name != o.Node.ID {
						who = o.Node.ID + " (" + o.Name + ")"
					}
					switch o.Result {
					case pinning.Changed:
						line := fmt.Sprintf("%s: %s -> %s", who, o.From, o.To)
						if o.Refreshed {
							line += fmt.Sprintf(" (revision %d's fingerprint refreshed)", o.Node.Current().Rev)
						}
						fmt.Fprintln(env.Stdout, line)
					case pinning.Already:
						fmt.Fprintf(env.Stdout, "%s: already %s\n", who, o.To)
					default:
						failed = true
						fmt.Fprintf(env.Stdout, "%s: not changed: %s\n", who, sp.Reason(o))
					}
				}
				if !wrote {
					if failed {
						return cli.ErrFailed
					}
					return nil
				}
				var changedIDs []string
				for _, o := range sp.Outcomes {
					if o.Result == pinning.Changed {
						changedIDs = append(changedIDs, o.Node.ID)
					}
				}
				if sr, err := syncWorkspace(env, w, syncOpts{ActionsOnly: true, Between: syncBetween, PagesOf: changedIDs}); err != nil {
					var changed *pinning.ChangedError
					cause := err.Error()
					if errors.As(err, &changed) {
						cause = "records changed while it ran"
					}
					fmt.Fprintf(env.Stdout, "sync didn't finish (%s), so the pages are stale until mason sync runs\n", cause)
					if changed != nil {
						for _, path := range changed.Paths {
							fmt.Fprintf(env.Stdout, "%s: changed while sync ran\n", path)
						}
					}
					failed = true
				} else {
					for _, a := range sr.LeftPages {
						fmt.Fprintln(env.Stdout, a)
						failed = true
					}
					if sr.Conflicts != nil {
						fmt.Fprintln(env.Stdout, sr.Conflicts)
						failed = true
					}
				}
				after, err := check.Run(w.Root, reg, w.Config.Allow)
				if err != nil {
					return err
				}
				for _, d := range after.Diagnostics.Since(before.Diagnostics) {
					if d.Severity == diag.Warning {
						fmt.Fprintln(env.Stdout, d)
					}
				}
				if failed {
					return cli.ErrFailed
				}
				return nil
			}
		},
	}
}
