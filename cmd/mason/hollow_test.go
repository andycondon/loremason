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

func TestHollowRefusalsChangeNothing(t *testing.T) {
	unready := strings.Replace(readyTaskFile(""), "Say which file could not be read.", "", 1)
	for name, tc := range map[string]struct {
		task string
		args []string
		code int
		want string
	}{
		"no intent":        {unready, []string{"task_9w4hzd", "--tracked-in", "art_a1a1a1"}, 1, "write Intent first"},
		"no artifact":      {readyTaskFile(""), []string{"task_9w4hzd"}, 2, "hollow needs --tracked-in"},
		"unknown artifact": {readyTaskFile(""), []string{"task_9w4hzd", "--tracked-in", "art_nope00"}, 2, "--tracked-in"},
		"not an issue":     {readyTaskFile(""), []string{"task_9w4hzd", "--tracked-in", "task_9w4hzd"}, 1, "isn't an issue"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkspace(t, map[string]string{"artifact/art_a1a1a1.md": issueArtifact, "task/task_9w4hzd.md": tc.task})
			code, out, errOut := mason(append([]string{"hollow"}, tc.args...)...)
			if code != tc.code || out != "" || !strings.Contains(errOut, tc.want) {
				t.Errorf("exit %d, stdout %q, stderr %q; want %q", code, out, errOut, tc.want)
			}
			if w.Read("task/task_9w4hzd.md") != tc.task {
				t.Error("the task changed")
			}
		})
	}
}

func TestHollowRefusesAPendingBreakingRevision(t *testing.T) {
	plan := "---\nid: plan_k2x8wd\ntitle: A plan\nstatus: accepted\nderived_from: task_9w4hzd\ncreated: 2026-11-22\n---\n\nDo it.\n"
	w := newWorkspace(t, map[string]string{"artifact/art_a1a1a1.md": issueArtifact, "task/task_9w4hzd.md": readyTaskFile(""), "plan/plan_k2x8wd.md": plan})
	mustMason(t, "sync")
	mustMason(t, "revise", "task_9w4hzd", "--breaking")
	before := w.Read("task/task_9w4hzd.md")
	code, out, errOut := mason("hollow", "task_9w4hzd", "--tracked-in", "art_a1a1a1")
	if code != 1 || out != "" || !strings.Contains(errOut, "finish or undo revision 2 first") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if w.Read("task/task_9w4hzd.md") != before {
		t.Error("the task changed")
	}
}

func TestHollowOfAPinnedTaskSaysItOpenedARevision(t *testing.T) {
	plan := "---\nid: plan_k2x8wd\ntitle: A plan\nstatus: accepted\nderived_from: task_9w4hzd\ncreated: 2026-11-22\n---\n\nDo it.\n"
	newWorkspace(t, map[string]string{"artifact/art_a1a1a1.md": issueArtifact, "task/task_9w4hzd.md": readyTaskFile(""), "plan/plan_k2x8wd.md": plan})
	mustMason(t, "sync")
	code, out, errOut := mason("hollow", "task_9w4hzd", "--tracked-in", "art_a1a1a1")
	if code != 0 || !strings.Contains(out, "open revision 2 (non-breaking) for the hollowed content") || strings.Contains(out, "make the edit now") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestHollowLeavesTheWorkspaceClean(t *testing.T) {
	plan := "---\nid: plan_k2x8wd\ntitle: A plan\nstatus: accepted\nderived_from: task_9w4hzd\ncreated: 2026-11-22\n---\n\nDo it.\n"
	task := strings.Replace(readyTaskFile(""), "progress: todo\n", "progress: todo\npart_of: "+ini+"\n", 1)
	newWorkspace(t, map[string]string{
		"initiative/" + ini + ".md": rec(ini, "Search", "slug: search", "status: active", "purpose: Find things."),
		"artifact/art_a1a1a1.md":    issueArtifact,
		"task/task_9w4hzd.md":       task,
		"plan/plan_k2x8wd.md":       plan,
	})
	mustMason(t, "sync")
	if code, out, errOut := mason("hollow", "task_9w4hzd", "--tracked-in", "art_a1a1a1"); code != 0 {
		t.Fatalf("hollow: exit %d, %s%s", code, out, errOut)
	}
	for _, c := range []string{"stale", "validate"} {
		if code, out, errOut := mason(c); code != 0 || strings.Contains(out+errOut, "stale") && c == "validate" {
			t.Errorf("%s: exit %d, %s%s", c, code, out, errOut)
		}
	}
	if code, out, _ := mason("sync", "--dry-run"); code != 0 || out != "nothing to sync\n" {
		t.Errorf("sync --dry-run: exit %d, %s", code, out)
	}
}

// A broken record that has nothing to do with the task doesn't fail hollow.
func TestHollowSucceedsWithAnUnrelatedBrokenRecord(t *testing.T) {
	broken := strings.Replace(readyTaskFile(""), "task_9w4hzd", "task_5m2qxe", -1)
	broken = strings.Replace(broken, "status: accepted", "status: acepted", 1)
	newWorkspace(t, map[string]string{
		"artifact/art_a1a1a1.md": issueArtifact,
		"task/task_9w4hzd.md":    readyTaskFile(""),
		"task/task_5m2qxe.md":    broken,
	})
	t.Setenv("LOREMASON_ISSUES_FETCH", "off")
	if code, out, errOut := mason("hollow", "task_9w4hzd", "--tracked-in", "art_a1a1a1"); code != 0 {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestHollowReportsAConflict(t *testing.T) {
	files := conflictingAcks()
	files["task/task_9w4hzd.md"] = readyTaskFile("")
	newWorkspace(t, files)
	t.Setenv("LOREMASON_ISSUES_FETCH", "off")
	code, out, _ := mason("hollow", "task_9w4hzd", "--tracked-in", "art_a1a1a1")
	if code != 1 || !strings.Contains(out, conflictLine) {
		t.Errorf("exit %d\n%s", code, out)
	}
}
