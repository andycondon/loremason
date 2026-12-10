package graph

import (
	"testing"

	"github.com/andycondon/loremason/internal/registry"
)

func TestNodeWork(t *testing.T) {
	for _, c := range []struct {
		name    string
		records []string
		id      string
		want    Work
	}{
		{"accepted decision", []string{file("dec_9w4hzd", "status: accepted")}, "dec_9w4hzd", WorkNone},
		{"rejected task", []string{file("task_p4n2xa", "status: rejected", "progress: done")}, "task_p4n2xa", WorkGone},
		{"superseded task", []string{file("task_p4n2xa", "status: superseded", "progress: done")}, "task_p4n2xa", WorkGone},
		{"deprecated task", []string{file("task_p4n2xa", "status: deprecated", "progress: done")}, "task_p4n2xa", WorkGone},
		{"rejected tracked task", []string{file("task_p4n2xa", "status: rejected", "tracked_in: ["+promotedIssue+"]"), issueFile()}, "task_p4n2xa", WorkGone},
		{"tracked task", []string{file("task_p4n2xa", "tracked_in: ["+promotedIssue+"]"), issueFile()}, "task_p4n2xa", WorkTracked},
		{"todo task", []string{file("task_p4n2xa", "progress: todo")}, "task_p4n2xa", WorkUnfinished},
		{"blocked task", []string{file("task_p4n2xa", "progress: blocked")}, "task_p4n2xa", WorkUnfinished},
		{"in progress task", []string{file("task_p4n2xa", "progress: in_progress")}, "task_p4n2xa", WorkUnfinished},
		{"done task", []string{file("task_p4n2xa", "progress: done")}, "task_p4n2xa", WorkFinished},
		{"sub-record", []string{file("bel_7k3m9q", "support:\n  - {id: s1}")}, "bel_7k3m9q/s1", WorkNone},
	} {
		g := load(t, c.records...)
		if got := g.Node(c.id).Work(); got != c.want {
			t.Errorf("%s: Work = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestNodeWorkReadsTheTypesProgress(t *testing.T) {
	g := load(t,
		file("task_p4n2xa", "stage: shipped"),
		file("task_k3m9qr", "stage: building"),
	)
	for id, want := range map[string]Work{"task_p4n2xa": WorkFinished, "task_k3m9qr": WorkUnfinished} {
		n := g.Node(id)
		ty := *n.File.Type
		ty.Progress = &registry.ProgressSpec{Field: "stage", Done: []string{"shipped"}}
		n.File.Type = &ty
		if got := n.Work(); got != want {
			t.Errorf("Work of %s = %v, want %v", id, got, want)
		}
	}
}

func TestWorkDone(t *testing.T) {
	type key struct {
		w      Work
		closed bool
	}
	done := map[key]bool{
		{WorkFinished, false}: true,
		{WorkFinished, true}:  true,
		{WorkTracked, true}:   true,
	}
	for _, w := range []Work{WorkNone, WorkGone, WorkTracked, WorkUnfinished, WorkFinished} {
		for _, closed := range []bool{false, true} {
			if got, want := w.Done(closed), done[key{w, closed}]; got != want {
				t.Errorf("%v.Done(%v) = %v, want %v", w, closed, got, want)
			}
		}
	}
}

func TestWorkValidAndString(t *testing.T) {
	for _, w := range []Work{0, 6} {
		if w.Valid() {
			t.Errorf("Work(%d).Valid() = true", w)
		}
	}
	if got := Work(9).String(); got != "Work(9)" {
		t.Errorf("String = %q", got)
	}
	if got := WorkTracked.String(); got != "tracked" {
		t.Errorf("String = %q", got)
	}
}
