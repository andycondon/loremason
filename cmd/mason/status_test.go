package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// These tests prove the status command is wired: what it prints, its exit
// code, and what it leaves on disk. The rules are tested in pinning and check.

func statusTask(id, status string, lines ...string) string {
	return rec(id, "Task "+id, append([]string{"status: " + status, "progress: todo"}, lines...)...)
}

func iniRec(id, slug string) string {
	return rec(id, "Initiative "+slug, "slug: "+slug, "status: active", "purpose: Find things.")
}

func TestStatusWritesNoPage(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/ini_a1a1a1.md": iniRec("ini_a1a1a1", "one"),
		"task/task_a1a1a1.md":      statusTask("task_a1a1a1", "proposed", "part_of: ini_a1a1a1"),
		"plan/plan_a1a1a1.md":      rec("plan_a1a1a1", "Plan", "status: proposed", "part_of: ini_a1a1a1", "derived_from: [task_a1a1a1]"),
	})
	t.Setenv("LOREMASON_ACTOR", "act_z9z9z9")
	mustMason(t, "sync")
	mustMason(t, "pages")
	w.Edit("initiative/ini_a1a1a1.md", "Find things.", "Find things fast.")
	before := initiativesOnDisk(t, w)
	out := mustMason(t, "status", "accepted", "--by", "run:r1", "task_a1a1a1", "plan_a1a1a1")
	assert.NotContains(t, out, "initiatives/")
	assert.Equal(t, before, initiativesOnDisk(t, w))
	assert.Contains(t, mustMason(t, "pages", "--dry-run"), "initiatives/one/README.md: would rewrite the page")
	for _, f := range []string{"task/task_a1a1a1.md", "plan/plan_a1a1a1.md"} {
		got, err := os.ReadFile(filepath.Join(w.Root, "graph", filepath.FromSlash(f)))
		if err != nil || !strings.Contains(string(got), "status: accepted") || !strings.Contains(string(got), "actor: 'run:r1'") || strings.Contains(string(got), "act_z9z9z9") {
			t.Errorf("%s: trail should name actor run:r1 (err %v):\n%s", f, err, got)
		}
	}
	taskPath := filepath.Join(w.Root, "graph", "task", "task_a1a1a1.md")
	kept, _ := os.ReadFile(taskPath)
	code, _, stderr := mason("status", "proposed", "--by", "a b", "task_a1a1a1")
	if code != 2 || !strings.Contains(stderr, "--by: a reference can't be empty or contain spaces") {
		t.Errorf("bad --by: code %d, stderr %q", code, stderr)
	}
	if now, _ := os.ReadFile(taskPath); !bytes.Equal(kept, now) {
		t.Errorf("a refused --by changed the task:\n%s", now)
	}
}
