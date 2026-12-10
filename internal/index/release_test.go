package index

import (
	"reflect"
	"testing"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/observe"
)

func TestBlockerJudge(t *testing.T) {
	closed := observe.Shown{Closed: true}
	open := observe.Shown{State: "open"}
	for _, tc := range []struct {
		name      string
		work      graph.Work
		member    bool
		k         Known
		satisfied bool
		shown     bool
	}{
		{"none", graph.WorkNone, true, Known{}, false, false},
		{"gone", graph.WorkGone, true, Known{}, false, false},
		{"unfinished", graph.WorkUnfinished, true, Known{}, false, false},
		{"finished", graph.WorkFinished, true, Known{}, true, false},
		{"finished, not a member", graph.WorkFinished, false, Known{}, true, false},
		{"none ignores a closed copy", graph.WorkNone, true, Known{Refreshed: map[string]observe.Shown{"b": closed}}, false, false},
		{"gone ignores a closed copy", graph.WorkGone, false, Known{Held: map[string]observe.Shown{"b": closed}}, false, false},
		{"tracked member closed", graph.WorkTracked, true, Known{Refreshed: map[string]observe.Shown{"b": closed}}, true, true},
		{"tracked member open", graph.WorkTracked, true, Known{Refreshed: map[string]observe.Shown{"b": open}}, false, true},
		{"tracked member, empty known", graph.WorkTracked, true, Known{}, false, false},
		{"tracked member closed only in held", graph.WorkTracked, true, Known{Held: map[string]observe.Shown{"b": closed}}, false, false},
		{"tracked other closed", graph.WorkTracked, false, Known{Held: map[string]observe.Shown{"b": closed}}, true, true},
		{"tracked other open", graph.WorkTracked, false, Known{Held: map[string]observe.Shown{"b": open}}, false, true},
		{"tracked other, empty known", graph.WorkTracked, false, Known{}, false, false},
		{"tracked other closed only in refreshed", graph.WorkTracked, false, Known{Refreshed: map[string]observe.Shown{"b": closed}}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := Blocker{Summary: Summary{ID: "b"}, Work: tc.work, Member: tc.member}
			j := b.Judge(tc.k)
			if j.Satisfied != tc.satisfied {
				t.Errorf("Satisfied = %v, want %v", j.Satisfied, tc.satisfied)
			}
			if (j.Shown != nil) != tc.shown {
				t.Errorf("Shown = %+v, want set: %v", j.Shown, tc.shown)
			}
			if !reflect.DeepEqual(j.Blocker, b) {
				t.Errorf("Blocker = %+v, want %+v", j.Blocker, b)
			}
		})
	}
}

func TestSettle(t *testing.T) {
	blocker := func(id string, w graph.Work) Blocker { return Blocker{Summary: Summary{ID: id}, Work: w} }
	task := func(id string) Summary { return Summary{ID: id, Type: "task"} }
	done, todo := blocker("task_d", graph.WorkFinished), blocker("task_u", graph.WorkUnfinished)
	build := func() *View {
		return &View{Waiting: []Waiting{
			{Task: task("task_a")},                                        // todo, no blockers: next up
			{Task: task("task_b"), SetBlocked: true},                      // blocked, no blockers: blocked
			{Task: task("task_c"), By: []Blocker{done, todo}},             // one unsatisfied: blocked on it
			{Task: task("task_e"), By: []Blocker{done, done}},             // all satisfied: next up
			{Task: task("task_f"), SetBlocked: true, By: []Blocker{done}}, // blocked by progress, released
		}}
	}
	v := build()

	rel := v.Settle(Known{})
	if got := nextIDs(rel.Next); got != "task_a task_e task_f" {
		t.Errorf("next = %q", got)
	}
	if got := blockedIDs(rel.Blocked); got != "task_b task_c" {
		t.Errorf("blocked = %q", got)
	}
	if len(rel.Next[0].ReleasedBy) != 0 || len(rel.Blocked[0].By) != 0 {
		t.Errorf("tasks naming no blocker should list none: %+v %+v", rel.Next[0], rel.Blocked[0])
	}
	if got := judgedIDs(rel.Blocked[1].By); got != "task_u" {
		t.Errorf("task_c waits on %q, want only task_u", got)
	}
	if got := judgedIDs(rel.Next[1].ReleasedBy); got != "task_d task_d" {
		t.Errorf("task_e released by %q", got)
	}
	if again := v.Settle(Known{}); !reflect.DeepEqual(rel, again) {
		t.Errorf("Settle twice differs:\n%+v\n%+v", rel, again)
	}
	if want := build(); !reflect.DeepEqual(want, v) {
		t.Errorf("Settle changed the view:\n%+v\n%+v", want, v)
	}
}

func TestJudge(t *testing.T) {
	closed := observe.Shown{State: "closed", Closed: true}
	open := observe.Shown{State: "open"}
	for _, w := range []struct {
		name string
		work graph.Work
	}{
		{"none", graph.WorkNone},
		{"gone", graph.WorkGone},
		{"tracked", graph.WorkTracked},
		{"unfinished", graph.WorkUnfinished},
		{"finished", graph.WorkFinished},
	} {
		for _, m := range []struct {
			name string
			m    map[string]observe.Shown
			held *observe.Shown
		}{
			{"closed", map[string]observe.Shown{"r": closed}, &closed},
			{"open", map[string]observe.Shown{"r": open}, &open},
			{"nil map", nil, nil},
		} {
			t.Run(w.name+", "+m.name, func(t *testing.T) {
				shown, done := judge("r", w.work, m.m)
				wantDone := w.work == graph.WorkFinished || (w.work == graph.WorkTracked && m.name == "closed")
				if done != wantDone {
					t.Errorf("done = %v, want %v", done, wantDone)
				}
				wantShown := w.work == graph.WorkTracked && m.held != nil
				if (shown != nil) != wantShown {
					t.Fatalf("shown = %+v, want set: %v", shown, wantShown)
				}
				if shown != nil && !reflect.DeepEqual(*shown, *m.held) {
					t.Errorf("*shown = %+v, want %+v", *shown, *m.held)
				}
			})
		}
	}
}
