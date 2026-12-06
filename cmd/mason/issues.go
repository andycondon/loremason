package main

import (
	"context"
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
var newTracker = func() tracker.Tracker { return &github.GitHub{Run: github.ExecRunner{Env: os.Environ()}} }

// openIndex opens the index again after a refresh; a test stands in one that fails.
var openIndex = index.Open

// refreshed refreshes the issues of targets (see issues.Refresher), prints the run's failures and warnings as warnings,
// and records first acknowledgements (see acknowledge). It takes over x: it returns the run, the index the caller
// must use from then on and the function that closes it, which the caller calls once. The index is x itself when
// the run wrote nothing to the cache and recorded no acknowledgement, else a newly opened one that sees what changed
// (Open rebuilds only when the cache's content or a record changed). The index is never nil, and the close function never needs checking against the error: after an error
// the index is x, which the caller still owns, and close does nothing. With no targets it does nothing and returns an empty run.
func refreshed(env *cli.Env, w *workspace.Workspace, x *index.Index, targets []index.Tracked, force bool) (run *issues.Run, using *index.Index, closeIndex func() error, err error) {
	none := func() error { return nil }
	if len(targets) == 0 {
		return &issues.Run{Shown: map[string]issues.Shown{}}, x, none, nil
	}
	settings, err := issueSettings(w)
	if err != nil {
		return nil, x, none, err
	}
	run = (&issues.Refresher{Root: w.Root, Tracker: newTracker(), Settings: settings}).Refresh(context.Background(), targets, force)
	for _, line := range run.FailureLines() {
		env.Warnf("%s", line)
	}
	for _, s := range run.Warnings {
		env.Warnf("%s", s)
	}
	recorded := acknowledge(env, w, run.FirstAcks)
	if !run.Wrote && recorded == 0 {
		return run, x, none, nil
	}
	x2, err := openIndex(w.Root, registry.Load(), w.Config.Allow)
	if err != nil {
		return nil, x, none, err
	}
	return run, x2, x2.Close, nil
}

// acknowledge records each first acknowledgement (see issues.RecordFirstAcks) and says so on stderr. A write that fails is a warning, never an error.
// It returns how many it recorded.
func acknowledge(env *cli.Env, w *workspace.Workspace, acks []issues.FirstAck) int {
	recorded, err := issues.RecordFirstAcks(w, acks)
	if err != nil {
		env.Warnf("couldn't record the issues as acknowledged: %v", err)
	}
	for _, a := range recorded {
		env.Notef("recorded %s's issue as acknowledged (%s)", a.Task, a.FP)
	}
	return len(recorded)
}
