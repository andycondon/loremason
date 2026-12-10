package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/observe/observetest"
	"github.com/andycondon/loremason/internal/testws"
)

// heldSheet is a workspace with the held datasheet art_d1d1d1 (recorded as
// "sheet v1", on disk as "sheet v2"), two parts that cite it and a finding
// that mentions it.
func heldSheet(t *testing.T) *testws.Workspace {
	t.Helper()
	files := map[string]string{
		"artifact/art_d1d1d1.md": fileArtifact("art_d1d1d1", "datasheets/a.pdf", testws.SumHex([]byte("sheet v1"))),
		"finding/fnd_a1a1a1.md":  "---\nid: fnd_a1a1a1\ntitle: Sheet notes\nmentions: [art_d1d1d1]\ncreated: 2026-11-22\n---\n\nNotes on the sheet.\n",
	}
	for _, id := range []string{"part_a1a1a1", "part_b1b1b1"} {
		p := strings.Replace(heldPart, "%s", "art_d1d1d1", 1)
		p = strings.Replace(p, "id: part_a1b2c3", "id: "+id, 1)
		files["part/"+id+".md"] = strings.Replace(p, "title: AC100", "title: AC100 "+id, 1)
	}
	w := sessionWorkspaceWith(t, files)
	if err := os.MkdirAll(filepath.Join(w.Root, "datasheets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.Root, "datasheets", "a.pdf"), []byte("sheet v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustMason(t, "sync")
	return w
}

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

func TestRehashFlagsEachPartCitingTheFile(t *testing.T) {
	w := heldSheet(t)
	if code, out, _ := mason("validate"); code != 0 || !strings.Contains(out, "has changed since its checksum was recorded") || !strings.Contains(out, "mason rehash art_d1d1d1") {
		t.Fatalf("validate before: exit %d\n%s", code, out)
	}
	if out := mustMason(t, "stale"); out != "" {
		t.Fatalf("stale before the rehash:\n%s", out)
	}
	out := mustMason(t, "rehash", "art_d1d1d1", "-m", "the sheet was revised")
	if !strings.Contains(out, "set sha256 to "+testws.SumHex([]byte("sheet v2"))) || !strings.Contains(out, "(recorded: "+testws.SumHex([]byte("sheet v1"))+")") {
		t.Errorf("rehash printed:\n%s", out)
	}
	stale := mustMason(t, "stale")
	for _, want := range []string{"part_a1a1a1", "part_b1b1b1", "art_d1d1d1"} {
		if !strings.Contains(stale, want) {
			t.Errorf("stale lacks %s:\n%s", want, stale)
		}
	}
	if strings.Contains(stale, "fnd_a1a1a1") || strings.Contains(stale, "ev_") {
		t.Errorf("stale lists the finding or the evidence:\n%s", stale)
	}
	mustMason(t, "sync")
	if code, out, _ := mason("validate"); code != 0 || strings.Contains(out, "has changed since its checksum was recorded") {
		t.Errorf("validate after: exit %d\n%s", code, out)
	}
	if got := w.Read("artifact/art_d1d1d1.md"); !strings.Contains(got, testws.SumHex([]byte("sheet v2"))) {
		t.Errorf("artifact:\n%s", got)
	}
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
	t.Run("a held datasheet", func(t *testing.T) {
		w := heldSheet(t)
		mustMason(t, "rehash", "art_d1d1d1", "-m", "the sheet was revised")
		mustMason(t, "sync")
		before := w.Read("artifact/art_d1d1d1.md")
		mustMason(t, "recheck", "part_a1a1a1", "art_d1d1d1", "-m", "still holds")
		stale := mustMason(t, "stale")
		if strings.Contains(stale, "part_a1a1a1") || !strings.Contains(stale, "part_b1b1b1") {
			t.Errorf("stale:\n%s", stale)
		}
		if got := w.Read("artifact/art_d1d1d1.md"); got != before {
			t.Errorf("the artifact changed:\n%s", got)
		}
		if code, out, _ := mason("rehash", "art_d1d1d1"); code != 0 || !strings.Contains(out, "already matches") {
			t.Errorf("rehash asks for a second acknowledgement: exit %d, %q", code, out)
		}
	})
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
