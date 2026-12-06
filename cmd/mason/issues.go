package main

import (
	"context"
	"fmt"
	"os"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/issues"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/tracker"
	"github.com/andycondon/loremason/internal/tracker/github"
	"github.com/andycondon/loremason/internal/workspace"
)

// newTracker returns the tracker the views read issues through: GitHub through gh. Tests stand in a trackertest.Fake.
var newTracker = func() tracker.Tracker { return github.New("") }

// refreshed refreshes the issues of targets (see issues.Refresher), prints the run's failures and warnings as warnings,
// records first acknowledgements (see acknowledge), and returns the run with an index that sees what changed: x itself,
// or a newly opened index, which the caller must close; it is rebuilt only when the cache's content or a record changed.
// With no targets it does nothing and returns an empty run.
func refreshed(env *cli.Env, w *workspace.Workspace, x *index.Index, targets []index.Tracked, force bool) (*issues.Run, *index.Index, error) {
	if len(targets) == 0 {
		return &issues.Run{Shown: map[string]issues.Shown{}}, x, nil
	}
	settings, err := issues.SettingsFor(w, os.Getenv)
	if err != nil {
		return nil, x, err
	}
	run := (&issues.Refresher{Root: w.Root, Tracker: newTracker(), Settings: settings}).Refresh(context.Background(), targets, force)
	for _, line := range run.FailureLines() {
		env.Warnf("%s", line)
	}
	for _, s := range run.Warnings {
		env.Warnf("%s", s)
	}
	acknowledge(env, w, run.FirstAcks)
	// Open rebuilds only when the cache's content or a record changed.
	x2, err := index.Open(w.Root, registry.Load(), w.Config.Allow)
	return run, x2, err
}

// acknowledge records each first acknowledgement (see issues.RecordFirstAcks), saying so on stderr. A write that fails is a warning, never an error. It reports whether it wrote any.
func acknowledge(env *cli.Env, w *workspace.Workspace, acks []issues.FirstAck) bool {
	recorded, err := issues.RecordFirstAcks(w, acks)
	if err != nil {
		env.Warnf("couldn't record the issues as acknowledged: %v", err)
	}
	for _, a := range recorded {
		fmt.Fprintf(env.Stderr, "mason: recorded %s's issue as acknowledged (%s)\n", a.Task, a.FP)
	}
	return len(recorded) > 0
}
