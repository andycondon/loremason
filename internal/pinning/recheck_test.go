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
	_, err := NewRecheck(edges, broken, recheckAt, nil)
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
	if _, err := NewRecheck(edges, broken, time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC), nil); err == nil || !strings.Contains(err.Error(), "ev_e2e2e2") {
		t.Errorf("a re-check before the doubt: err = %v", err)
	}
	re, err := NewRecheck(edges, broken, recheckAt, nil)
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
	_, err := NewRecheck(edges, Broken{}, recheckAt, nil)
	var nc *NotClearedError
	if !errors.As(err, &nc) || !strings.Contains(err.Error(), "changed without a new revision") {
		t.Errorf("err = %v, want a NotClearedError naming the unrevised change", err)
	}
	// As the commands call it, the file's errors refuse it first.
	if _, err := NewRecheck(edges, broken, recheckAt, nil); err == nil || !strings.Contains(err.Error(), "has errors") {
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
	if _, err := NewRecheck(edges, res.Broken(), recheckAt, nil); err == nil || !strings.Contains(err.Error(), "one record to one target") {
		t.Errorf("err = %v", err)
	}
}

func driftWorkspace(t *testing.T, extraPlan bool) *testws.Workspace {
	t.Helper()
	art := strings.Replace(promotedIssue, "created: 2026-11-22\n", "acked_fp: \"fp1:aaaaaaaaaaaa\"\ncreated: 2026-11-22\n", 1)
	files := map[string]string{
		"artifact/art_a1a1a1.md": art,
		"task/task_9w4hzd.md":    hollowedTask(),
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

// acknowledgedAgain is driftWorkspace after the issue's change was
// acknowledged: the artifact holds fp1:bbbbbbbbbbbb, the plan's link
// fp1:aaaaaaaaaaaa.
func acknowledgedAgain(t *testing.T, extraPlan bool) *testws.Workspace {
	t.Helper()
	w := driftWorkspace(t, extraPlan)
	res := checked(t, w)
	p, err := AcknowledgeChange(res.Graph.Node("art_a1a1a1"), fp(t, "fp1:bbbbbbbbbbbb"), res.Broken(), graph.Ref{})
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(w.Root, p); err != nil {
		t.Fatal(err)
	}
	return w
}

func TestRecheckWritesOnlyTheLink(t *testing.T) {
	w := acknowledgedAgain(t, true)
	g := checked(t, w).Graph
	if !concerned(g, "plan_k2x8wd") || !concerned(g, "plan_k3y9xe") {
		t.Fatal("both links should be reacknowledged")
	}
	art, other := w.Read("artifact/art_a1a1a1.md"), w.Read("plan/plan_k3y9xe.md")
	re, err := NewRecheck(g.Node("plan_k2x8wd").LinksTo(g.Node("task_9w4hzd")), checked(t, w).Broken(), recheckAt, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := re.Plan(graph.Ref{Name: "ev_f3f3f3"})
	for _, a := range p.Actions {
		if !strings.HasSuffix(a.Path, "plan_k2x8wd.md") {
			t.Errorf("an action outside the link: %v", a)
		}
	}
	if err := Apply(w.Root, p); err != nil {
		t.Fatal(err)
	}
	got := w.Read("plan/plan_k2x8wd.md")
	if !strings.Contains(got, "rev: 1") || !strings.Contains(got, "via: ev_f3f3f3") || !strings.Contains(got, "acked: \"fp1:bbbbbbbbbbbb\"") {
		t.Errorf("link after the re-check:\n%s", got)
	}
	if w.Read("artifact/art_a1a1a1.md") != art || w.Read("plan/plan_k3y9xe.md") != other {
		t.Error("the re-check wrote outside the link")
	}
	g = checked(t, w).Graph
	if concerned(g, "plan_k2x8wd") {
		t.Error("a concern left on the re-checked link")
	}
	if !concerned(g, "plan_k3y9xe") {
		t.Error("the other record's link cleared with this one")
	}
}

func TestRecheckOfAnUnpinnedWatchingLink(t *testing.T) {
	w := sheetWithPart(t, "sha256: \""+strings.Repeat("0", 64)+"\"\n")
	p, err := rehash(t, w, "art_aaaaaa")
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(w.Root, p); err != nil {
		t.Fatal(err)
	}
	edges, broken := recheckLinks(t, w, "part_h4n7kq", "art_aaaaaa")
	if edges[0].Concerns() != graph.Reacknowledged {
		t.Fatalf("concerns = %v", edges[0].Concerns())
	}
	o, _ := edges[0].Target.Outside()
	re, err := NewRecheck(edges, broken, recheckAt, diskOf(w).Sum)
	if err != nil {
		t.Fatal(err)
	}
	plan := re.Plan(graph.Ref{Name: "ev_f3f3f3"})
	want := "record `datasheets[0]` as checked against art_aaaaaa's acknowledgement " + o.Acked.String() + ": it still holds, as ev_f3f3f3 says"
	if len(plan.Actions) != 1 || plan.Actions[0].What != want {
		t.Errorf("actions = %v, want %q", plan.Actions, want)
	}
	sheet := w.Read("artifact/art_aaaaaa.md")
	if err := Apply(w.Root, plan); err != nil {
		t.Fatal(err)
	}
	if got := ackedOf(t, w, "part_h4n7kq"); len(got) != 1 || got[0] != o.Acked {
		t.Errorf("acked = %v, want %s", got, o.Acked)
	}
	if !strings.Contains(w.Read("part/part_h4n7kq.md"), "via: ev_f3f3f3") || w.Read("artifact/art_aaaaaa.md") != sheet {
		t.Error("the link has no via, or the sheet changed")
	}
	if edges, _ := recheckLinks(t, w, "part_h4n7kq", "art_aaaaaa"); edges[0].Concerns() != 0 {
		t.Error("a concern after the re-check")
	}
}

func TestNewRecheckRefusesAnUnacknowledgedChange(t *testing.T) {
	t.Run("an issue", func(t *testing.T) {
		w := driftWorkspace(t, false)
		g := observeB(t, w)
		_, err := NewRecheck(g.Node("plan_k2x8wd").LinksTo(g.Node("task_9w4hzd")), checked(t, w).Broken(), recheckAt, nil)
		var ue *UnacknowledgedError
		if !errors.As(err, &ue) {
			t.Fatalf("err = %v", err)
		}
		want := "the issue art_a1a1a1 names (tracked by task_9w4hzd) changed since it was last acknowledged; acknowledge it with mason rehash art_a1a1a1"
		if err.Error() != want {
			t.Errorf("err = %q, want %q", err, want)
		}
	})
	t.Run("a file", func(t *testing.T) {
		w := sheetWithPart(t, "sha256: \""+strings.Repeat("0", 64)+"\"\n")
		edges, broken := recheckLinks(t, w, "part_h4n7kq", "art_aaaaaa")
		_, err := NewRecheck(edges, broken, recheckAt, diskOf(w).Sum)
		want := "art_aaaaaa's file changed since its checksum was recorded; acknowledge it with mason rehash art_aaaaaa"
		if err == nil || err.Error() != want {
			t.Errorf("err = %v, want %q", err, want)
		}
	})
	t.Run("a reacknowledged link is still refused while a change is unacknowledged", func(t *testing.T) {
		w := acknowledgedAgain(t, false)
		res := checked(t, w)
		c, err := fingerprint.Parse("fp1:cccccccccccc")
		if err != nil {
			t.Fatal(err)
		}
		res.Graph.Observe(map[string]fingerprint.FP{"https://github.com/o/r/issues/1": c})
		edges := res.Graph.Node("plan_k2x8wd").LinksTo(res.Graph.Node("task_9w4hzd"))
		if _, err := NewRecheck(edges, res.Broken(), recheckAt, nil); !errors.As(err, new(*UnacknowledgedError)) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("a sum error doesn't refuse", func(t *testing.T) {
		w := sheetWithPart(t, "sha256: \""+strings.Repeat("0", 64)+"\"\n")
		edges, broken := recheckLinks(t, w, "part_h4n7kq", "art_aaaaaa")
		sumErr := func(graph.HeldFile) (string, error) { return "", errors.New("unreadable") }
		if _, err := NewRecheck(edges, broken, recheckAt, sumErr); errors.As(err, new(*UnacknowledgedError)) {
			t.Errorf("err = %v", err)
		}
	})
}
