package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/issuecache"
	"github.com/andycondon/loremason/internal/issues"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/tracker"
	"github.com/andycondon/loremason/internal/tracker/github"
	"github.com/andycondon/loremason/internal/workspace"
)

// newTracker returns the tracker the views read issues through: GitHub through gh. Tests stand in a trackertest.Fake.
var newTracker = func() tracker.Tracker { return github.New("") }

// refreshed refreshes the issues of targets (see issues.Refresher), prints the run's failures and warnings as warnings,
// records first acknowledgements (see acknowledge), and returns the run with an index that sees what changed: x itself,
// or a newly opened index the caller must close when the cache's content changed or an acknowledgement was written.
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
	for _, f := range run.Failures {
		env.Warnf("%s", f.Error())
	}
	for _, s := range run.Warnings {
		env.Warnf("%s", s)
	}
	wrote := acknowledge(env, w, run.FirstAcks)
	if !run.ContentChanged && !wrote {
		return run, x, nil
	}
	x2, err := index.Open(w.Root, registry.Load(), w.Config.Allow)
	return run, x2, err
}

// acknowledge records each first acknowledgement in its task, under the workspace lock, from a fresh load of the graph.
// A task that already records one is skipped. A write that fails is a warning, never an error. It reports whether it wrote any.
func acknowledge(env *cli.Env, w *workspace.Workspace, acks []issues.FirstAck) bool {
	if len(acks) == 0 {
		return false
	}
	unlock, err := w.Lock()
	if err != nil {
		env.Warnf("couldn't record the issues as acknowledged: %v", err)
		return false
	}
	defer unlock()
	res, err := check.Run(w.Root, registry.Load(), w.Config.Allow)
	if err != nil {
		env.Warnf("couldn't record the issues as acknowledged: %v", err)
		return false
	}
	if _, err := issuecache.Observe(w.Root, res.Graph); err != nil {
		env.Warnf("couldn't read the issue cache: %v", err)
	}
	wrote := false
	for _, ack := range acks {
		n := res.Graph.Node(ack.Task)
		if n == nil {
			continue
		}
		p, err := pinning.Acknowledge(n, ack.FP, res.Broken())
		if errors.Is(err, pinning.ErrAlreadyAcknowledged) {
			continue
		}
		if err == nil {
			err = pinning.Apply(w.Root, p)
		}
		if err != nil {
			env.Warnf("couldn't record %s's issue as acknowledged: %v", ack.Task, err)
			continue
		}
		fmt.Fprintf(env.Stderr, "mason: recorded %s's issue as acknowledged (%s)\n", ack.Task, ack.FP)
		wrote = true
	}
	return wrote
}
