package pinning

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func heldPRD(id, status string) string {
	return fmt.Sprintf("---\nid: %s\ntitle: PRD %s\nstatus: %s\ncreated: 2026-11-22\n---\n\nThe goal.\n", id, id, status)
}

func heldReq(id, extra string) string {
	return fmt.Sprintf("---\nid: %s\ntitle: Requirement %s\nstatement: Requirement %s\n%screated: 2026-11-22\n---\n", id, id, id, extra)
}

// prdWorkspace is a PRD in status prdStatus with two requirements, each
// implemented by an accepted task, synced so every link is pinned.
func prdWorkspace(t *testing.T, prdStatus string) *testws.Workspace {
	t.Helper()
	w := testws.New(t, map[string]string{
		"prd/prd_a1a1a1.md":         heldPRD("prd_a1a1a1", prdStatus),
		"requirement/req_a1a1a1.md": heldReq("req_a1a1a1", "part_of: [prd_a1a1a1]\n"),
		"requirement/req_b2b2b2.md": heldReq("req_b2b2b2", "part_of: [prd_a1a1a1]\n"),
		"task/task_a1a1a1.md":       statusTask("task_a1a1a1", "accepted", "implements: [req_a1a1a1]\n"),
		"task/task_b2b2b2.md":       statusTask("task_b2b2b2", "accepted", "implements: [req_b2b2b2]\n"),
	})
	sync(t, w)
	return w
}

// ---- SetStatus ----

// An in-force status on a requirement under a PRD is refused, naming the PRD
// and its status in a seal's words; so is one on a requirement part of no
// PRD, and proposed on a rejected one. Nothing is written.
func TestSetStatusRefusesAnInheritedStatus(t *testing.T) {
	w := testws.New(t, map[string]string{
		"initiative/ini_a1a1a1.md":  "---\nid: ini_a1a1a1\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n",
		"prd/prd_a1a1a1.md":         heldPRD("prd_a1a1a1", "proposed"),
		"requirement/req_a1a1a1.md": heldReq("req_a1a1a1", "part_of: [prd_a1a1a1]\n"),
		"requirement/req_b2b2b2.md": heldReq("req_b2b2b2", "part_of: [ini_a1a1a1]\n"),
		"requirement/req_c3c3c3.md": heldReq("req_c3c3c3", "status: rejected\npart_of: [prd_a1a1a1]\n"),
	})
	sync(t, w)
	before := w.Read("requirement/req_a1a1a1.md")
	sp := setStatus(t, w, []string{"req_a1a1a1", "req_b2b2b2"}, "accepted")
	wantResults(t, sp, TakesItsStatus, TakesItsStatus)
	if got := sp.Reason(sp.Outcomes[0]); got != "its prd prd_a1a1a1 is proposed; set the prd's status instead" {
		t.Errorf("reason = %q", got)
	}
	if got := sp.Reason(sp.Outcomes[1]); got != "it is part of no prd, so it reads as proposed until one takes it in" {
		t.Errorf("reason = %q", got)
	}
	if !sp.Empty() {
		t.Errorf("actions = %v", sp.Actions)
	}
	if w.Read("requirement/req_a1a1a1.md") != before {
		t.Error("the requirement changed")
	}
	for _, to := range []string{"proposed", "accepted"} {
		sp = setStatus(t, w, []string{"req_c3c3c3"}, to)
		wantResults(t, sp, TakesItsStatus)
		if got := sp.Reason(sp.Outcomes[0]); got != "it is rejected, which stands; putting it back in force is a hand edit" {
			t.Errorf("%s: reason = %q", to, got)
		}
	}
}

// Rejecting a requirement under an accepted PRD sets its own status, which
// then stands; the PRD stays accepted.
func TestSetStatusClosesAnInheritedStatus(t *testing.T) {
	w := prdWorkspace(t, "accepted")
	sp := setStatus(t, w, []string{"req_a1a1a1"}, "rejected")
	wantResults(t, sp, Changed)
	if o := sp.Outcomes[0]; o.From != "accepted" {
		t.Errorf("from = %q, want the held status", o.From)
	}
	if !slices.ContainsFunc(sp.Actions, func(a Action) bool { return a.What == "status accepted -> rejected" }) {
		t.Errorf("actions = %v", sp.Actions)
	}
	if err := Apply(w.Root, sp.Plan); err != nil {
		t.Fatal(err)
	}
	if h := w.Node("req_a1a1a1").HeldStatus(); h.Status != "rejected" || h.Inherited() {
		t.Errorf("held = %+v", h)
	}
	if got := w.Node("prd_a1a1a1").Status(); got != "accepted" {
		t.Errorf("prd status = %q", got)
	}
}

// ---- Sync ----

// Sync removes a stored in-force status from a requirement under a PRD, and
// leaves a closed one and one on a requirement part of no PRD.
func TestSyncDropsAStoredHeldStatus(t *testing.T) {
	w := testws.New(t, map[string]string{
		"initiative/ini_a1a1a1.md":  "---\nid: ini_a1a1a1\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n",
		"prd/prd_a1a1a1.md":         heldPRD("prd_a1a1a1", "proposed"),
		"requirement/req_a1a1a1.md": heldReq("req_a1a1a1", "status: accepted\npart_of: [prd_a1a1a1]\n"),
		"requirement/req_b2b2b2.md": heldReq("req_b2b2b2", "status: rejected\npart_of: [prd_a1a1a1]\n"),
		"requirement/req_c3c3c3.md": heldReq("req_c3c3c3", "status: proposed\npart_of: [ini_a1a1a1]\n"),
	})
	if !strings.Contains(problems(t, w), "req_a1a1a1 stores status `accepted`, but it takes its status from prd_a1a1a1, which is proposed") {
		t.Errorf("no warning before sync:\n%s", problems(t, w))
	}
	p := sync(t, w)
	if !slices.ContainsFunc(p.Actions, func(a Action) bool { return strings.Contains(a.What, "remove status accepted") }) {
		t.Errorf("actions = %v", p.Actions)
	}
	if strings.Contains(w.Read("requirement/req_a1a1a1.md"), "status:") {
		t.Errorf("req_a1a1a1 still stores a status:\n%s", w.Read("requirement/req_a1a1a1.md"))
	}
	if h := w.Node("req_a1a1a1").HeldStatus(); h.Status != "proposed" {
		t.Errorf("held = %+v", h)
	}
	for _, id := range []string{"req_b2b2b2", "req_c3c3c3"} {
		if !strings.Contains(w.Read("requirement/"+id+".md"), "status:") {
			t.Errorf("%s lost its status", id)
		}
	}
	if got := problems(t, w); strings.Contains(got, "stores status") {
		t.Errorf("still warns after sync:\n%s", got)
	}
}

// Sync never writes a PRD's status, even when every requirement under it
// once stored accepted.
func TestSyncNeverWritesAHolderStatus(t *testing.T) {
	w := testws.New(t, map[string]string{
		"prd/prd_a1a1a1.md":         heldPRD("prd_a1a1a1", "proposed"),
		"requirement/req_a1a1a1.md": heldReq("req_a1a1a1", "status: accepted\npart_of: [prd_a1a1a1]\n"),
		"requirement/req_b2b2b2.md": heldReq("req_b2b2b2", "status: accepted\npart_of: [prd_a1a1a1]\n"),
	})
	before := w.Read("prd/prd_a1a1a1.md")
	sync(t, w)
	sync(t, w)
	if got := w.Node("prd_a1a1a1").Status(); got != "proposed" {
		t.Errorf("prd status = %q", got)
	}
	if after := w.Read("prd/prd_a1a1a1.md"); strings.Contains(after, "status_set") || !strings.Contains(before, "status: proposed") {
		t.Errorf("prd:\n%s", after)
	}
}

// ---- Revise and Reopen ----

// Revising a requirement under an accepted PRD puts the PRD back to
// proposed, with a trail naming the requirement, and no PRD revision; the
// task stays accepted.
func TestReviseReopensTheHolder(t *testing.T) {
	w := prdWorkspace(t, "accepted")
	prdRevs := len(w.Node("prd_a1a1a1").Revisions)
	res := checked(t, w)
	p, err := Revise(res.Graph.Node("req_a1a1a1"), false, res.Broken(), today, "", Trail{Session: "s1", Actor: "who_a1a1a1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(w.Root, p); err != nil {
		t.Fatal(err)
	}
	prd := w.Node("prd_a1a1a1")
	s, ok := prd.StatusSet()
	want := graph.StatusSet{Status: "proposed", By: graph.SetByRevise, Changed: graph.Ref{Name: "req_a1a1a1"}, Session: "s1", Actor: "who_a1a1a1"}
	if prd.Status() != "proposed" || !ok || s != want {
		t.Errorf("prd status %q, trail %+v, %v", prd.Status(), s, ok)
	}
	if len(prd.Revisions) != prdRevs {
		t.Errorf("prd revisions %d, want %d", len(prd.Revisions), prdRevs)
	}
	if got := w.Node("task_a1a1a1").Status(); got != "accepted" {
		t.Errorf("task status = %q", got)
	}
	if !slices.ContainsFunc(p.Actions, func(a Action) bool {
		return strings.Contains(a.Path, "prd_a1a1a1") && strings.Contains(a.What, "status accepted -> proposed, since req_a1a1a1 changed")
	}) {
		t.Errorf("actions = %v", p.Actions)
	}
}

// Revising an accepted PRD itself puts it back to proposed too, whether the
// change is breaking or not, in the same plan as its new revision.
func TestReviseReopensTheLockedRecordItself(t *testing.T) {
	for _, breaking := range []bool{false, true} {
		w := prdWorkspace(t, "accepted")
		revs := len(w.Node("prd_a1a1a1").Revisions)
		res := checked(t, w)
		p, err := Revise(res.Graph.Node("prd_a1a1a1"), breaking, res.Broken(), today, "", Trail{Session: "s1"})
		if err != nil {
			t.Fatal(err)
		}
		if err := Apply(w.Root, p); err != nil {
			t.Fatal(err)
		}
		prd := w.Node("prd_a1a1a1")
		s, ok := prd.StatusSet()
		want := graph.StatusSet{Status: "proposed", By: graph.SetByRevise, Changed: graph.Ref{Name: "prd_a1a1a1"}, Session: "s1"}
		if prd.Status() != "proposed" || !ok || s != want {
			t.Errorf("breaking %v: status %q, trail %+v, %v", breaking, prd.Status(), s, ok)
		}
		if len(prd.Revisions) != revs+1 {
			t.Errorf("breaking %v: %d revisions, want %d", breaking, len(prd.Revisions), revs+1)
		}
	}
}

// An accepted PRD that nothing pins needs no new revision, but revising it
// still puts it back to proposed, rather than leaving it to be edited while
// accepted.
func TestReviseReopensALockedRecordNothingSeals(t *testing.T) {
	w := testws.New(t, map[string]string{"prd/prd_a1a1a1.md": heldPRD("prd_a1a1a1", "accepted")})
	res := checked(t, w)
	n := res.Graph.Node("prd_a1a1a1")
	revs := len(n.Revisions)
	require.False(t, n.Sealed(n.Revisions[revs-1].Rev), "something seals the PRD")
	p, err := Revise(n, true, res.Broken(), today, "", Trail{Session: "s1"})
	require.NoError(t, err)
	require.NoError(t, Apply(w.Root, p))
	prd := w.Node("prd_a1a1a1")
	assert.Equal(t, "proposed", prd.Status())
	assert.Len(t, prd.Revisions, revs)
}

// An accepted PRD and its requirements are locked, and the refusal names the
// PRD; a proposed PRD, its requirements and an accepted task aren't.
func TestCheckLocked(t *testing.T) {
	g := checked(t, prdWorkspace(t, "accepted")).Graph
	for _, id := range []string{"prd_a1a1a1", "req_a1a1a1"} {
		var locked *LockedError
		if err := CheckLocked(g.Node(id)); !errors.As(err, &locked) || *locked != (LockedError{ID: "prd_a1a1a1", Status: "accepted", To: "proposed"}) {
			t.Errorf("%s: %v", id, err)
		}
	}
	if err := CheckLocked(g.Node("task_a1a1a1")); err != nil {
		t.Errorf("an accepted task: %v", err)
	}
	g = checked(t, prdWorkspace(t, "proposed")).Graph
	for _, id := range []string{"prd_a1a1a1", "req_a1a1a1"} {
		if err := CheckLocked(g.Node(id)); err != nil {
			t.Errorf("%s, proposed: %v", id, err)
		}
	}
}

// Reopen alone, as mason new runs it on a requirement just created under an
// accepted PRD, puts the PRD back with a trail naming it; a broken PRD is
// refused.
func TestReopenOnNew(t *testing.T) {
	w := prdWorkspace(t, "accepted")
	w.Write("requirement/req_c3c3c3.md", heldReq("req_c3c3c3", "part_of: [prd_a1a1a1]\n"))
	res := checked(t, w)
	p, err := Reopen(res.Graph.Node("req_c3c3c3"), res.Broken(), graph.SetByNew, Trail{Session: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(w.Root, p); err != nil {
		t.Fatal(err)
	}
	s, ok := w.Node("prd_a1a1a1").StatusSet()
	if !ok || s != (graph.StatusSet{Status: "proposed", By: graph.SetByNew, Changed: graph.Ref{Name: "req_c3c3c3"}, Session: "s1"}) {
		t.Errorf("trail %+v, %v", s, ok)
	}
	if got := w.Node("task_a1a1a1").Status(); got != "accepted" {
		t.Errorf("task status = %q", got)
	}

	w = prdWorkspace(t, "accepted")
	w.Write("requirement/req_c3c3c3.md", heldReq("req_c3c3c3", "part_of: [prd_a1a1a1]\n"))
	res = checked(t, w)
	broken := Broken{"graph/prd/prd_a1a1a1.md": true}
	if _, err := Reopen(res.Graph.Node("req_c3c3c3"), broken, graph.SetByNew, Trail{}); err == nil || !strings.Contains(err.Error(), "has errors") {
		t.Errorf("broken prd: %v", err)
	}
}

// A PRD whose file can't be parsed has a status no one can read, so Reopen
// and Revise refuse rather than read the requirement as having nothing to
// reopen, and nothing is written.
func TestReopenRefusesAnUnreadableHolder(t *testing.T) {
	w := prdWorkspace(t, "accepted")
	w.Write("requirement/req_c3c3c3.md", heldReq("req_c3c3c3", "part_of: [prd_a1a1a1]\n"))
	w.Write("prd/prd_a1a1a1.md", "---\nid: prd_a1a1a1\ntitle: [unclosed\nstatus: accepted\n---\n")
	res := checked(t, w)
	want := "graph/prd/prd_a1a1a1.md can't be read"
	if _, err := Reopen(res.Graph.Node("req_c3c3c3"), res.Broken(), graph.SetByNew, Trail{}); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("reopen: %v", err)
	}
	if _, err := Revise(res.Graph.Node("req_a1a1a1"), false, res.Broken(), today, "", Trail{}); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("revise: %v", err)
	}
}

// A PRD that isn't accepted is left as it is, with no trail.
func TestReopenLeavesAHolderNotInAt(t *testing.T) {
	w := prdWorkspace(t, "proposed")
	before := w.Read("prd/prd_a1a1a1.md")
	w.Write("requirement/req_c3c3c3.md", heldReq("req_c3c3c3", "part_of: [prd_a1a1a1]\n"))
	res := checked(t, w)
	p, err := Reopen(res.Graph.Node("req_c3c3c3"), res.Broken(), graph.SetByNew, Trail{})
	if err != nil || !p.Empty() {
		t.Fatalf("plan %v, err %v", p, err)
	}
	if w.Read("prd/prd_a1a1a1.md") != before {
		t.Error("the prd changed")
	}
}

// Rewording one requirement after revise flags only its task's link, as
// mason stale lists links with a concern: no
// link to the PRD, none to the other requirement, and the PRD has no new
// revision.
func TestReopenFlagsOnlyTheChangedLinks(t *testing.T) {
	w := prdWorkspace(t, "accepted")
	prdRevs := len(w.Node("prd_a1a1a1").Revisions)
	res := checked(t, w)
	p, err := Revise(res.Graph.Node("req_a1a1a1"), true, res.Broken(), today, "", Trail{})
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(w.Root, p); err != nil {
		t.Fatal(err)
	}
	w.Edit("requirement/req_a1a1a1.md", "statement: Requirement req_a1a1a1", "statement: Requirement req_a1a1a1, reworded")
	sync(t, w)
	var flagged []string
	for _, e := range w.Load().Edges {
		if e.Concerns() != 0 {
			flagged = append(flagged, e.From.ID+" "+e.Name+" -> "+e.Target.ID)
		}
	}
	if !slices.Equal(flagged, []string{"task_a1a1a1 implements -> req_a1a1a1"}) {
		t.Errorf("flagged = %v", flagged)
	}
	if got := len(w.Node("prd_a1a1a1").Revisions); got != prdRevs {
		t.Errorf("prd revisions %d, want %d", got, prdRevs)
	}
}
