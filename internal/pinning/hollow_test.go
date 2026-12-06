package pinning

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
)

const hollowIssue = `---
id: art_a1a1a1
title: o/r#1
kind: issue
url: https://github.com/o/r/issues/1
created: 2026-11-22
---
`

const readyTask = `---
id: task_9w4hzd
title: Report unreadable files
status: accepted
progress: in_progress
part_of: []
created: 2026-11-22
---

## Intent

Say which file could not be read.

## Acceptance criteria

` + "```gherkin" + `
Feature: reporting

  Scenario: an unreadable file
    Given a file that cannot be read
    When validate runs
    Then it names the file
` + "```" + `
`

const hollowPlan = `---
id: plan_k2x8wd
title: Plan for reporting unreadable files
status: accepted
derived_from: task_9w4hzd
created: 2026-11-22
---

Catch the error, report it.
`

func tryHollow(t *testing.T, w *testws.Workspace, task, artifact string) (*Plan, error) {
	t.Helper()
	res := checked(t, w)
	n, err := res.Graph.Lookup(task)
	if err != nil {
		t.Fatal(err)
	}
	a, err := res.Graph.Lookup(artifact)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Hollow(n, a, res.Broken(), today, "")
	if err != nil {
		return nil, err
	}
	if err := Apply(w.Root, p); err != nil {
		t.Fatal(err)
	}
	return p, nil
}

func TestHollowEditsAnUnpinnedTaskInPlace(t *testing.T) {
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": hollowIssue,
		"task/task_9w4hzd.md":    readyTask,
	})
	sync(t, w)
	if _, err := tryHollow(t, w, "task_9w4hzd", "art_a1a1a1"); err != nil {
		t.Fatal(err)
	}
	sync(t, w)
	got := w.Read("task/task_9w4hzd.md")
	for _, want := range []string{"tracked_in:\n  - art_a1a1a1\n", "\nPromoted to [o/r#1](https://github.com/o/r/issues/1).\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, got)
		}
	}
	for _, gone := range []string{"progress", "## Intent", "rev: 2"} {
		if strings.Contains(got, gone) {
			t.Errorf("still has %q:\n%s", gone, got)
		}
	}
	if p := problems(t, w); p != "" {
		t.Errorf("not clean:\n%s", p)
	}
	res := checked(t, w)
	if n := res.Graph.Node("task_9w4hzd"); n.Progress() != "" || !n.Promoted() {
		t.Errorf("progress %q, promoted %v", n.Progress(), n.Promoted())
	}
}

func TestHollowOpensANonBreakingRevisionForAPinnedTask(t *testing.T) {
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": hollowIssue,
		"task/task_9w4hzd.md":    readyTask,
		"plan/plan_k2x8wd.md":    hollowPlan,
	})
	sync(t, w)
	if _, err := tryHollow(t, w, "task_9w4hzd", "art_a1a1a1"); err != nil {
		t.Fatal(err)
	}
	sync(t, w)
	if got := w.Read("plan/plan_k2x8wd.md"); !strings.Contains(got, "to: task_9w4hzd, rev: 2") {
		t.Errorf("the plan isn't re-pinned:\n%s", got)
	}
	if got := w.Read("task/task_9w4hzd.md"); !strings.Contains(got, "rev: 2") || strings.Contains(got, "breaking: true") {
		t.Errorf("want a non-breaking revision 2:\n%s", got)
	}
	res := checked(t, w)
	for _, e := range res.Graph.Edges {
		if e.Concerns() != 0 {
			t.Errorf("%s -> %s has concerns %v", e.From.ID, e.Target.ID, e.Concerns())
		}
	}
	if p := problems(t, w); p != "" {
		t.Errorf("not clean:\n%s", p)
	}
}

func TestHollowRefusesWhatReviseRefusesAndChangesNothing(t *testing.T) {
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": hollowIssue,
		"task/task_9w4hzd.md":    readyTask,
		"plan/plan_k2x8wd.md":    hollowPlan,
	})
	sync(t, w)
	// The meaning changed under a pin, which check reports as an error in the file.
	w.Edit("task/task_9w4hzd.md", "Say which file", "Name the file")
	before := w.Read("task/task_9w4hzd.md")
	_, err := tryHollow(t, w, "task_9w4hzd", "art_a1a1a1")
	if err == nil || !strings.Contains(err.Error(), "has errors; fix them first") {
		t.Fatalf("err = %v", err)
	}
	if w.Read("task/task_9w4hzd.md") != before {
		t.Error("the task changed")
	}
}

func TestHollowRefusals(t *testing.T) {
	notReady := strings.Replace(readyTask, "Say which file could not be read.", "", 1)
	for _, c := range []struct {
		name, task, artifact, want string
	}{
		{"not ready", notReady, hollowIssue, "write Intent first"},
		{"not an issue", readyTask, strings.Replace(hollowIssue, "kind: issue", "kind: page", 1), "isn't an issue with a url"},
		{"no url", readyTask, strings.Replace(hollowIssue, "url: https://github.com/o/r/issues/1\n", "", 1), "isn't an issue with a url"},
		{"already promoted", strings.Replace(readyTask, "part_of: []", "tracked_in: art_a1a1a1", 1), hollowIssue, "already promoted"},
	} {
		w := testws.New(t, map[string]string{"artifact/art_a1a1a1.md": c.artifact, "task/task_9w4hzd.md": c.task})
		before := w.Read("task/task_9w4hzd.md")
		if _, err := tryHollow(t, w, "task_9w4hzd", "art_a1a1a1"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
		if w.Read("task/task_9w4hzd.md") != before {
			t.Errorf("%s: the task changed", c.name)
		}
	}
}

func TestHollowRefusesAPendingBreakingRevision(t *testing.T) {
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": hollowIssue,
		"task/task_9w4hzd.md":    readyTask,
		"plan/plan_k2x8wd.md":    hollowPlan,
	})
	sync(t, w)
	revise(t, w, "task_9w4hzd", true)
	before := w.Read("task/task_9w4hzd.md")
	_, err := tryHollow(t, w, "task_9w4hzd", "art_a1a1a1")
	if err == nil || !strings.Contains(err.Error(), "finish or undo revision 2 first") {
		t.Fatalf("err = %v", err)
	}
	if w.Read("task/task_9w4hzd.md") != before {
		t.Error("the task changed")
	}
}

func TestHollowSaysWhatItDoesWithTheRevision(t *testing.T) {
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": hollowIssue,
		"task/task_9w4hzd.md":    readyTask,
		"plan/plan_k2x8wd.md":    hollowPlan,
	})
	sync(t, w)
	p, err := tryHollow(t, w, "task_9w4hzd", "art_a1a1a1")
	if err != nil {
		t.Fatal(err)
	}
	var all string
	for _, a := range p.Actions {
		all += a.What + "\n"
	}
	if !strings.Contains(all, "open revision 2 (non-breaking) for the hollowed content") || strings.Contains(all, "make the edit now") {
		t.Errorf("actions:\n%s", all)
	}
}

func TestCheckHollow(t *testing.T) {
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": hollowIssue,
		"task/task_9w4hzd.md":    readyTask,
		"plan/plan_k2x8wd.md":    hollowPlan,
	})
	sync(t, w)
	res := checked(t, w)
	for _, c := range []struct{ id, want string }{
		{"plan_k2x8wd", "is of type plan, which can't be tracked in an issue"},
		{"art_a1a1a1", "is of type artifact, which can't be tracked in an issue"},
	} {
		if err := CheckHollow(res.Graph.Node(c.id), res.Broken(), today); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", c.id, err, c.want)
		}
	}
	if err := CheckHollow(res.Graph.Node("task_9w4hzd"), res.Broken(), today); err != nil {
		t.Errorf("ready task: %v", err)
	}
	w.Edit("task/task_9w4hzd.md", "Say which file", "Name the file")
	res = checked(t, w)
	if err := CheckHollow(res.Graph.Node("task_9w4hzd"), res.Broken(), today); err == nil || !strings.Contains(err.Error(), "has errors") {
		t.Errorf("edited under a pin: %v", err)
	}
}

func TestHollowNeedsAnArtifact(t *testing.T) {
	w := testws.New(t, map[string]string{"task/task_9w4hzd.md": readyTask, "plan/plan_k2x8wd.md": hollowPlan})
	if _, err := tryHollow(t, w, "task_9w4hzd", "plan_k2x8wd"); err == nil || !strings.Contains(err.Error(), "isn't an issue") {
		t.Errorf("err = %v", err)
	}
}
