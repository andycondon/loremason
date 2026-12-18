package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/page"
)

// These tests prove the status command is wired: what it prints, its exit
// code, and what it leaves on disk. The rules are tested in pinning and check.

func statusTask(id, status string, lines ...string) string {
	return rec(id, "Task "+id, append([]string{"status: " + status, "progress: todo"}, lines...)...)
}

func statusDecision(id, status string, lines ...string) string {
	return rec(id, "Decision "+id, append([]string{"status: " + status}, lines...)...)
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

func TestStatusSaysWhenARecordChangesWhileSyncRuns(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/ini_a1a1a1.md": iniRec("ini_a1a1a1", "one"),
		"decision/dec_a1a1a1.md":   statusDecision("dec_a1a1a1", "proposed", "part_of: ini_a1a1a1"),
	})
	hooked := false
	syncBetween := func() {
		if !hooked {
			hooked = true
			w.Write("decision/dec_a1a1a1.md", w.Read("decision/dec_a1a1a1.md")+"\nEdited while sync ran.\n")
		}
	}
	app := &cli.App{Name: "mason", Commands: []*cli.Command{newStatusCmd(nil, syncBetween)}}
	var out, errb bytes.Buffer
	code := app.Run([]string{"status", "accepted", "dec_a1a1a1"}, &out, &errb)
	if !hooked {
		t.Fatal("sync didn't reach its commit")
	}
	if code != 1 || !strings.Contains(out.String(), "dec_a1a1a1: proposed -> accepted\n") ||
		!strings.Contains(out.String(), "sync didn't finish (records changed while it ran), so the pages are stale until mason sync runs\n") ||
		!strings.Contains(out.String(), "graph/decision/dec_a1a1a1.md: changed while sync ran\n") ||
		strings.Contains(out.String(), "nothing written") {
		t.Errorf("exit %d, stderr %q\n%s", code, errb.String(), out.String())
	}
}

func TestStatusWritesNothingWhenARecordChangesWhileItRuns(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/ini_a1a1a1.md": iniRec("ini_a1a1a1", "one"),
		"task/task_a1a1a1.md":      statusTask("task_a1a1a1", "proposed", "part_of: ini_a1a1a1"),
	})
	edited := w.Read("task/task_a1a1a1.md") + "\nEdited while status ran.\n"
	app := &cli.App{Name: "mason", Commands: []*cli.Command{newStatusCmd(func() { w.Write("task/task_a1a1a1.md", edited) }, nil)}}
	var out, errb bytes.Buffer
	code := app.Run([]string{"status", "accepted", "task_a1a1a1"}, &out, &errb)
	if code != 1 || !strings.Contains(out.String(), "task_a1a1a1: not changed: changed while the command ran") {
		t.Errorf("exit %d, stderr %q\n%s", code, errb.String(), out.String())
	}
	if got := w.Read("task/task_a1a1a1.md"); got != edited {
		t.Errorf("the record was written over:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(w.Root, filepath.FromSlash(page.Path("one")))); !os.IsNotExist(err) {
		t.Errorf("a page was written: %v", err)
	}
}
