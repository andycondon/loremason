package main

import (
	"strings"
	"testing"
)

func TestHollowPromotesAReadyTask(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"artifact/art_a1a1a1.md": issueArtifact,
		"task/task_9w4hzd.md":    readyTaskFile(""),
	})
	t.Setenv("LOREMASON_ISSUES_FETCH", "off")
	code, out, errOut := mason("hollow", "task_9w4hzd", "--tracked-in", "art_a1a1a1")
	if code != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	got := w.Read("task/task_9w4hzd.md")
	for _, want := range []string{"tracked_in:\n  - art_a1a1a1\n", "\nPromoted to [o/r#1](https://github.com/o/r/issues/1).\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "progress") || strings.Contains(got, "## Intent") {
		t.Errorf("progress or content left:\n%s", got)
	}
	if code, out, errOut := mason("sync"); code != 0 || out != "nothing to sync\n" {
		t.Errorf("sync: exit %d, %s%s", code, out, errOut)
	}
	if code, out, errOut := mason("validate"); code != 0 {
		t.Errorf("validate: exit %d, %s%s", code, out, errOut)
	}
	if code, out, _ := mason("show", "task_9w4hzd"); code != 0 || !strings.Contains(out, "art_a1a1a1") {
		t.Errorf("show: exit %d\n%s", code, out)
	}
	// A second run is refused: the task is promoted.
	if code, _, errOut := mason("hollow", "task_9w4hzd", "--tracked-in", "art_a1a1a1"); code != 1 || !strings.Contains(errOut, "already promoted") {
		t.Errorf("again: exit %d, %s", code, errOut)
	}
}

// A stubbed commitOf reaches foreman's hollow command through its wiring.
func TestHollowRecordsTheCommitMainFinds(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"artifact/art_a1a1a1.md": issueArtifact,
		"task/task_9w4hzd.md":    readyTaskFile(""),
		// The plan derived from the task seals its current revision, so hollow
		// opens a new one and records where the old wording is kept.
		"plan/plan_k2x8wd.md": "---\nid: plan_k2x8wd\ntitle: A plan\nstatus: accepted\nderived_from: task_9w4hzd\ncreated: 2026-11-22\n---\n\nDo it.\n",
	})
	t.Setenv("LOREMASON_ISSUES_FETCH", "off")
	if code, out, errOut := mason("sync"); code != 0 {
		t.Fatalf("sync: exit %d, %s%s", code, out, errOut)
	}
	old := commitOf
	commitOf = func(root, rel string) string { return "abc123" }
	t.Cleanup(func() { commitOf = old })
	if code, out, errOut := mason("hollow", "task_9w4hzd", "--tracked-in", "art_a1a1a1"); code != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if got := w.Read("task/task_9w4hzd.md"); !strings.Contains(got, "abc123") {
		t.Errorf("revision doesn't record the stubbed commit:\n%s", got)
	}
}
