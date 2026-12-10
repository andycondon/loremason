package pinning

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/fingerprint"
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

// hollowedTask is promotedTask with its Intent and progress removed, as
// Hollow leaves a task.
func hollowedTask() string {
	s := strings.Replace(promotedTask, "\n## Intent\n\nAdded back.\n", "", 1)
	return strings.Replace(s, "progress: todo\n", "", 1)
}

func TestAcknowledgeRecordsOnTheArtifact(t *testing.T) {
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": promotedIssue,
		"task/task_9w4hzd.md":    hollowedTask(),
		"plan/plan_k2x8wd.md":    promotedPlan,
	})
	sync(t, w)
	taskBefore := w.Read("task/task_9w4hzd.md")
	planBefore := w.Read("plan/plan_k2x8wd.md")
	fp, err := fingerprint.Parse("fp1:aaaaaaaaaaaa")
	if err != nil {
		t.Fatal(err)
	}

	res := checked(t, w)
	p, err := Acknowledge(res.Graph.Node("art_a1a1a1"), fp, res.Broken())
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(w.Root, p); err != nil {
		t.Fatal(err)
	}
	if got := w.Read("artifact/art_a1a1a1.md"); !strings.Contains(got, `acked_fp: "fp1:aaaaaaaaaaaa"`) {
		t.Errorf("acked_fp not written:\n%s", got)
	}
	if got := w.Read("task/task_9w4hzd.md"); got != taskBefore {
		t.Errorf("the task changed:\n%s", got)
	}
	if got, want := w.Read("plan/plan_k2x8wd.md"), strings.Replace(planBefore, "fp: \"fp1:7f7bb8099012\"}", "fp: \"fp1:7f7bb8099012\", acked: \"fp1:aaaaaaaaaaaa\"}", 1); got != want {
		t.Errorf("the plan = \n%s\nwant\n%s", got, want)
	}

	res = checked(t, w)
	other, _ := fingerprint.Parse("fp1:bbbbbbbbbbbb")
	p, err = Acknowledge(res.Graph.Node("art_a1a1a1"), other, res.Broken())
	if !errors.Is(err, ErrAlreadyAcknowledged) || p != nil {
		t.Errorf("second Acknowledge = %v, %v", p, err)
	}
}

func TestAcknowledgeRefusals(t *testing.T) {
	fp, _ := fingerprint.Parse("fp1:aaaaaaaaaaaa")
	t.Run("a task still holding the old field", func(t *testing.T) {
		w := testws.New(t, map[string]string{
			"artifact/art_a1a1a1.md": promotedIssue,
			"task/task_9w4hzd.md":    strings.Replace(hollowedTask(), "created: 2026-11-22\n", "issue_fp: \"fp1:bbbbbbbbbbbb\"\ncreated: 2026-11-22\n", 1),
		})
		res := checked(t, w)
		_, err := Acknowledge(res.Graph.Node("art_a1a1a1"), fp, res.Broken())
		var old *OldAckError
		if !errors.As(err, &old) {
			t.Fatalf("err = %v", err)
		}
		if want := "task_9w4hzd still holds issue_fp; run mason sync to move it to art_a1a1a1"; err.Error() != want {
			t.Errorf("err = %q, want %q", err, want)
		}
	})
	t.Run("not tracking, a zero fp, a task, a broken file", func(t *testing.T) {
		w := testws.New(t, map[string]string{
			"artifact/art_a1a1a1.md": promotedIssue,
			"task/task_9w4hzd.md":    hollowedTask(),
		})
		res := checked(t, w)
		if _, err := Acknowledge(res.Graph.Node("art_a1a1a1"), fingerprint.FP{}, res.Broken()); err == nil || !strings.Contains(err.Error(), "isn't an artifact tracking an outside source") {
			t.Errorf("zero fp: %v", err)
		}
		if _, err := Acknowledge(res.Graph.Node("task_9w4hzd"), fp, res.Broken()); err == nil || !strings.Contains(err.Error(), "isn't an artifact tracking an outside source") {
			t.Errorf("task: %v", err)
		}
		if _, err := Acknowledge(res.Graph.Node("art_a1a1a1"), fp, Broken{"graph/artifact/art_a1a1a1.md": true}); err == nil || !strings.Contains(err.Error(), "has errors") {
			t.Errorf("broken: %v", err)
		}
	})
	t.Run("an artifact nothing tracks", func(t *testing.T) {
		w := testws.New(t, map[string]string{"artifact/art_a1a1a1.md": promotedIssue})
		res := checked(t, w)
		if _, err := Acknowledge(res.Graph.Node("art_a1a1a1"), fp, res.Broken()); err == nil || !strings.Contains(err.Error(), "isn't an artifact tracking") {
			t.Errorf("untracked: %v", err)
		}
	})
}

// holdingOld is a hollowed task whose old acknowledgement field holds fp.
func holdingOld(id, fp string) string {
	s := strings.Replace(hollowedTask(), "task_9w4hzd", id, 1)
	if fp == "" {
		return s
	}
	return strings.Replace(s, "created: 2026-11-22\n", "issue_fp: \""+fp+"\"\ncreated: 2026-11-22\n", 1)
}

func TestSyncMovesOldAcks(t *testing.T) {
	const fpA = "fp1:aaaaaaaaaaaa"
	artWith := strings.Replace(promotedIssue, "created:", "acked_fp: \"fp1:cccccccccccc\"\ncreated:", 1)
	rows := []struct {
		name  string
		files map[string]string
		art   string // the field the artifact ends with
		gone  []string
	}{
		{"one holder", map[string]string{"artifact/art_a1a1a1.md": promotedIssue, "task/task_9w4hzd.md": holdingOld("task_9w4hzd", fpA)},
			`acked_fp: "` + fpA + `"`, []string{"task/task_9w4hzd.md"}},
		{"two agreeing", map[string]string{"artifact/art_a1a1a1.md": promotedIssue, "task/task_9w4hzd.md": holdingOld("task_9w4hzd", fpA), "task/task_5m2qxe.md": holdingOld("task_5m2qxe", fpA)},
			`acked_fp: "` + fpA + `"`, []string{"task/task_9w4hzd.md", "task/task_5m2qxe.md"}},
		{"artifact already holding", map[string]string{"artifact/art_a1a1a1.md": artWith, "task/task_9w4hzd.md": holdingOld("task_9w4hzd", fpA)},
			`acked_fp: "fp1:cccccccccccc"`, []string{"task/task_9w4hzd.md"}},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			w := testws.New(t, r.files)
			res := checked(t, w)
			p := Sync(res.Graph, res.Broken(), "2026-11-22")
			if len(p.Conflicts) != 0 {
				t.Fatalf("conflicts: %v", p.Conflicts)
			}
			if err := Apply(w.Root, p); err != nil {
				t.Fatal(err)
			}
			if got := w.Read("artifact/art_a1a1a1.md"); !strings.Contains(got, r.art) {
				t.Errorf("artifact lacks %s:\n%s", r.art, got)
			}
			for _, f := range r.gone {
				if got := w.Read(f); strings.Contains(got, "issue_fp") {
					t.Errorf("%s still holds issue_fp:\n%s", f, got)
				}
			}
			res = checked(t, w)
			if p := Sync(res.Graph, res.Broken(), "2026-11-22"); !p.Empty() || len(p.Conflicts) != 0 {
				t.Errorf("second Sync: %v, %v", p.Actions, p.Conflicts)
			}
		})
	}
}

func TestSyncLeavesConflictingOldAcksAlone(t *testing.T) {
	t.Run("disagree", func(t *testing.T) {
		w := testws.New(t, map[string]string{
			"artifact/art_a1a1a1.md": promotedIssue,
			"task/task_9w4hzd.md":    holdingOld("task_9w4hzd", "fp1:aaaaaaaaaaaa"),
			"task/task_5m2qxe.md":    holdingOld("task_5m2qxe", "fp1:bbbbbbbbbbbb"),
		})
		res := checked(t, w)
		p := Sync(res.Graph, res.Broken(), "2026-11-22")
		if len(p.Conflicts) != 1 || p.Conflicts[0].Artifact.ID != "art_a1a1a1" {
			t.Fatalf("conflicts = %v", p.Conflicts)
		}
		for _, a := range p.Actions {
			if strings.Contains(a.What, "issue_fp") {
				t.Errorf("action on a conflict: %v", a)
			}
		}
		want := "task_5m2qxe (fp1:bbbbbbbbbbbb) and task_9w4hzd (fp1:aaaaaaaaaaaa) hold different acknowledgements of art_a1a1a1; remove the wrong issue_fp, then run mason sync"
		got := (&AckConflictError{Conflicts: p.Conflicts}).Error()
		if got != want && got != strings.Replace(want, "task_5m2qxe (fp1:bbbbbbbbbbbb) and task_9w4hzd (fp1:aaaaaaaaaaaa)", "task_9w4hzd (fp1:aaaaaaaaaaaa) and task_5m2qxe (fp1:bbbbbbbbbbbb)", 1) {
			t.Errorf("Error() = %q", got)
		}
		if err := Apply(w.Root, p); err != nil {
			t.Fatal(err)
		}
		if got := w.Read("artifact/art_a1a1a1.md"); strings.Contains(got, "acked_fp") {
			t.Errorf("the artifact gained an acknowledgement:\n%s", got)
		}
		for f, fp := range map[string]string{"task/task_9w4hzd.md": "fp1:aaaaaaaaaaaa", "task/task_5m2qxe.md": "fp1:bbbbbbbbbbbb"} {
			if got := w.Read(f); !strings.Contains(got, `issue_fp: "`+fp+`"`) {
				t.Errorf("%s lost its issue_fp:\n%s", f, got)
			}
		}
	})
	t.Run("a broken holder", func(t *testing.T) {
		w := testws.New(t, map[string]string{
			"artifact/art_a1a1a1.md": promotedIssue,
			"task/task_9w4hzd.md":    holdingOld("task_9w4hzd", "fp1:aaaaaaaaaaaa"),
		})
		res := checked(t, w)
		path := "graph/task/task_9w4hzd.md"
		p := Sync(res.Graph, Broken{path: true}, "2026-11-22")
		if len(p.Conflicts) != 0 {
			t.Errorf("conflicts = %v", p.Conflicts)
		}
		if !slices.Contains(p.Skipped, path) {
			t.Errorf("Skipped = %v", p.Skipped)
		}
		for _, a := range p.Actions {
			if strings.Contains(a.What, "issue_fp") || strings.Contains(a.What, "acked_fp") {
				t.Errorf("moved around a broken holder: %v", a)
			}
		}
	})
}
