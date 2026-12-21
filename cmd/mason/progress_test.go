package main

import (
	"strings"
	"testing"
)

// This test proves the progress command is wired: what it prints, its exit
// code, and what it leaves on disk. The rules are tested in pinning.

func TestProgressSetsTasksAndExitsOneWhenARecordIsNotChanged(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/ini_a1a1a1.md": iniRec("ini_a1a1a1", "one"),
		"task/task_a1a1a1.md":      statusTask("task_a1a1a1", "accepted", "part_of: ini_a1a1a1"),
		"task/task_b2b2b2.md":      statusTask("task_b2b2b2", "accepted", "part_of: ini_a1a1a1"),
	})
	mustMason(t, "sync")

	out := mustMason(t, "progress", "in_progress", "task_a1a1a1")
	if want := "task_a1a1a1: todo -> in_progress\n"; !strings.Contains(out, want) {
		t.Errorf("want %q in:\n%s", want, out)
	}
	if got := w.Read("task/task_a1a1a1.md"); !strings.Contains(got, "\nprogress: in_progress\n") {
		t.Errorf("progress not written:\n%s", got)
	}

	code, out, _ := mason("progress", "done", "task_a1a1a1", "task_b2b2b2", "ini_a1a1a1")
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	for _, want := range []string{"task_a1a1a1: in_progress -> done\n", "task_b2b2b2: todo -> done\n", "ini_a1a1a1: not changed:"} {
		if !strings.Contains(out, want) {
			t.Errorf("want %q in:\n%s", want, out)
		}
	}
}
