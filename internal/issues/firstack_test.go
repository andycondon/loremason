package issues

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/workspace"
)

const ackIssue = `---
id: art_a1a1a1
title: Issue
kind: issue
url: https://github.com/o/r/issues/1
created: 2026-11-22
---
`

func promoted(id, status string) string {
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
		"artifact/art_a1a1a1.md": ackIssue,
		"task/task_9w4hzd.md":    promoted("task_9w4hzd", "accepted"),
		"task/task_8v3gyc.md":    promoted("task_8v3gyc", "rejected"),
	})
	ws, err := workspace.Find(w.Root, "")
	if err != nil {
		t.Fatal(err)
	}
	fp, err := fingerprint.Parse("fp1:aaaaaaaaaaaa")
	if err != nil {
		t.Fatal(err)
	}
	acks := []FirstAck{{Task: "task_9w4hzd", FP: fp}, {Task: "task_8v3gyc", FP: fp}, {Task: "task_nope00", FP: fp}}

	got, err := RecordFirstAcks(ws, acks)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Task != "task_9w4hzd" {
		t.Fatalf("recorded %+v", got)
	}
	if !strings.Contains(w.Read("task/task_9w4hzd.md"), `issue_fp: "fp1:aaaaaaaaaaaa"`) {
		t.Fatal("issue_fp not written")
	}
	if strings.Contains(w.Read("task/task_8v3gyc.md"), "issue_fp") {
		t.Fatal("a task not in force was edited")
	}

	got, err = RecordFirstAcks(ws, acks)
	if err != nil || len(got) != 0 {
		t.Fatalf("second call recorded %+v, err %v", got, err)
	}
}

func TestRecordFirstAcksSkipsTasksNotInForceBeforeTheLock(t *testing.T) {
	// A workspace that was never found has no root to lock: reaching the lock would fail.
	got, err := RecordFirstAcks(&workspace.Workspace{Root: "/nonexistent/loremason"}, []FirstAck{{Task: "task_8v3gyc", Gone: true}})
	if err != nil || len(got) != 0 {
		t.Fatalf("recorded %+v, err %v", got, err)
	}
}
