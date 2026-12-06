package pinning

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/testws"
)

var recheckAt = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

func recheckLinks(t *testing.T, w *testws.Workspace, from, to string) ([]*graph.Edge, Broken) {
	t.Helper()
	res := checked(t, w)
	return res.Graph.Node(from).LinksTo(res.Graph.Node(to)), res.Broken()
}

func TestRecheckRefusesAFallenTarget(t *testing.T) {
	w := testws.New(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief, "task/task_9w4hzd.md": testws.Task})
	sync(t, w)
	w.Edit("belief/bel_7k3m9q.md", "status: held", "status: incorrect")
	edges, broken := recheckLinks(t, w, "task_9w4hzd", "bel_7k3m9q")
	_, err := NewRecheck(edges, broken, recheckAt)
	var closed *ClosedTargetError
	if !errors.As(err, &closed) || closed.Status != "incorrect" {
		t.Errorf("err = %v, want a ClosedTargetError for incorrect", err)
	}
}

const doubtedBelief = "---\nid: bel_b1b1b1\ntitle: Belief\nclaim: it is so\nstatus: held\nasserted_by: agent\nsupport: [{id: s1, evidence: ev_e1e1e1, direction: supports}]\ncreated: 2026-11-22\n---\n\nBody.\n"

func doubtedWorkspace(t *testing.T) *testws.Workspace {
	t.Helper()
	ev := func(id, title string, lines ...string) string {
		return "---\nid: " + id + "\ntitle: " + title + "\n" + strings.Join(lines, "\n") + "\ncreated: 2026-11-22\n---\n\nBody.\n"
	}
	w := testws.New(t, map[string]string{
		"belief/bel_b1b1b1.md":   doubtedBelief,
		"evidence/ev_e1e1e1.md":  ev("ev_e1e1e1", "Old", "observed_at: 2026-11-22T10:00:00Z", "from: []"),
		"evidence/ev_e2e2e2.md":  ev("ev_e2e2e2", "New", "observed_at: 2026-11-23T10:00:00Z", "from: []", "undermines: [ev_e1e1e1]"),
		"decision/dec_d1d1d1.md": ev("decision", "Dec", "status: accepted", "relies_on: [bel_b1b1b1]"),
		"task/task_9w4hzd.md":    testws.Task,
	})
	w.Edit("decision/dec_d1d1d1.md", "id: decision", "id: dec_d1d1d1")
	sync(t, w)
	return w
}

func TestRecheckRepinsADoubtedLinkToTheSameRevision(t *testing.T) {
	w := doubtedWorkspace(t)
	edges, broken := recheckLinks(t, w, "dec_d1d1d1", "bel_b1b1b1")
	if _, err := NewRecheck(edges, broken, time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)); err == nil || !strings.Contains(err.Error(), "ev_e2e2e2") {
		t.Errorf("a re-check before the doubt: err = %v", err)
	}
	re, err := NewRecheck(edges, broken, recheckAt)
	if err != nil {
		t.Fatal(err)
	}
	if len(re.Links) != 1 {
		t.Fatalf("links = %d", len(re.Links))
	}
	if err := Apply(w.Root, re.Plan(graph.Ref{Name: "ev_f3f3f3"})); err != nil {
		t.Fatal(err)
	}
	bel := w.Node("bel_b1b1b1")
	want := "{to: bel_b1b1b1, rev: 1, fp: \"" + bel.Fingerprint().String() + "\", via: ev_f3f3f3}"
	if dec := w.Read("decision/dec_d1d1d1.md"); !strings.Contains(dec, want) {
		t.Errorf("want %s in:\n%s", want, dec)
	}
}

func TestRecheckRefusesATargetEditedWithoutARevision(t *testing.T) {
	w := doubtedWorkspace(t)
	w.Edit("belief/bel_b1b1b1.md", "claim: it is so", "claim: it is not so")
	edges, broken := recheckLinks(t, w, "dec_d1d1d1", "bel_b1b1b1")
	// With the file's error ignored, the reason comes through.
	_, err := NewRecheck(edges, Broken{}, recheckAt)
	var nc *NotClearedError
	if !errors.As(err, &nc) || !strings.Contains(err.Error(), "changed without a new revision") {
		t.Errorf("err = %v, want a NotClearedError naming the unrevised change", err)
	}
	// As the commands call it, the file's errors refuse it first.
	if _, err := NewRecheck(edges, broken, recheckAt); err == nil || !strings.Contains(err.Error(), "has errors") {
		t.Errorf("with the file broken: err = %v", err)
	}
}

func TestRecheckRefusesLinksFromTwoRecords(t *testing.T) {
	w := doubtedWorkspace(t)
	w.Edit("task/task_9w4hzd.md", "relies_on: [bel_7k3m9q]", "relies_on: [bel_b1b1b1]")
	sync(t, w)
	res := checked(t, w)
	bel := res.Graph.Node("bel_b1b1b1")
	edges := slices.Concat(res.Graph.Node("dec_d1d1d1").LinksTo(bel), res.Graph.Node("task_9w4hzd").LinksTo(bel))
	if len(edges) != 2 {
		t.Fatalf("edges = %d", len(edges))
	}
	if _, err := NewRecheck(edges, res.Broken(), recheckAt); err == nil || !strings.Contains(err.Error(), "one record to one target") {
		t.Errorf("err = %v", err)
	}
}

func driftWorkspace(t *testing.T, extraPlan bool) *testws.Workspace {
	t.Helper()
	task := strings.Replace(hollowedTask(), "created: 2026-11-22\n", "issue_fp: \"fp1:aaaaaaaaaaaa\"\ncreated: 2026-11-22\n", 1)
	files := map[string]string{
		"artifact/art_a1a1a1.md": promotedIssue,
		"task/task_9w4hzd.md":    task,
		"plan/plan_k2x8wd.md":    promotedPlan,
	}
	if extraPlan {
		files["plan/plan_k3y9xe.md"] = strings.NewReplacer("plan_k2x8wd", "plan_k3y9xe", "status: accepted", "status: proposed").Replace(promotedPlan)
	}
	w := testws.New(t, files)
	sync(t, w)
	return w
}

func observeB(t *testing.T, w *testws.Workspace) *graph.Graph {
	t.Helper()
	res := checked(t, w)
	b, err := fingerprint.Parse("fp1:bbbbbbbbbbbb")
	if err != nil {
		t.Fatal(err)
	}
	res.Graph.Observe(map[string]fingerprint.FP{"https://github.com/o/r/issues/1": b})
	return res.Graph
}

func concerned(g *graph.Graph, from string) bool {
	for _, e := range g.Node(from).LinksTo(g.Node("task_9w4hzd")) {
		if e.Concerns() != 0 {
			return true
		}
	}
	return false
}

func TestRecheckAcknowledgesADriftedIssue(t *testing.T) {
	w := driftWorkspace(t, false)
	g := observeB(t, w)
	if !concerned(g, "plan_k2x8wd") {
		t.Fatal("the link isn't drifted")
	}
	edges := g.Node("plan_k2x8wd").LinksTo(g.Node("task_9w4hzd"))
	re, err := NewRecheck(edges, checked(t, w).Broken(), recheckAt)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(w.Root, re.Plan(graph.Ref{Name: "ev_f3f3f3"})); err != nil {
		t.Fatal(err)
	}
	if got := w.Read("task/task_9w4hzd.md"); !strings.Contains(got, `issue_fp: "fp1:bbbbbbbbbbbb"`) {
		t.Errorf("issue_fp not moved:\n%s", got)
	}
	got := w.Read("plan/plan_k2x8wd.md")
	if !strings.Contains(got, "rev: 1") || !strings.Contains(got, "via: ev_f3f3f3") {
		t.Errorf("pin after the re-check:\n%s", got)
	}
	if concerned(observeB(t, w), "plan_k2x8wd") {
		t.Error("still a concern after Observe of B")
	}
	if g := checked(t, w).Graph; concerned(g, "plan_k2x8wd") {
		t.Error("a concern in a fresh checkout")
	}
	if concerned(observeB(t, w), "plan_k2x8wd") {
		t.Error("a concern after observing again")
	}
}

func TestRecheckNamesTheOtherRecordsItClears(t *testing.T) {
	w := driftWorkspace(t, true)
	if b := checked(t, w).Broken(); len(b) != 0 {
		t.Fatalf("broken: %v", b)
	}
	g := observeB(t, w)
	if !concerned(g, "plan_k2x8wd") || !concerned(g, "plan_k3y9xe") {
		t.Fatal("both links should be drifted")
	}
	re, err := NewRecheck(g.Node("plan_k2x8wd").LinksTo(g.Node("task_9w4hzd")), checked(t, w).Broken(), recheckAt)
	if err != nil {
		t.Fatal(err)
	}
	p := re.Plan(graph.Ref{Name: "ev_f3f3f3"})
	found := false
	for _, a := range p.Actions {
		if strings.HasSuffix(a.Path, "task_9w4hzd.md") {
			found = strings.HasSuffix(a.What, "; this also clears the issue change for plan_k3y9xe")
		}
	}
	if !found {
		t.Errorf("actions = %v", p.Actions)
	}
	if err := Apply(w.Root, p); err != nil {
		t.Fatal(err)
	}
	g = observeB(t, w)
	if concerned(g, "plan_k2x8wd") || concerned(g, "plan_k3y9xe") {
		t.Error("a link still has a concern")
	}
}
