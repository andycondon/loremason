package index

import (
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/observe"
)

// Blocker is the target of one blocked_by link of a waiting task.
type Blocker struct {
	Summary
	Work        graph.Work
	Tracked     *Tracked     // set exactly when Work is graph.WorkTracked
	Member      bool         // a member of the initiative the view is of
	Initiatives []Initiative // when Tracked is set and Member is false: the initiatives it is part of, by ID; may be empty
}

// Waiting is a member task in force whose progress is todo or blocked,
// with the targets of its blocked_by links, by ID. A link whose target
// isn't a record isn't here (validate reports it), as today.
type Waiting struct {
	Task       Summary
	SetBlocked bool // its progress is blocked
	By         []Blocker
}

// Known is what a provider showed of tracked records (blockers, and the spec's works), by record ID:
// Refreshed from the view's refresh of the initiative's own tracked tasks,
// Held from Provider.Held for the rest. Either may be nil.
type Known struct {
	Refreshed map[string]observe.Shown
	Held      map[string]observe.Shown
}

// judge says whether the record id, standing as w, is done: w.Done(closed),
// where closed is m[id].Closed for a tracked record. shown is m[id] when w is
// graph.WorkTracked and m holds it, else nil.
func judge(id string, w graph.Work, m map[string]observe.Shown) (shown *observe.Shown, done bool) {
	if w == graph.WorkTracked {
		if s, ok := m[id]; ok {
			shown = &s
		}
	}
	return shown, w.Done(shown != nil && shown.Closed)
}

// Judgement is one blocker, judged.
type Judgement struct {
	Blocker
	Satisfied bool
	Shown     *observe.Shown // for a tracked blocker, what the provider showed (Refreshed when Member, else Held); nil when it showed nothing
}

// Judge judges b: satisfied is b.Work.Done(closed), where closed is what
// k shows of it as Closed, read from k.Refreshed when b.Member and from
// k.Held otherwise. A member blocker closed only in k.Held stays
// unsatisfied.
func (b Blocker) Judge(k Known) Judgement {
	j := Judgement{Blocker: b}
	m := k.Held
	if b.Member {
		m = k.Refreshed
	}
	j.Shown, j.Satisfied = judge(b.ID, b.Work, m)
	return j
}

// NextUp is a task next up, with the blockers that released it, by ID;
// none when it names none.
type NextUp struct {
	Task       Summary
	ReleasedBy []Judgement
}

// Blocked is a task that can't go on, and the blockers it still waits on,
// by ID; none when it is set to blocked and names none.
type Blocked struct {
	Task Summary
	By   []Judgement
}

// Release is where the waiting tasks go: next up and blocked, each by ID.
type Release struct {
	Next    []NextUp
	Blocked []Blocked
}

// HeldTargets returns the tracked blockers of v.Waiting that aren't members
// of the initiative, once each, by ID: the ones a view looks up with
// Provider.Held instead of refreshing.
func (v *View) HeldTargets() []Tracked {
	seen := map[string]bool{}
	var out []Tracked
	for _, w := range v.Waiting {
		for _, b := range w.By {
			if b.Tracked == nil || b.Member || seen[b.ID] {
				continue
			}
			seen[b.ID] = true
			out = append(out, *b.Tracked)
		}
	}
	slices.SortFunc(out, func(a, b Tracked) int { return strings.Compare(a.Task.ID, b.Task.ID) })
	return out
}

// Settle decides where each waiting task goes, judging each blocker with k.
// A task naming no blocker is next up when its progress is todo and blocked
// when it is blocked. A task naming any is blocked, with its unsatisfied
// blockers, while one is unsatisfied, and next up, released by all of
// them, once none is. It changes nothing in v, so it can run again.
func (v *View) Settle(k Known) Release {
	var r Release
	for _, w := range v.Waiting {
		if len(w.By) == 0 {
			if w.SetBlocked {
				r.Blocked = append(r.Blocked, Blocked{Task: w.Task})
			} else {
				r.Next = append(r.Next, NextUp{Task: w.Task})
			}
			continue
		}
		var all, unsatisfied []Judgement
		for _, b := range w.By {
			j := b.Judge(k)
			all = append(all, j)
			if !j.Satisfied {
				unsatisfied = append(unsatisfied, j)
			}
		}
		if len(unsatisfied) > 0 {
			r.Blocked = append(r.Blocked, Blocked{Task: w.Task, By: unsatisfied})
		} else {
			r.Next = append(r.Next, NextUp{Task: w.Task, ReleasedBy: all})
		}
	}
	return r
}
