package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/page"
	"github.com/andycondon/loremason/internal/testws"
)

// fpLine is the revision's fingerprint line.
var fpLine = regexp.MustCompile(`fp1:.*`)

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

// A file that changes between sync's preparing its edits and committing them
// leaves every record and page untouched, says to run it again, and fails.
func TestSyncWritesNothingWhenAFileChangesWhileItRuns(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"belief/bel_7k3m9q.md":     testws.Belief,
		"task/task_9w4hzd.md":      testws.Task,
		"initiative/ini_a1b2c3.md": "---\nid: ini_a1b2c3\ntitle: Gadgets\nslug: gadgets\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
	})
	edited := testws.Task + "\nEdited while sync ran.\n"
	app := &cli.App{Name: "mason", Commands: []*cli.Command{newSyncCmd(func() { w.Write("task/task_9w4hzd.md", edited) })}}
	var out, errb bytes.Buffer
	code := app.Run([]string{"sync"}, &out, &errb)
	want := "graph/task/task_9w4hzd.md: changed while the command ran; nothing written, run it again\n"
	if code != 1 || !strings.HasSuffix(out.String(), want) {
		t.Errorf("exit %d, stderr %q, stdout:\n%s", code, errb.String(), out.String())
	}
	if got := w.Read("task/task_9w4hzd.md"); got != edited {
		t.Errorf("the task was written over:\n%s", got)
	}
	if got := w.Read("belief/bel_7k3m9q.md"); got != testws.Belief {
		t.Errorf("the belief was written:\n%s", got)
	}
	pagePath := filepath.Join(w.Root, filepath.FromSlash(page.Path("gadgets")))
	if _, err := os.Stat(pagePath); !os.IsNotExist(err) {
		t.Errorf("a page was written: %v", err)
	}
	// Control: without the interruption the same workspace gets its page.
	w.Write("task/task_9w4hzd.md", testws.Task)
	if code, _, errOut := mason("sync"); code != 0 {
		t.Fatalf("a plain sync: exit %d, %s", code, errOut)
	}
	if _, err := os.Stat(pagePath); err != nil {
		t.Errorf("a plain sync wrote no page, so the test proves nothing: %v", err)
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

func TestSyncSkipsFilesWithErrors(t *testing.T) {
	newWorkspace(t, map[string]string{"task/task_9w4hzd.md": strings.Replace(testws.Task, "status: accepted", "status: acepted", 1)})
	if code, out, _ := mason("sync"); code != 1 || !strings.Contains(out, "graph/task/task_9w4hzd.md: skipped, since it has errors; see `mason validate`\n") {
		t.Errorf("exit %d\n%s", code, out)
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

func TestReviseMistakes(t *testing.T) {
	newWorkspace(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	if code, _, errOut := mason("revise", "bel_7k3m9q"); code != 2 || !strings.Contains(errOut, "say whether the change is --breaking") {
		t.Errorf("no --breaking or --non-breaking: exit %d, %s", code, errOut)
	}
	if code, _, errOut := mason("revise", "bel_nope00", "--breaking"); code != 1 || errOut != "mason: no record is called `bel_nope00`\n" {
		t.Errorf("no such record: exit %d, %s", code, errOut)
	}
}

// A dry run says which single-link lists sync would rewrite or drop.
func TestSyncDryRunSaysItWouldUnlist(t *testing.T) {
	one := "---\nid: ev_p4n2xa\ntitle: Seen\nobserved_at: 2026-11-22T10:00:00Z\nfrom: []\ngenerated_by: [actv_3h7npc]\ncreated: 2026-11-22\n---\n\nThe words.\n"
	none := strings.Replace(strings.Replace(one, "ev_p4n2xa", "ev_w2q9kd", 1), "[actv_3h7npc]", "[]", 1)
	w := newWorkspace(t, map[string]string{
		"activity/actv_3h7npc.md": "---\nid: actv_3h7npc\ntitle: Session\nsession: a\nstarted_at: 2026-11-22\ncreated: 2026-11-22\n---\n",
		"evidence/ev_p4n2xa.md":   one,
		"evidence/ev_w2q9kd.md":   none,
	})
	code, out, _ := mason("sync", "--dry-run")
	for _, want := range []string{
		"ev_p4n2xa.md: would rewrite `generated_by` from a one-item list to a single value\n",
		"ev_w2q9kd.md: would drop the empty `generated_by` list\n",
	} {
		if code != 0 || !strings.Contains(out, want) {
			t.Errorf("exit %d, missing %q in:\n%s", code, want, out)
		}
	}
	if w.Read("evidence/ev_p4n2xa.md") != one || w.Read("evidence/ev_w2q9kd.md") != none {
		t.Error("a dry run changed a file")
	}
}

func TestPartIsEditedInPlaceUntilPinned(t *testing.T) {
	w := newWorkspace(t, nil)
	code, out, errOut := mason("new", "part", "--title", "AC100 buck regulator")
	if code != 0 || errOut != "" {
		t.Fatalf("new: exit %d, stderr %q", code, errOut)
	}
	rel := strings.TrimPrefix(strings.TrimSuffix(out, "\n"), w.Path("")+"/")
	// Sync leaves a part whose body is still the template alone, so the
	// first row is written before the first sync.
	w.Edit(rel, "| Item | Value | Condition | Page | Read from |\n| --- | --- | --- | --- | --- |\n", "| Item | Value | Condition | Page | Read from |\n| --- | --- | --- | --- | --- |\n| Vin min | 4 V | | 3 | text |\n")
	if code, out, errOut := mason("sync"); code != 0 {
		t.Fatalf("sync: exit %d\n%s%s", code, out, errOut)
	}
	text := w.Read(rel)
	if !strings.Contains(text, "rev: 1") || !strings.Contains(text, "fp1:") {
		t.Fatalf("no revision or fingerprint:\n%s", text)
	}
	fp1 := fpLine.FindString(text)
	w.Edit(rel, "| Item | Value | Condition | Page | Read from |\n| --- | --- | --- | --- | --- |\n", "| Item | Value | Condition | Page | Read from |\n| --- | --- | --- | --- | --- |\n| Vin max | 40 V | | 3 | text |\n")
	if code, out, errOut := mason("sync"); code != 0 {
		t.Fatalf("second sync: exit %d\n%s%s", code, out, errOut)
	}
	after := w.Read(rel)
	if strings.Contains(after, "rev: 2") {
		t.Errorf("editing a part in place made a revision:\n%s", after)
	}
	if fp2 := fpLine.FindString(after); fp1 == "" || fp2 == "" || fp1 == fp2 {
		t.Errorf("the fingerprint didn't change: %q then %q", fp1, fp2)
	}
	if code, out, errOut := mason("validate"); code != 0 || errOut != "" || !strings.Contains(out, "0 errors, 0 warnings") {
		t.Errorf("validate: exit %d, stderr %q\n%s", code, errOut, out)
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

// conflictingAcks is a workspace whose two promoted tasks hold different old
// acknowledgements of one issue.
func conflictingAcks() map[string]string {
	task := func(id, fp string) string {
		return "---\nid: " + id + "\ntitle: Promoted " + id + "\nstatus: accepted\ntracked_in: [art_a1a1a1]\nissue_fp: \"" + fp + "\"\ncreated: 2026-11-22\n---\n\nSee the issue.\n"
	}
	return map[string]string{
		"artifact/art_a1a1a1.md": issueArtifact,
		"task/task_p1p1p1.md":    task("task_p1p1p1", "fp1:aaaaaaaaaaaa"),
		"task/task_p2p2p2.md":    task("task_p2p2p2", "fp1:bbbbbbbbbbbb"),
	}
}

const conflictLine = "task_p1p1p1 (fp1:aaaaaaaaaaaa) and task_p2p2p2 (fp1:bbbbbbbbbbbb) hold different acknowledgements of art_a1a1a1; remove the wrong issue_fp, then run mason sync\n"

func TestSyncReportsAConflictAndExitsOne(t *testing.T) {
	newWorkspace(t, conflictingAcks())
	t.Setenv("LOREMASON_ISSUES_FETCH", "off")
	code, out, _ := mason("sync")
	if code != 1 || !strings.Contains(out, conflictLine) || strings.Contains(out, "nothing to sync") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestStatusReportsAConflict(t *testing.T) {
	files := conflictingAcks()
	files["initiative/ini_a1a1a1.md"] = iniRec("ini_a1a1a1", "one")
	files["decision/dec_a1a1a1.md"] = statusDecision("dec_a1a1a1", "proposed", "part_of: ini_a1a1a1")
	w := newWorkspace(t, files)
	t.Setenv("LOREMASON_ISSUES_FETCH", "off")
	code, out, _ := mason("status", "accepted", "dec_a1a1a1")
	if code != 1 || !strings.Contains(out, conflictLine) {
		t.Errorf("exit %d\n%s", code, out)
	}
	if got := w.Read("decision/dec_a1a1a1.md"); !strings.Contains(got, "status: accepted") {
		t.Errorf("the decision wasn't written:\n%s", got)
	}
}
