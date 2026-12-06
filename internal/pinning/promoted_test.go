package pinning

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/testws"
)

const promotedIssue = `---
id: art_a1a1a1
title: Issue
kind: issue
url: https://github.com/o/r/issues/1
created: 2026-11-22
---
`

const promotedTask = `---
id: task_9w4hzd
title: Report unreadable files
status: accepted
tracked_in: [art_a1a1a1]
progress: todo
created: 2026-11-22
---

Promoted to [o/r#1](https://github.com/o/r/issues/1).

## Intent

Added back.
`

const promotedPlan = `---
id: plan_k2x8wd
title: Plan for reporting unreadable files
status: accepted
derived_from: task_9w4hzd
created: 2026-11-22
---

Catch the error, report it.
`

// A promoted task that has been filled back in fails validate, but the errors
// don't break the file: revise and sync still work, and trimming it back to
// its link clears them.
func TestAPromotedTaskFilledBackInCanStillBeRevised(t *testing.T) {
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": promotedIssue,
		"task/task_9w4hzd.md":    promotedTask,
		"plan/plan_k2x8wd.md":    promotedPlan,
	})
	sync(t, w)
	if got := w.Read("plan/plan_k2x8wd.md"); !strings.Contains(got, "to: task_9w4hzd, rev: 1") {
		t.Fatalf("revision 1 isn't sealed by the plan's pin:\n%s", got)
	}

	res := checked(t, w)
	content := 0
	for _, d := range res.Diagnostics {
		if d.Severity == diag.Content && strings.HasSuffix(d.Path, "task_9w4hzd.md") {
			content++
		}
	}
	if content != 2 {
		t.Errorf("content errors = %d, want 2:\n%s", content, problems(t, w))
	}
	if b := res.Broken(); len(b) != 0 {
		t.Errorf("broken: %v", b)
	}

	revise(t, w, "task_9w4hzd", false)

	w.Edit("task/task_9w4hzd.md", "\n## Intent\n\nAdded back.\n", "")
	w.Edit("task/task_9w4hzd.md", "progress: todo\n", "")
	sync(t, w)
	if got := w.Read("plan/plan_k2x8wd.md"); !strings.Contains(got, "to: task_9w4hzd, rev: 2") {
		t.Errorf("the plan's pin didn't follow the non-breaking revision:\n%s", got)
	}
	if stale := w.Stale(); len(stale) != 0 {
		t.Errorf("stale: %v", stale)
	}
	if got := problems(t, w); strings.Contains(got, "promoted task") {
		t.Errorf("promoted errors remain:\n%s", got)
	}
}
