package pinning

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/testws"
)

const oldShapeTask = `---
id: task_9w4hzd
title: Report unreadable files
status: accepted
created: 2026-11-22
---

## Outcome
validate names any file it can't read.

## Approach
Catch the error where it happens.
`

const oldShapePlan = `---
id: plan_k2x8wd
title: Plan for reporting unreadable files
status: accepted
derived_from: task_9w4hzd
created: 2026-11-22
---

Catch the error, report it.
`

// A task accepted before tasks had sections, sealed by a plan's pin, can be
// brought into the new shape: the missing headings fail validate but don't
// make the file broken, so revise and sync still work on it.
func TestOldShapeTaskMigratesToTheNewShape(t *testing.T) {
	w := testws.New(t, map[string]string{
		"task/task_9w4hzd.md": oldShapeTask,
		"plan/plan_k2x8wd.md": oldShapePlan,
	})
	sync(t, w)
	if got := w.Read("plan/plan_k2x8wd.md"); !strings.Contains(got, "to: task_9w4hzd, rev: 1") {
		t.Fatalf("revision 1 isn't sealed by the plan's pin:\n%s", got)
	}

	// (a) Four content errors, none of which breaks the file.
	res := checked(t, w)
	content := 0
	for _, d := range res.Diagnostics {
		if d.Severity == diag.Content && strings.HasSuffix(d.Path, "task_9w4hzd.md") {
			content++
		}
	}
	if content != 4 {
		t.Errorf("content errors = %d, want 4:\n%s", content, problems(t, w))
	}
	if errs, _ := res.Diagnostics.Count(); errs != 4 {
		t.Errorf("errors = %d, want 4", errs)
	}
	if b := res.Broken(); len(b) != 0 {
		t.Errorf("broken: %v", b)
	}

	// (b) A non-breaking revise succeeds, sealing revision 1.
	revise(t, w, "task_9w4hzd", false)

	// (c) Add the four headings.
	w.Edit("task/task_9w4hzd.md", "## Outcome\nvalidate", "## Intent\nvalidate")
	w.Edit("task/task_9w4hzd.md", "## Approach\n", "## Value\n\n## Scope\n\n## Acceptance criteria\n\nCatch")
	for _, h := range []string{"## Intent", "## Value", "## Scope", "## Acceptance criteria"} {
		if !strings.Contains(w.Read("task/task_9w4hzd.md"), h) {
			t.Fatalf("missing %s:\n%s", h, w.Read("task/task_9w4hzd.md"))
		}
	}

	// (d) Sync succeeds. The change is non-breaking, so the plan's pin moves
	// to revision 2 without the plan going stale.
	sync(t, w)
	if got := w.Read("plan/plan_k2x8wd.md"); !strings.Contains(got, "to: task_9w4hzd, rev: 2") {
		t.Errorf("the plan's pin didn't follow the non-breaking revision:\n%s", got)
	}
	if stale := w.Stale(); len(stale) != 0 {
		t.Errorf("stale: %v", stale)
	}
	if n := w.Node("task_9w4hzd"); n.Current().Rev != 2 || n.Current().FP != n.Fingerprint() {
		t.Errorf("task revisions: %+v", n.Revisions)
	}

	// (e) No section errors remain.
	if got := problems(t, w); strings.Contains(got, "section") {
		t.Errorf("section errors remain:\n%s", got)
	}
}
