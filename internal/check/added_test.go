package check

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/testws/coretypes"
)

func addedFixture(t *testing.T) (*testws.Workspace, *Result) {
	t.Helper()
	w := testws.New(t, map[string]string{
		"belief/bel_7k3m9q.md": testws.Belief,
		"task/task_9w4hzd.md":  testws.Task,
	})
	return w, checkedBefore(t, w)
}

func checkedBefore(t *testing.T, w *testws.Workspace) *Result {
	t.Helper()
	res, err := Run(w.Root, coretypes.Registry(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func added(t *testing.T, w *testws.Workspace, before *Result, over graph.Overlay) Delta {
	t.Helper()
	d, err := Added(w.Root, coretypes.Registry(), nil, before, over)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestAddedWithNoOverlayChangesNothing(t *testing.T) {
	w, before := addedFixture(t)
	d := added(t, w, before, nil)
	if len(d.Added) != 0 || len(d.Changed) != 0 {
		t.Errorf("got %v, %v", d.Added, d.Changed)
	}
}

func TestAddedNamesFilesChangedOnDisk(t *testing.T) {
	const task = "task/task_9w4hzd.md"
	const extra = "task/task_2b2b2b.md"
	w, before := addedFixture(t)
	w.Edit(task, "agreed", "settled")
	w.Write(extra, rec("task_2b2b2b", "More", "status: proposed"))
	w.Write("belief/bel_7k3m9q.md", testws.Belief)
	d := added(t, w, before, nil)
	want := []string{"graph/" + extra, "graph/" + task}
	if !slices.Equal(d.Changed, want) {
		t.Errorf("edited and added: got %v, want %v", d.Changed, want)
	}

	// An overlaid path isn't reported, and a removed file is.
	before = checkedBefore(t, w)
	if err := os.Remove(w.Path(extra)); err != nil {
		t.Fatal(err)
	}
	d = added(t, w, before, graph.Overlay{"graph/" + task: []byte(w.Read(task))})
	if want := []string{"graph/" + extra}; !slices.Equal(d.Changed, want) {
		t.Errorf("removed: got %v, want %v", d.Changed, want)
	}
}

func TestAddedReportsWhatAcceptingWouldBreak(t *testing.T) {
	w := testws.New(t, map[string]string{
		"question/q_a1a1a1.md":   rec("q_a1a1a1", "Q", "question: What?", "options: [{id: o1, title: One}]"),
		"decision/dec_d1d1d1.md": rec("dec_d1d1d1", "D", "status: proposed", "answers: [q_a1a1a1]"),
	})
	res := checkedBefore(t, w)
	if err := pinning.Apply(w.Root, pinning.Sync(res.Graph, res.Broken(), "2026-11-25")); err != nil {
		t.Fatal(err)
	}
	w.Edit("question/q_a1a1a1.md", "question: What?", "question: What else?")
	before := checkedBefore(t, w)
	const path = "graph/decision/dec_d1d1d1.md"
	text := strings.Replace(w.Read("decision/dec_d1d1d1.md"), "status: proposed", "status: accepted", 1)
	d := added(t, w, before, graph.Overlay{path: []byte(text)})
	var found bool
	for _, x := range d.Added {
		if x.Path == "graph/question/q_a1a1a1.md" && x.Severity != diag.Warning {
			found = true
		}
	}
	if !found {
		t.Errorf("no non-warning diagnostic at the question's path in %v", d.Added)
	}
}

func TestAddedReportsContentErrorOfReopenedTask(t *testing.T) {
	text := strings.Replace(testws.Task, "status: accepted", "status: rejected", 1)
	text = text[:strings.Index(text, "## Intent")]
	w := testws.New(t, map[string]string{
		"belief/bel_7k3m9q.md": testws.Belief,
		"task/task_9w4hzd.md":  text,
	})
	before := checkedBefore(t, w)
	if len(before.Broken()) != 0 {
		t.Fatalf("rejected task starts broken: %v", before.Diagnostics)
	}
	const path = "graph/task/task_9w4hzd.md"
	over := graph.Overlay{path: []byte(strings.Replace(text, "status: rejected", "status: proposed", 1))}
	d := added(t, w, before, over)
	var found bool
	for _, x := range d.Added {
		if x.Path == path && x.Severity == diag.Content {
			found = true
		}
	}
	if !found {
		t.Errorf("no content error at %s in %v", path, d.Added)
	}
}
