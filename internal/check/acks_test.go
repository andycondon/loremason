package check

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
)

const ackOne = "fp1:aaaaaaaaaaaa"

// promotedTask is a task tracked in art_a1a1a1.
func promotedTask(id string) string {
	return rec(id, "Promoted", "status: accepted", "tracked_in: [art_a1a1a1]")
}

func issueArtifact(acked string) string {
	lines := []string{"kind: issue", "url: https://github.com/o/r/issues/1"}
	if acked != "" {
		lines = append(lines, "acked_fp: \""+acked+"\"")
	}
	return rec("art_a1a1a1", "Issue one", lines...)
}

func TestCheckStrayAcked(t *testing.T) {
	records := map[string]string{
		"artifact/art_a1a1a1.md": issueArtifact(""),
		"task/task_c1c1c1.md":    rec("task_c1c1c1", "Plain", "status: proposed"),
		"task/task_c2c2c2.md":    rec("task_c2c2c2", "Other", "status: proposed", "blocked_by: [{to: task_c1c1c1, acked: \""+ackOne+"\"}]"),
	}
	_, got := run(t, testws.New(t, records).Root)
	want := "task/task_c2c2c2.md:5: warning: `acked` on blocked_by[0] records nothing: it doesn't follow task_c1c1c1's outside source; run mason sync to drop it"
	if !strings.Contains(got, want) {
		t.Errorf("missing %q in:\n%s", want, got)
	}
}

func TestCheckAckedVia(t *testing.T) {
	for _, c := range []struct{ name, via, want string }{
		{"missing", "ev_z1z1z1", "`acked_via` points at `ev_z1z1z1`, which doesn't exist"},
		{"not evidence", "task_p1p1p1", "`acked_via` points at `task_p1p1p1`, which is of type task; it must point at evidence"},
	} {
		t.Run(c.name, func(t *testing.T) {
			records := map[string]string{
				"artifact/art_a1a1a1.md": rec("art_a1a1a1", "Issue one", "kind: issue", "url: https://github.com/o/r/issues/1", "acked_fp: \""+ackOne+"\"", "acked_via: "+c.via),
				"task/task_p1p1p1.md":    promotedTask("task_p1p1p1"),
			}
			_, got := run(t, testws.New(t, records).Root)
			if !strings.Contains(got, c.want) {
				t.Errorf("missing %q in:\n%s", c.want, got)
			}
		})
	}
}

// The field older workspaces kept an acknowledgement in is an error, so one
// left on a task is never silently ignored.
func TestCheckRefusesTheOldAckField(t *testing.T) {
	task := strings.Replace(promotedTask("task_p1p1p1"), "tracked_in:", "issue_fp: \""+ackOne+"\"\ntracked_in:", 1)
	_, got := run(t, testws.New(t, map[string]string{"artifact/art_a1a1a1.md": issueArtifact(""), "task/task_p1p1p1.md": task}).Root)
	if !strings.Contains(got, "error:") || !strings.Contains(got, "issue_fp") {
		t.Errorf("issue_fp isn't reported:\n%s", got)
	}
}
