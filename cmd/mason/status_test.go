package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/page"
)

// These tests prove the status command is wired: what it prints, its exit
// code, and what it leaves on disk. The rules are tested in pinning and check.

func statusTask(id, status string, lines ...string) string {
	return rec(id, "Task "+id, append([]string{"status: " + status, "progress: todo"}, lines...)...)
}

func iniRec(id, slug string) string {
	return rec(id, "Initiative "+slug, "slug: "+slug, "status: active", "purpose: Find things.")
}

func TestStatusRegeneratesThePages(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/ini_a1a1a1.md": iniRec("ini_a1a1a1", "one"),
		"task/task_a1a1a1.md":      statusTask("task_a1a1a1", "proposed", "part_of: ini_a1a1a1"),
	})
	mustMason(t, "sync")
	pagePath := filepath.Join(w.Root, filepath.FromSlash(page.Path("one")))
	before, _ := os.ReadFile(pagePath)
	mustMason(t, "status", "accepted", "task_a1a1a1")
	after, err := os.ReadFile(pagePath)
	if err != nil || bytes.Equal(before, after) || !strings.Contains(string(after), "accepted") {
		t.Errorf("the page did not change (err %v):\n%s", err, after)
	}
}
