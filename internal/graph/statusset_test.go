package graph

import (
	"testing"

	"github.com/andycondon/loremason/internal/record"
)

func TestStatusSetOut(t *testing.T) {
	if got, want := record.Render("status_set", StatusSet{Status: "accepted"}.Out()), "status_set: {status: accepted}\n"; got != want {
		t.Errorf("status only = %q, want %q", got, want)
	}
	full := StatusSet{Status: "accepted", Session: "0f3c9a2e-1", Actor: "who_a1a1a1"}
	if got, want := record.Render("status_set", full.Out()), "status_set: {status: accepted, session: 0f3c9a2e-1, actor: who_a1a1a1}\n"; got != want {
		t.Errorf("full = %q, want %q", got, want)
	}
	if got, want := record.Render("status_set", StatusSet{Status: "accepted", Actor: "who_a1a1a1"}.Out()), "status_set: {status: accepted, actor: who_a1a1a1}\n"; got != want {
		t.Errorf("no session = %q, want %q", got, want)
	}
	reopened := StatusSet{Status: "proposed", By: SetByRevise, Changed: Ref{Name: "req_a1a1a1"}, Session: "s1"}
	if got, want := record.Render("status_set", reopened.Out()), "status_set: {status: proposed, by: revise, changed: req_a1a1a1, session: s1}\n"; got != want {
		t.Errorf("reopened = %q, want %q", got, want)
	}
}

// statusSetNode loads a task whose header has the given lines, ignoring
// diagnostics, since a test's trail field may not be in the schema.
func statusSetNode(t *testing.T, lines ...string) *Node {
	t.Helper()
	g, _ := loadFiles(t, map[string]string{"task/task_9w4hzd.md": file("task_9w4hzd", lines...)})
	n := g.Node("task_9w4hzd")
	if n == nil {
		t.Fatal("task_9w4hzd did not load")
	}
	return n
}

func TestStatusSetRoundTrip(t *testing.T) {
	for _, session := range []string{"0f3c9a2e-1", "123"} {
		want := StatusSet{Status: "accepted", Session: session, Actor: "who_a1a1a1"}
		n := statusSetNode(t, "status: accepted", record.Render("status_set", want.Out()))
		got, ok := n.StatusSet()
		if !ok || got != want {
			t.Errorf("session %q: got %+v, %v; want %+v", session, got, ok, want)
		}
	}
}

// A trail mason new or mason revise left reads back with its command and the
// record whose change set it.
func TestStatusSetRoundTripsByAndChanged(t *testing.T) {
	for _, by := range []SetBy{SetByNew, SetByRevise} {
		want := StatusSet{Status: "proposed", By: by, Changed: Ref{Name: "req_a1a1a1"}, Actor: "who_a1a1a1"}
		n := statusSetNode(t, "status: proposed", record.Render("status_set", want.Out()))
		if got, ok := n.StatusSet(); !ok || got != want {
			t.Errorf("%s: got %+v, %v; want %+v", by, got, ok, want)
		}
	}
}

func TestStatusSetOnlyWhileTheStatusMatches(t *testing.T) {
	n := statusSetNode(t, "status: rejected", "status_set: {status: accepted}")
	if s, ok := n.StatusSet(); ok {
		t.Errorf("trail for accepted on a rejected record = %+v, want none", s)
	}
}

func TestStatusSetFieldComesFromTheType(t *testing.T) {
	n := statusSetNode(t, "status: accepted", "trail: {status: accepted}")
	if _, ok := n.StatusSet(); ok {
		t.Fatal("trail field read though the type names status_set")
	}
	ty := *n.File.Type
	ty.StatusSetField = "trail"
	n.File.Type = &ty
	if s, ok := n.StatusSet(); !ok || s.Status != "accepted" {
		t.Errorf("StatusSetField trail: got %+v, %v", s, ok)
	}
	ty.StatusSetField = ""
	if _, ok := n.StatusSet(); ok {
		t.Error("no StatusSetField: want false")
	}
}
