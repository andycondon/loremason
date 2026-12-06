package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/tracker"
	"github.com/andycondon/loremason/internal/tracker/trackertest"
)

// These tests prove the wiring of issues.go: how the commands refresh issues,
// say what they recorded, and carry on when the cache or the index fails.

func ackLine(f *trackertest.Fake) string {
	return "mason: recorded task_p1p1p1's issue as acknowledged (" + f.Issues[issueURL].Fingerprint().String() + ")\n"
}

func TestWhereAcknowledgesTheFirstFetchOnce(t *testing.T) {
	files := promotedFiles(t)
	files["plan/plan_k2x8wd.md"] = "---\nid: plan_k2x8wd\ntitle: The plan\nstatus: accepted\nderived_from: task_p1p1p1\npart_of: " + ini + "\ncreated: 2026-11-22\n---\n\nBody.\n"
	w := newWorkspace(t, files)
	f := issueFake("Issue title", "Body.")
	useTracker(t, f)
	if code, _, e := mason("sync"); code != 0 {
		t.Fatalf("sync: %d %s", code, e)
	}
	code, _, errOut := mason("where", "search")
	if code != 0 || errOut != ackLine(f) {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if got := w.Read("task/task_p1p1p1.md"); !strings.Contains(got, `issue_fp: "fp1:`) {
		t.Errorf("no issue_fp in:\n%s", got)
	}
	if code, out, e := mason("stale"); code != 0 || out != "" {
		t.Errorf("stale: exit %d, %q %q", code, out, e)
	}
	if code, _, e := mason("where", "search"); code != 0 || e != "" {
		t.Errorf("second where: exit %d, stderr %q", code, e)
	}
	iss := f.Issues[issueURL]
	iss.Body = "Changed."
	iss.Updated = issueTime.Add(time.Hour)
	f.Issues[issueURL] = iss
	if code, _, e := mason("where", "search", "--refresh"); code != 0 {
		t.Fatalf("refresh: exit %d, %s", code, e)
	}
	if code, out, _ := mason("stale"); code != 0 || !strings.Contains(out, "plan_k2x8wd") {
		t.Errorf("stale: exit %d, %q", code, out)
	}
}

func TestWhereRefreshIgnoresTheExpiry(t *testing.T) {
	newWorkspace(t, promotedFiles(t))
	f := issueFake("Issue title", "Body.")
	useTracker(t, f)
	mason("where", "search")
	iss := f.Issues[issueURL]
	iss.Title, iss.Updated = "New title", issueTime.Add(time.Hour)
	f.Issues[issueURL] = iss
	if _, out, _ := mason("where", "search"); !strings.Contains(out, "Issue title") {
		t.Errorf("fresh copy not used:\n%s", out)
	}
	if _, out, _ := mason("where", "search", "--refresh"); !strings.Contains(out, "  task_p1p1p1  task  accepted  New title\n") {
		t.Errorf("refresh not shown:\n%s", out)
	}
}

func TestShowWhenTheIndexCannotBeReopenedFailsWithoutPanicking(t *testing.T) {
	w := newWorkspace(t, promotedShowFiles(t))
	useTracker(t, issueFake("Issue title", "Body."))
	old := openIndex
	openIndex = func(string, *registry.Registry, graph.Allowed) (*index.Index, error) {
		return nil, errors.New("reopen failed")
	}
	t.Cleanup(func() { openIndex = old })
	for _, args := range [][]string{{"show", "task_p1p1p1", "--refresh"}, {"find", "Promoted"}, {"where", "search"}} {
		os.RemoveAll(filepath.Join(w.Root, ".loremason", "cache", "issues")) // a warm cache would need no reopen
		code, _, errOut := mason(args...)
		if code == 0 || !strings.Contains(errOut, "reopen failed") {
			t.Errorf("%v: exit %d, stderr %q", args, code, errOut)
		}
	}
}

// unreadableCache makes the issue cache a plain file, so it can't be read.
func unreadableCache(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, ".loremason", "cache")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "issues"), []byte("not a folder"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAnUnreadableCacheOnlyWarns(t *testing.T) {
	w := newWorkspace(t, promotedFiles(t))
	useTracker(t, issueFake("Issue title", "Body."))
	if code, _, e := mason("sync"); code != 0 {
		t.Fatalf("sync: %d %s", code, e)
	}
	unreadableCache(t, w.Root)
	for _, args := range [][]string{{"validate"}, {"sync"}, {"stale"}, {"where", "search"}} {
		code, _, errOut := mason(args...)
		if code != 0 || strings.Count(errOut, "couldn't read the issue cache") != 1 {
			t.Errorf("%v: exit %d, stderr %q", args, code, errOut)
		}
	}
}

func TestAnyCommandRejectsABadFetchSetting(t *testing.T) {
	newWorkspace(t, promotedFiles(t))
	t.Setenv("LOREMASON_ISSUES_FETCH", "maybe")
	code, _, errOut := mason("stale")
	if code != 1 || !strings.Contains(errOut, "LOREMASON_ISSUES_FETCH") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

func TestWhereListsAnIssueThatWasReopened(t *testing.T) {
	newWorkspace(t, promotedFiles(t))
	f := issueFake("Issue title", "Body.")
	useTracker(t, f)
	setState := func(st tracker.State, updated time.Time) {
		iss := f.Issues[issueURL]
		iss.State, iss.Updated = st, updated
		f.Issues[issueURL] = iss
	}
	listed := func(refresh bool) bool {
		args := []string{"where", "search"}
		if refresh {
			args = append(args, "--refresh")
		}
		code, out, e := mason(args...)
		if code != 0 {
			t.Fatalf("exit %d, stderr %q", code, e)
		}
		return strings.Contains(out, promotedLines)
	}
	if !listed(false) {
		t.Fatal("open issue not listed")
	}
	setState(tracker.Closed, issueTime.Add(time.Hour))
	if listed(true) {
		t.Fatal("closed issue listed")
	}
	setState(tracker.Open, issueTime.Add(2*time.Hour))
	if !listed(true) {
		t.Error("reopened issue not listed")
	}
}

func TestShowOfAPromotedTaskNotInForceRecordsNoAcknowledgement(t *testing.T) {
	files := promotedShowFiles(t)
	files["task/task_p1p1p1.md"] = strings.Replace(files["task/task_p1p1p1.md"], "status: accepted", "status: rejected", 1)
	w := newWorkspace(t, files)
	f := issueFake("Issue title", "Body.")
	useTracker(t, f)
	code, _, errOut := mason("show", "task_p1p1p1", "--refresh")
	if code != 0 || strings.Contains(errOut, "acknowledged") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	if got := w.Read("task/task_p1p1p1.md"); strings.Contains(got, "issue_fp") {
		t.Errorf("issue_fp recorded:\n%s", got)
	}
}

func TestAnUnreadableCacheWarnsOnceWhenIssuesAreFetched(t *testing.T) {
	w := newWorkspace(t, promotedFiles(t))
	useTracker(t, issueFake("Issue title", "Body."))
	if code, _, e := mason("sync"); code != 0 {
		t.Fatalf("sync: %d %s", code, e)
	}
	unreadableCache(t, w.Root)
	code, _, errOut := mason("where", "search")
	if code != 0 || strings.Count(errOut, "warning:") != 1 || !strings.Contains(errOut, "issue cache") {
		t.Errorf("exit %d, want exactly one warning line, stderr %q", code, errOut)
	}
}

func TestWhereDoesNotReopenTheIndexWhenNothingChanged(t *testing.T) {
	newWorkspace(t, promotedFiles(t))
	useTracker(t, issueFake("Issue title", "Body."))
	t.Setenv("LOREMASON_ISSUES_FETCH", "off")
	opens := 0
	old := openIndex
	openIndex = func(root string, r *registry.Registry, a graph.Allowed) (*index.Index, error) {
		opens++
		return old(root, r, a)
	}
	t.Cleanup(func() { openIndex = old })
	if code, _, e := mason("where", "search"); code != 0 {
		t.Fatalf("where: %d %s", code, e)
	}
	if opens != 0 { // openIndex is the reopen after a refresh; the command's own open doesn't go through it
		t.Errorf("the index was reopened %d times though nothing changed", opens)
	}
}
