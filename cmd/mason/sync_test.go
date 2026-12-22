package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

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

// A record sync moved out of its type's former folder is linked from where it is
// now by the pages written afterwards.
func TestPagesFollowARecordSyncMoved(t *testing.T) {
	useFormerFinding(t)
	w := newWorkspace(t, map[string]string{
		"initiative/ini_a1b2c3.md": "---\nid: ini_a1b2c3\ntitle: Gadgets\nslug: gadgets\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
		"activity/actv_a1b2c3.md":  rec("actv_a1b2c3", "A session", "started_at: 2026-11-22", "part_of: ini_a1b2c3"),
		"digest/dg_c5r1tw.md":      "---\nid: dg_c5r1tw\ntitle: Reading files safely\ngenerated_by: actv_a1b2c3\ncreated: 2026-11-22\n---\n\nThe notes.\n",
	})
	if code, out, _ := mason("sync", "--dry-run"); code != 0 || !strings.Contains(out, "graph/digest/dg_c5r1tw.md: would move to graph/finding/dg_c5r1tw.md\n") {
		t.Fatalf("dry run: exit %d\n%s", code, out)
	}
	code, out, errOut := mason("sync")
	if code != 0 || !strings.Contains(out, "graph/digest/dg_c5r1tw.md: move to graph/finding/dg_c5r1tw.md\n") {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	mustMason(t, "pages")
	pg := w.Read("../" + page.Path("gadgets"))
	if !strings.Contains(pg, "## Findings") || !strings.Contains(pg, "graph/finding/dg_c5r1tw.md") || strings.Contains(pg, "digest/") {
		t.Errorf("the page doesn't follow the move:\n%s", pg)
	}
	if code, out, _ := mason("sync"); code != 0 || out != "nothing to sync\n" {
		t.Errorf("second sync: exit %d\n%s", code, out)
	}
}

// A file that changes under sync stops it with nothing written.
func TestSyncWritesNothingWhenAFileChangesMeanwhile(t *testing.T) {
	w := newWorkspace(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief, "task/task_9w4hzd.md": testws.Task})
	app := &cli.App{Name: "mason", Commands: []*cli.Command{newSyncCmd(func() {
		w.Write("task/task_9w4hzd.md", testws.Task+"\nMore.\n")
	})}}
	var out, errb bytes.Buffer
	code := app.Run([]string{"sync"}, &out, &errb)
	assert.Equal(t, 1, code, errb.String())
	assert.Contains(t, out.String(), "graph/task/task_9w4hzd.md: changed while the command ran; nothing written")
	assert.Equal(t, testws.Belief, w.Read("belief/bel_7k3m9q.md"))
}

// Sync pins and fingerprints, and leaves every page as it was: missing, out of
// date or left over.
func TestSyncWritesNoPage(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"belief/bel_7k3m9q.md":     testws.Belief,
		"task/task_9w4hzd.md":      testws.Task,
		"initiative/ini_a1a1a1.md": iniRec("ini_a1a1a1", "one"),
	})
	mustMason(t, "pages")
	w.Edit("initiative/ini_a1a1a1.md", "Find things.", "Find things fast.")
	w.Write("initiative/ini_b2b2b2.md", iniRec("ini_b2b2b2", "two"))
	w.Write("../"+page.Path("gone"), "# Gone\n\n"+page.Marker+"\n")
	before := initiativesOnDisk(t, w)

	out := mustMason(t, "sync")
	assert.Contains(t, out, "pin `relies_on[0]` to bel_7k3m9q@r1")
	assert.NotContains(t, out, "initiatives/")
	assert.Contains(t, w.Read("task/task_9w4hzd.md"), "fp1:")
	assert.Equal(t, before, initiativesOnDisk(t, w))
	assert.Contains(t, mustMason(t, "pages", "--dry-run"), "initiatives/one/README.md: would rewrite the page")
}

func TestRevise(t *testing.T) {
	newWorkspace(t, map[string]string{
		"finding/fnd_c5r1tw.md": "---\nid: fnd_c5r1tw\ntitle: Reading files safely\ncreated: 2026-11-22\n---\n\nThe notes.\n",
		"task/task_9w4hzd.md":   "---\nid: task_9w4hzd\ntitle: Do it\nstatus: accepted\ncovers: fnd_c5r1tw\ncreated: 2026-11-22\n---\n" + taskSections,
	})
	mason("sync")
	// A finding's old text is left to git, and the workspace isn't in
	// git: the plan's warning goes to stderr.
	code, out, errOut := mason("revise", "fnd_c5r1tw", "--non-breaking")
	if code != 0 || !strings.HasPrefix(out, "graph/finding/fnd_c5r1tw.md: ") || !strings.HasPrefix(errOut, "mason: warning: graph/finding/fnd_c5r1tw.md: no commit holds") {
		t.Errorf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
}

// An accepted PRD, and a requirement under it, are revised only with --reopen;
// the refusal writes nothing.
func TestReviseRefusesALockedRecordWithoutReopen(t *testing.T) {
	for _, id := range []string{"prd_a1a1a1", "req_a1a1a1"} {
		w := newWorkspace(t, map[string]string{
			"initiative/ini_a1a1a1.md":  iniRec("ini_a1a1a1", "search"),
			"prd/prd_a1a1a1.md":         rec("prd_a1a1a1", "Search", "status: accepted", "part_of: ini_a1a1a1"),
			"requirement/req_a1a1a1.md": rec("req_a1a1a1", "Results in a second", "statement: Results in a second", "part_of: [prd_a1a1a1]"),
		})
		mustMason(t, "sync")
		revs := len(nodeOnDisk(t, w.Root, id).Revisions)
		code, _, errOut := mason("revise", id, "--non-breaking")
		assert.Equal(t, 1, code)
		assert.Contains(t, errOut, "prd_a1a1a1 is accepted, so it is locked")
		assert.Equal(t, "accepted", nodeOnDisk(t, w.Root, "prd_a1a1a1").Status())
		assert.Len(t, nodeOnDisk(t, w.Root, id).Revisions, revs)
		mustMason(t, "revise", id, "--non-breaking", "--reopen")
		assert.Equal(t, "proposed", nodeOnDisk(t, w.Root, "prd_a1a1a1").Status())
		assert.Len(t, nodeOnDisk(t, w.Root, id).Revisions, revs+1)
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
