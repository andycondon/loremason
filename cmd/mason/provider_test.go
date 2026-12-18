package main

import (
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/workspace"
	"github.com/andycondon/loremason/packs/foreman/tracker/trackertest"
)

// These tests prove the wiring of provider.go: how the commands refresh issues
// and say what they recorded, and that every command rejects a bad fetch
// setting.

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
	if got := w.Read("artifact/art_a1a1a1.md"); !strings.Contains(got, `acked_fp: "fp1:`) {
		t.Errorf("no acked_fp in:\n%s", got)
	}
	if got := w.Read("task/task_p1p1p1.md"); strings.Contains(got, "issue_fp") {
		t.Errorf("issue_fp on the task:\n%s", got)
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
	if code, out, _ := mason("stale"); code != 0 || out != "" {
		t.Errorf("stale before the change is acknowledged: exit %d, %q", code, out)
	}
	mustMason(t, "rehash", "art_a1a1a1", "-m", "the issue changed")
	if code, out, _ := mason("stale"); code != 0 || !strings.Contains(out, "plan_k2x8wd") {
		t.Errorf("stale: exit %d, %q", code, out)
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

const firstAckIssue = `---
id: art_a1a1a1
title: Issue
kind: issue
url: https://github.com/o/r/issues/1
created: 2026-11-22
---
`

func firstAckTask(id, status string) string {
	return `---
id: ` + id + `
title: Report unreadable files
status: ` + status + `
tracked_in: [art_a1a1a1]
created: 2026-11-22
---

Promoted to [o/r#1](https://github.com/o/r/issues/1).
`
}

func TestRecordFirstAcks(t *testing.T) {
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": firstAckIssue,
		"task/task_9w4hzd.md":    firstAckTask("task_9w4hzd", "accepted"),
		"task/task_8v3gyc.md":    firstAckTask("task_8v3gyc", "rejected"),
	})
	ws, err := workspace.Find(w.Root, "")
	if err != nil {
		t.Fatal(err)
	}
	fp, err := fingerprint.Parse("fp1:aaaaaaaaaaaa")
	if err != nil {
		t.Fatal(err)
	}
	acks := []observe.FirstAck{{ID: "task_9w4hzd", FP: fp}, {ID: "task_8v3gyc", FP: fp}, {ID: "task_nope00", FP: fp}}

	got, err := recordFirstAcks(ws, acks)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "task_9w4hzd" {
		t.Fatalf("recorded %+v", got)
	}
	if !strings.Contains(w.Read("artifact/art_a1a1a1.md"), `acked_fp: "fp1:aaaaaaaaaaaa"`) {
		t.Fatal("acked_fp not written on the artifact")
	}
	if strings.Contains(w.Read("task/task_9w4hzd.md"), "issue_fp") {
		t.Fatal("the task was edited")
	}

	got, err = recordFirstAcks(ws, acks)
	if err != nil || len(got) != 0 {
		t.Fatalf("second call recorded %+v, err %v", got, err)
	}
}

func TestRecordFirstAcksRecordsOncePerArtifact(t *testing.T) {
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": firstAckIssue,
		"task/task_9w4hzd.md":    firstAckTask("task_9w4hzd", "accepted"),
		"task/task_8v3gyc.md":    firstAckTask("task_8v3gyc", "accepted"),
	})
	ws, err := workspace.Find(w.Root, "")
	if err != nil {
		t.Fatal(err)
	}
	a, _ := fingerprint.Parse("fp1:aaaaaaaaaaaa")
	b, _ := fingerprint.Parse("fp1:bbbbbbbbbbbb")
	got, err := recordFirstAcks(ws, []observe.FirstAck{{ID: "task_9w4hzd", FP: a}, {ID: "task_8v3gyc", FP: b}})
	if err != nil || len(got) != 1 || got[0].ID != "task_9w4hzd" {
		t.Fatalf("recorded %+v, err %v", got, err)
	}
	if !strings.Contains(w.Read("artifact/art_a1a1a1.md"), `acked_fp: "fp1:aaaaaaaaaaaa"`) {
		t.Error("the first acknowledgement didn't win")
	}
}

func TestRecordFirstAcksSkipsTasksNotInForceBeforeTheLock(t *testing.T) {
	// A workspace that was never found has no root to lock: reaching the lock would fail.
	got, err := recordFirstAcks(&workspace.Workspace{Root: "/nonexistent/loremason"}, []observe.FirstAck{{ID: "task_8v3gyc", Gone: true}})
	if err != nil || len(got) != 0 {
		t.Fatalf("recorded %+v, err %v", got, err)
	}
}

// useProvider makes the commands observe issues through p for the rest of the test.
func useProvider(t *testing.T, p observe.Provider) {
	t.Helper()
	old := newProvider
	newProvider = func(*workspace.Workspace) (observe.Provider, error) { return p, nil }
	t.Cleanup(func() { newProvider = old })
}
