package pinning

import (
	"errors"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/testws"
)

func load(t *testing.T, records map[string]string) *graph.Graph {
	t.Helper()
	return testws.New(t, records).Load()
}

// A requirement with three revisions; revision 2 is breaking or not.
func requirement(r2 string) string {
	return `---
id: req_5txk3a
title: Unreadable files
statement: validate reports unreadable files clearly
status: accepted
revisions:
  - {rev: 1, date: 2026-11-22, fp: "fp1:000000000001", statement: a}
  - {rev: 2, date: 2026-11-23, fp: "fp1:000000000002", change: ` + r2 + `, statement: b}
  - {rev: 3, date: 2026-11-24, fp: "fp1:000000000003", change: non_breaking}
created: 2026-11-22
---
`
}

const task = `---
id: task_9w4hzd
title: Report them
status: accepted
implements:
  - {to: req_5txk3a, rev: 1, fp: "fp1:000000000001"}
relies_on: [req_5txk3a@r1]
created: 2026-11-22
---
`

func actions(p *Plan) string {
	var out []string
	for _, a := range p.Actions {
		out = append(out, a.String())
	}
	return strings.Join(out, "\n")
}

func TestRepinOnlyAcrossNonBreakingRevisions(t *testing.T) {
	quiet := actions(Sync(load(t, map[string]string{"requirement/req_5txk3a.md": requirement("non_breaking"), "task/task_9w4hzd.md": task}), nil, today))
	if !strings.Contains(quiet, "re-pin `implements[0]` to req_5txk3a@r3") {
		t.Errorf("revisions 2 and 3 are non-breaking, so the pin should move:\n%s", quiet)
	}
	held := actions(Sync(load(t, map[string]string{"requirement/req_5txk3a.md": requirement("breaking"), "task/task_9w4hzd.md": task}), nil, today))
	if strings.Contains(held, "re-pin") {
		t.Errorf("revision 2 is breaking, so the link needs a re-check, not a quiet re-pin:\n%s", held)
	}
}

func TestBareLinkPinsTheRevisionItNames(t *testing.T) {
	p := Sync(load(t, map[string]string{"requirement/req_5txk3a.md": requirement("breaking"), "task/task_9w4hzd.md": task}), nil, today)
	// Revision 2 is breaking, so the link stays on the revision it names.
	if got := actions(p); !strings.Contains(got, "pin `relies_on[0]` to req_5txk3a@r1") || strings.Contains(got, "since every revision") {
		t.Errorf("got:\n%s", actions(p))
	}
}

func TestBrokenFilesAndLinksToThemAreSkipped(t *testing.T) {
	g := load(t, map[string]string{"requirement/req_5txk3a.md": requirement("non_breaking"), "task/task_9w4hzd.md": task})
	p := Sync(g, map[string]bool{"graph/requirement/req_5txk3a.md": true}, today)
	// The task itself is fine, so it still gets its revision 1; only its
	// links to the broken requirement are left alone.
	if actions(p) != "graph/task/task_9w4hzd.md: write revision 1" || len(p.Skipped) != 1 {
		t.Errorf("actions:\n%s\nskipped: %v", actions(p), p.Skipped)
	}
}

func TestApplyRefusesAFileThatChangedAndWritesNothing(t *testing.T) {
	files := map[string]string{"requirement/req_5txk3a.md": requirement("non_breaking"), "task/task_9w4hzd.md": task}
	w := testws.New(t, files)
	p := Sync(w.Load(), nil, today) // writes to both files
	w.Write("task/task_9w4hzd.md", task+"\nEdited meanwhile.\n")
	if err := Apply(w.Root, p); err == nil || !strings.Contains(err.Error(), "changed after it was read") {
		t.Fatalf("got %v", err)
	}
	if w.Read("requirement/req_5txk3a.md") != files["requirement/req_5txk3a.md"] {
		t.Error("another file was written before the refusal")
	}
}

// Two links from one task to one belief go stale together, and one re-check
// re-pins both, with the same via.
func TestRecheckRepinsEveryLinkToTheBeliefTogether(t *testing.T) {
	rel := strings.Replace(testws.Task, "relies_on: [bel_7k3m9q]", "relies_on: [bel_7k3m9q, bel_7k3m9q]", 1)
	w := testws.New(t, map[string]string{
		"belief/bel_7k3m9q.md": testws.Belief,
		"task/task_9w4hzd.md":  rel,
	})
	sync(t, w)
	revise(t, w, "bel_7k3m9q", true)
	w.Edit("belief/bel_7k3m9q.md", "claim: validate doesn't handle non-UTF-8 input", "claim: validate doesn't handle Latin-1 input")
	sync(t, w)
	if stale := w.Stale(); len(stale) != 2 {
		t.Fatalf("both links should be stale, got %v", stale)
	}

	w.Write("evidence/ev_m3q8vb.md", "---\nid: ev_m3q8vb\ntitle: The task still holds\nobserved_at: 2026-11-29\nabout: task_9w4hzd\ncreated: 2026-11-29\n---\n\nStill holds: the outcome doesn't depend on which encodings fail.\n")
	g := w.Load()
	plan, err := Recheck(g.Node("task_9w4hzd").LinksTo(g.Node("bel_7k3m9q")), graph.Ref{Name: "ev_m3q8vb"})
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(actions(plan), "re-pin"); n != 2 {
		t.Errorf("one plan should re-pin both links, got %d:\n%s", n, actions(plan))
	}
	if err := Apply(w.Root, plan); err != nil {
		t.Fatal(err)
	}
	if stale := w.Stale(); len(stale) != 0 {
		t.Errorf("still stale after the re-check: %v", stale)
	}
	if n := strings.Count(w.Read("task/task_9w4hzd.md"), "via: ev_m3q8vb}"); n != 2 {
		t.Errorf("both pins should name the evidence, got %d:\n%s", n, w.Read("task/task_9w4hzd.md"))
	}
}

// A plan derived from a task that has been superseded can't be re-checked
// against it: nothing is planned, and the error says what to do instead.
func TestRecheckRefusesATargetThatIsNoLongerInForce(t *testing.T) {
	w := testws.New(t, map[string]string{
		"belief/bel_7k3m9q.md": testws.Belief,
		"task/task_9w4hzd.md":  strings.Replace(testws.Task, "status: accepted", "status: superseded", 1),
		"plan/plan_k2x8wd.md":  beliefChangePlan,
	})
	g := w.Load()
	plan, err := Recheck(g.Node("plan_k2x8wd").LinksTo(g.Node("task_9w4hzd")), graph.Ref{Name: "ev_m3q8vb"})
	var closed *ClosedTargetError
	if !errors.As(err, &closed) {
		t.Fatalf("want a *ClosedTargetError, got %v", err)
	}
	if plan != nil {
		t.Errorf("no plan should be made, got %s", actions(plan))
	}
	if want := "task_9w4hzd is superseded, so it can't still hold; drop the link, or point it at what replaced it"; err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
}

// The error names the successors that replace a closed target.
func TestClosedTargetErrorNamesTheSuccessors(t *testing.T) {
	e := &ClosedTargetError{
		Target:     &graph.Node{ID: "dec_x"},
		Status:     "superseded",
		Successors: []*graph.Node{{ID: "dec_y"}, {ID: "dec_z"}},
	}
	if want := "dec_x is superseded, so it can't still hold; drop the link, or point it at its successor dec_y or dec_z"; e.Error() != want {
		t.Errorf("error = %q, want %q", e.Error(), want)
	}
}

// A link with no concern needs no re-check.
func TestRecheckNeedsAConcern(t *testing.T) {
	w := beliefChangeBefore(t)
	g := w.Load()
	plan, err := Recheck(g.Node("task_9w4hzd").LinksTo(g.Node("bel_7k3m9q")), graph.Ref{Name: "ev_m3q8vb"})
	if !errors.Is(err, ErrNoConcern) {
		t.Errorf("want ErrNoConcern, got %v", err)
	}
	if plan != nil {
		t.Errorf("no plan should be made, got %s", actions(plan))
	}
}
