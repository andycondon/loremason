package main

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/observe/observetest"
	"github.com/andycondon/loremason/internal/testws"
)

// changedIssue is issueWorkspace with two plans derived from the promoted
// task, in the session's initiative.
func changedIssue(t *testing.T) (*testws.Workspace, *observetest.Fake) {
	t.Helper()
	f := observetest.New()
	f.Set(issueURL, "Issue title", "one\n", "open")
	ack := f.Set(issueURL, "Issue title", "one\n", "open")
	f.Set(issueURL, "Issue title", "two\n", "open")
	files := promotedFiles(t)
	files["artifact/art_a1a1a1.md"] = rec("art_a1a1a1", "Issue one", "kind: issue", "url: "+issueURL, "acked_fp: \""+ack.String()+"\"")
	files["plan/plan_p1p1p1.md"] = rec("plan_p1p1p1", "Plan one", "status: accepted", "part_of: "+ini, "derived_from: [task_p1p1p1]")
	files["plan/plan_p2p2p2.md"] = rec("plan_p2p2p2", "Plan two", "status: accepted", "part_of: "+ini, "derived_from: [task_p1p1p1]")
	w := newWorkspace(t, files)
	useProvider(t, f)
	t.Setenv("LOREMASON_SESSION", "sess-1")
	mustMason(t, "session", "search")
	mustMason(t, "sync")
	return w, f
}

func TestRehashOfAnIssueFlagsThePlanNotTheTasksOwnLink(t *testing.T) {
	w, _ := changedIssue(t)
	if out := mustMason(t, "stale"); out != "" {
		t.Fatalf("stale before the rehash:\n%s", out)
	}
	mustMason(t, "rehash", "art_a1a1a1", "-m", "the issue changed")
	want := observetest.FP("Issue title", "two\n").String()
	if got := w.Read("artifact/art_a1a1a1.md"); !strings.Contains(got, `acked_fp: "`+want+`"`) {
		t.Errorf("artifact:\n%s", got)
	}
	if got := w.Read("task/task_p1p1p1.md"); strings.Contains(got, "issue_fp") || strings.Contains(got, "acked_fp") {
		t.Errorf("the task records an acknowledgement:\n%s", got)
	}
	stale := mustMason(t, "stale")
	if !strings.Contains(stale, "plan_p1p1p1") || !strings.Contains(stale, "task_p1p1p1") {
		t.Errorf("stale lacks the plan's link:\n%s", stale)
	}
	for _, line := range strings.Split(stale, "\n") {
		if strings.Contains(line, "art_a1a1a1") && !strings.Contains(line, "acknowledged") {
			t.Errorf("stale lists the task's own link: %q", line)
		}
		if strings.Contains(line, "ev_") {
			t.Errorf("stale lists the evidence: %q", line)
		}
	}
}

func TestEachDependentClearsWithItsOwnRecheck(t *testing.T) {
	t.Run("a promoted task's issue", func(t *testing.T) {
		w, _ := changedIssue(t)
		mustMason(t, "rehash", "art_a1a1a1", "-m", "the issue changed")
		mustMason(t, "sync")
		before := w.Read("artifact/art_a1a1a1.md")
		mustMason(t, "recheck", "plan_p1p1p1", "task_p1p1p1", "-m", "still holds")
		stale := mustMason(t, "stale")
		if strings.Contains(stale, "plan_p1p1p1") || !strings.Contains(stale, "plan_p2p2p2") {
			t.Errorf("stale:\n%s", stale)
		}
		if got := w.Read("artifact/art_a1a1a1.md"); got != before {
			t.Errorf("the artifact changed:\n%s", got)
		}
		if code, out, _ := mason("rehash", "art_a1a1a1"); code != 0 || !strings.Contains(out, "already matches") {
			t.Errorf("rehash asks for a second acknowledgement: exit %d, %q", code, out)
		}
	})
}
