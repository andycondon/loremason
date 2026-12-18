package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/page"
	"github.com/andycondon/loremason/internal/testws"
)

func TestSync(t *testing.T) {
	newWorkspace(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief, "task/task_9w4hzd.md": testws.Task})
	code, out, errOut := mason("sync")
	if code != 0 || errOut != "" || !strings.Contains(out, "graph/task/task_9w4hzd.md: pin `relies_on[0]` to bel_7k3m9q@r1\n") {
		t.Errorf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	if code, out, _ := mason("sync"); code != 0 || out != "nothing to sync\n" {
		t.Errorf("second sync: exit %d\n%s", code, out)
	}
}

func TestSyncDryRun(t *testing.T) {
	w := newWorkspace(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief, "task/task_9w4hzd.md": testws.Task})
	code, out, _ := mason("sync", "--dry-run")
	if code != 0 || !strings.Contains(out, "graph/task/task_9w4hzd.md: would pin `relies_on[0]` to bel_7k3m9q@r1\n") {
		t.Errorf("exit %d\n%s", code, out)
	}
	if w.Read("task/task_9w4hzd.md") != testws.Task {
		t.Error("a dry run changed a file")
	}
}

// A sync that moves a record out of its type's former folder writes the pages
// from where it is now.
func TestSyncReloadsAfterMove(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/ini_a1b2c3.md": "---\nid: ini_a1b2c3\ntitle: Gadgets\nslug: gadgets\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
		"design-doc/dd_c5r1tw.md":  "---\nid: dd_c5r1tw\ntitle: Reading files safely\nstatus: accepted\npart_of: [ini_a1b2c3]\ncreated: 2026-11-22\n---\n\nThe design.\n",
	})
	if code, out, _ := mason("sync", "--dry-run"); code != 0 || !strings.Contains(out, "graph/design-doc/dd_c5r1tw.md: would move to graph/tech-spec/dd_c5r1tw.md\n") {
		t.Fatalf("dry run: exit %d\n%s", code, out)
	}
	code, out, errOut := mason("sync")
	if code != 0 || !strings.Contains(out, "graph/design-doc/dd_c5r1tw.md: move to graph/tech-spec/dd_c5r1tw.md\n") {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	pg := w.Read("../" + page.Path("gadgets"))
	if !strings.Contains(pg, "## Tech specs") || !strings.Contains(pg, "graph/tech-spec/dd_c5r1tw.md") || strings.Contains(pg, "design-doc") {
		t.Errorf("the page doesn't follow the move:\n%s", pg)
	}
	if code, out, _ := mason("sync"); code != 0 || out != "nothing to sync\n" {
		t.Errorf("second sync: exit %d\n%s", code, out)
	}
}

// A reload that fails after the move returns its error rather than closing
// an index that was never opened.
func TestSyncReturnsTheReloadErrorAfterAMove(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/ini_a1b2c3.md": "---\nid: ini_a1b2c3\ntitle: Gadgets\nslug: gadgets\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
		"design-doc/dd_c5r1tw.md":  "---\nid: dd_c5r1tw\ntitle: Reading files safely\nstatus: accepted\npart_of: [ini_a1b2c3]\ncreated: 2026-11-22\n---\n\nThe design.\n",
		"question/q_k3m9qx.md":     "---\nid: q_k3m9qx\ntitle: Which way?\nstatus: open\npart_of: [ini_a1b2c3]\ncreated: 2026-11-22\n---\n\nBody.\n",
	})
	unreadable := w.Path("question")
	t.Cleanup(func() { os.Chmod(unreadable, 0o755) })
	app := &cli.App{Name: "mason", Commands: []*cli.Command{newSyncCmd(func() { os.Chmod(unreadable, 0) })}}
	var out, errb bytes.Buffer
	if code := app.Run([]string{"sync"}, &out, &errb); code == 0 || !strings.Contains(errb.String(), "question") {
		t.Errorf("exit %d, stderr %q, stdout:\n%s", code, errb.String(), out.String())
	}
	if got := w.Read("tech-spec/dd_c5r1tw.md"); !strings.Contains(got, "The design.") {
		t.Errorf("the record didn't move:\n%s", got)
	}
}

func TestRevise(t *testing.T) {
	newWorkspace(t, map[string]string{
		"tech-spec/ts_c5r1tw.md": "---\nid: ts_c5r1tw\ntitle: Reading files safely\nstatus: accepted\ncreated: 2026-11-22\n---\n\nThe design.\n",
		"task/task_9w4hzd.md":    "---\nid: task_9w4hzd\ntitle: Do it\nstatus: accepted\nderived_from: ts_c5r1tw\ncreated: 2026-11-22\n---\n" + taskSections,
	})
	mason("sync")
	// A tech spec's old text is left to git, and the workspace isn't in
	// git: the plan's warning goes to stderr.
	code, out, errOut := mason("revise", "ts_c5r1tw", "--non-breaking")
	if code != 0 || !strings.HasPrefix(out, "graph/tech-spec/ts_c5r1tw.md: ") || !strings.HasPrefix(errOut, "mason: warning: graph/tech-spec/ts_c5r1tw.md: no commit holds") {
		t.Errorf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
}

// ActionsOnly prints the actions and nothing else, and a skipped file is a
// result, not an error.
func TestSyncWorkspaceActionsOnly(t *testing.T) {
	newWorkspace(t, map[string]string{
		"belief/bel_7k3m9q.md": testws.Belief,
		"task/task_9w4hzd.md":  testws.Task,
		"task/task_5m2qxe.md":  strings.Replace(strings.Replace(testws.Task, "task_9w4hzd", "task_5m2qxe", 1), "status: accepted", "status: acepted", 1),
	})
	var out, errb bytes.Buffer
	env := &cli.Env{Stdout: &out, Stderr: &errb}
	w, err := open(env)
	if err != nil {
		t.Fatal(err)
	}
	res, err := syncWorkspace(env, w, syncOpts{ActionsOnly: true})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !res.Skipped || res.Nothing {
		t.Errorf("result %+v, want Skipped", res)
	}
	if !strings.Contains(out.String(), "graph/task/task_9w4hzd.md: ") {
		t.Errorf("the pin action wasn't printed:\n%s", out.String())
	}
	if strings.Contains(out.String(), "skipped") || errb.Len() != 0 {
		t.Errorf("stdout:\n%s\nstderr: %q", out.String(), errb.String())
	}
}
