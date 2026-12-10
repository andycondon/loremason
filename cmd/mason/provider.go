package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/issues"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/tracker"
	"github.com/andycondon/loremason/internal/tracker/github"
	"github.com/andycondon/loremason/internal/workspace"
)

// newTracker returns the tracker the views read issues through: GitHub through gh. Tests stand in a trackertest.Fake.
var newTracker = func() tracker.Tracker { return github.New("", os.Environ()) }

// newProvider returns the provider the commands observe issues through: GitHub through the tracker newTracker makes. Tests stand in an observe.Provider.
var newProvider = func(w *workspace.Workspace) (observe.Provider, error) {
	settings, err := issueSettings(w)
	if err != nil {
		return nil, err
	}
	return issues.NewProvider(w.Root, newTracker(), settings), nil
}

// openIndex opens the index again after a refresh; a test stands in one that fails.
var openIndex = index.Open

// refreshed refreshes the issues of ts through p (see observe.Provider), prints the report's warnings as warnings,
// and records first acknowledgements (see acknowledge). It takes over x: it returns the report, the index the caller
// must use from then on and the function that closes it, which the caller calls once. The index is x itself when
// the report says nothing changed and no acknowledgement was recorded, else a newly opened one that sees what changed
// (Open rebuilds only when what the provider holds or a record changed). The index is never nil, and the close function never needs checking against the error: after an error
// the index is x, which the caller still owns, and close does nothing. With no targets it does nothing and returns an empty report.
func refreshed(env *cli.Env, w *workspace.Workspace, p observe.Provider, x *index.Index, ts []index.Tracked, force bool) (rep *observe.Report, using *index.Index, closeIndex func() error, err error) {
	none := func() error { return nil }
	if len(ts) == 0 {
		return &observe.Report{Shown: map[string]observe.Shown{}}, x, none, nil
	}
	rep = p.Refresh(context.Background(), targets(ts), force)
	for _, line := range rep.Warnings {
		env.Warnf("%s", line)
	}
	recorded := acknowledge(env, w, rep.FirstAcks)
	if !rep.Changed && recorded == 0 {
		return rep, x, none, nil
	}
	x2, err := openIndex(w.Root, registry.Load(), w.Config.Allow, p)
	if err != nil {
		return nil, x, none, err
	}
	return rep, x2, x2.Close, nil
}

// targets returns each tracked record as a provider is asked about it (Tracked.Target). Split out of refreshed, which calls it.
func targets(ts []index.Tracked) []observe.Target {
	out := make([]observe.Target, len(ts))
	for i, t := range ts {
		out[i] = t.Target()
	}
	return out
}

// acknowledge records each first acknowledgement (see recordFirstAcks) and says so on stderr. A write that fails is a warning, never an error.
// It returns how many it recorded.
func acknowledge(env *cli.Env, w *workspace.Workspace, acks []observe.FirstAck) int {
	recorded, err := recordFirstAcks(w, acks)
	if err != nil {
		env.Warnf("couldn't record the issues as acknowledged: %v", err)
	}
	for _, a := range recorded {
		env.Notef("recorded %s's issue as acknowledged (%s)", a.ID, a.FP)
	}
	return len(recorded)
}

// recordFirstAcks records each first acknowledgement on its task's artifact,
// under the workspace lock, from a fresh load of the graph. Tasks tracked in
// one issue share its artifact: the first of them records, the rest are
// skipped. It skips a task that isn't in the graph, whose artifact already
// records one or still has it in an old task field (mason sync moves that),
// and, before taking the lock, one that is no longer in force (FirstAck.Gone):
// a read command doesn't edit a rejected or superseded record. It returns the
// acknowledgements it recorded. A task it couldn't record is left out and
// named in the joined error; the others are still recorded.
func recordFirstAcks(w *workspace.Workspace, acks []observe.FirstAck) (recorded []observe.FirstAck, err error) {
	var live []observe.FirstAck
	for _, ack := range acks {
		if !ack.Gone {
			live = append(live, ack)
		}
	}
	if len(live) == 0 {
		return nil, nil
	}
	acks = live
	unlock, err := w.Lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	res, err := check.Run(w.Root, registry.Load(), w.Config.Allow)
	if err != nil {
		return nil, err
	}
	var errs []error
	seen := map[*graph.Node]bool{}
	for _, ack := range acks {
		n := res.Graph.Node(ack.ID)
		if n == nil || !n.InForce() {
			continue
		}
		o, ok := n.Outside()
		if !ok || seen[o.Artifact] {
			continue
		}
		seen[o.Artifact] = true
		p, err := pinning.Acknowledge(o.Artifact, ack.FP, res.Broken())
		var old *pinning.OldAckError
		if errors.Is(err, pinning.ErrAlreadyAcknowledged) || errors.As(err, &old) {
			continue
		}
		if err == nil {
			err = pinning.Apply(w.Root, p)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", ack.ID, err))
			continue
		}
		recorded = append(recorded, ack)
	}
	return recorded, errors.Join(errs...)
}
