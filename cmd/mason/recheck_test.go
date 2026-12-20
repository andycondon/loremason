package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/foreman/issuecache/cachetest"
	"github.com/andycondon/loremason/packs/foreman/tracker"
)

// snapshot is every file under the workspace, by path, with its bytes.
func snapshot(t *testing.T, w *testws.Workspace) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(w.Root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		files[p] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func sameFiles(t *testing.T, w *testws.Workspace, before map[string]string) {
	t.Helper()
	after := snapshot(t, w)
	if len(after) != len(before) {
		t.Errorf("the files changed: %d before, %d after", len(before), len(after))
	}
	for p, b := range before {
		if after[p] != b {
			t.Errorf("%s changed", p)
		}
	}
}

func mustMason(t *testing.T, args ...string) string {
	t.Helper()
	code, out, errOut := mason(args...)
	if code != 0 {
		t.Fatalf("mason %v: exit %d\n%s%s", args, code, out, errOut)
	}
	return out
}

// sessionWorkspaceWith is sessionWorkspace, with more records.
func sessionWorkspaceWith(t *testing.T, records map[string]string) *testws.Workspace {
	t.Helper()
	all := map[string]string{
		"initiative/" + sessionIni + ".md": "---\nid: " + sessionIni + "\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
	}
	for k, v := range records {
		all[k] = v
	}
	w := newWorkspace(t, all)
	t.Setenv("LOREMASON_SESSION", sessionKey)
	if code, _, errOut := mason("session", "search"); code != 0 {
		t.Fatalf("mason session search: exit %d, stderr %q", code, errOut)
	}
	return w
}

// driftedIssue is a workspace where a plan derives from a promoted task whose
// issue was acknowledged as textA and now reads textB in the cache. When
// keepA is false the cache doesn't hold the acknowledged copy.
func driftedIssue(t *testing.T, keepA bool) (w *testws.Workspace, fpB string) {
	t.Helper()
	a := tracker.Issue{Title: "Issue title", Body: "one\nsame\n"}
	b := tracker.Issue{Title: "Issue title", Body: "two\nsame\n"}
	w = sessionWorkspaceWith(t, map[string]string{
		"artifact/art_a1a1a1.md": rec("art_a1a1a1", "Issue one", "kind: issue", "url: "+issueURL, "acked_fp: \""+a.Fingerprint().String()+"\""),
		"task/task_p1p1p1.md": "---\nid: task_p1p1p1\ntitle: Promoted one\nstatus: accepted\npart_of: " + sessionIni +
			"\ntracked_in: [art_a1a1a1]\ncreated: 2026-11-22\n---\n\nSee the issue.\n",
		"plan/plan_p1p1p1.md": rec("plan_p1p1p1", "Plan", "status: accepted", "derived_from: [task_p1p1p1]"),
	})
	mustMason(t, "sync")
	opts := []cachetest.Option{cachetest.CheckedAt(time.Now().Add(-12 * time.Minute))}
	if keepA {
		opts = append(opts, cachetest.Acknowledged(a.Title, a.Body))
	}
	cachetest.Issue(t, w, issueURL, b.Title, b.Body, opts...)
	return w, b.Fingerprint().String()
}

func TestRecheckShowsAReacknowledgedSource(t *testing.T) {
	w, _ := driftedIssue(t, true)
	mustMason(t, "rehash", "art_a1a1a1", "-m", "the issue changed")
	mustMason(t, "sync")
	before := snapshot(t, w)
	code, out, errOut := mason("recheck", "plan_p1p1p1", "task_p1p1p1")
	if code != 0 || errOut != "" || !strings.Contains(out, "art_a1a1a1 was acknowledged again") || !strings.Contains(out, "the latest change is in ev_") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	sameFiles(t, w, before)
}

func TestRecheckWithAReasonClearsAReacknowledgedLink(t *testing.T) {
	w, _ := driftedIssue(t, true)
	mustMason(t, "rehash", "art_a1a1a1", "-m", "the issue changed")
	mustMason(t, "sync")
	art := w.Read("artifact/art_a1a1a1.md")
	if out := mustMason(t, "stale"); !strings.Contains(out, "plan_p1p1p1") {
		t.Fatalf("stale before:\n%s", out)
	}
	mustMason(t, "recheck", "plan_p1p1p1", "task_p1p1p1", "-m", "still holds")
	if out := mustMason(t, "stale"); strings.Contains(out, "plan_p1p1p1") {
		t.Errorf("stale after:\n%s", out)
	}
	if got := w.Read("artifact/art_a1a1a1.md"); got != art {
		t.Errorf("the artifact changed:\n%s", got)
	}
}
