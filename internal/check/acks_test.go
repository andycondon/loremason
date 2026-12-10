package check

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
)

const (
	ackOne = "fp1:aaaaaaaaaaaa"
	ackTwo = "fp1:bbbbbbbbbbbb"
)

// promotedTask is a task tracked in art_a1a1a1 holding the old field fp.
func promotedTask(id, fp string) string {
	lines := []string{"status: accepted", "tracked_in: [art_a1a1a1]"}
	if fp != "" {
		lines = append(lines, "issue_fp: \""+fp+"\"")
	}
	return rec(id, "Promoted", lines...)
}

func issueArtifact(acked string) string {
	lines := []string{"kind: issue", "url: https://github.com/o/r/issues/1"}
	if acked != "" {
		lines = append(lines, "acked_fp: \""+acked+"\"")
	}
	return rec("art_a1a1a1", "Issue one", lines...)
}

func TestCheckOldAckField(t *testing.T) {
	cases := []struct {
		name    string
		records map[string]string
		want    []string
	}{
		{"one holder", map[string]string{
			"artifact/art_a1a1a1.md": issueArtifact(""),
			"task/task_p1p1p1.md":    promotedTask("task_p1p1p1", ackOne),
		}, []string{"task/task_p1p1p1.md:6: warning: task_p1p1p1 holds issue_fp; run mason sync to move it to art_a1a1a1"}},
		{"two agreeing", map[string]string{
			"artifact/art_a1a1a1.md": issueArtifact(""),
			"task/task_p1p1p1.md":    promotedTask("task_p1p1p1", ackOne),
			"task/task_p2p2p2.md":    promotedTask("task_p2p2p2", ackOne),
		}, []string{"task_p1p1p1 holds issue_fp; run mason sync", "task_p2p2p2 holds issue_fp; run mason sync"}},
		{"two disagreeing", map[string]string{
			"artifact/art_a1a1a1.md": issueArtifact(""),
			"task/task_p1p1p1.md":    promotedTask("task_p1p1p1", ackOne),
			"task/task_p2p2p2.md":    promotedTask("task_p2p2p2", ackTwo),
		}, []string{"task/task_p1p1p1.md:6: warning: task_p1p1p1 (" + ackOne + ") and task_p2p2p2 (" + ackTwo + ") hold different acknowledgements of art_a1a1a1; remove the wrong issue_fp, then run mason sync"}},
		{"artifact already holds one", map[string]string{
			"artifact/art_a1a1a1.md": issueArtifact(ackOne),
			"task/task_p1p1p1.md":    promotedTask("task_p1p1p1", ackTwo),
		}, []string{"task_p1p1p1 holds issue_fp, but art_a1a1a1 already holds the acknowledgement; run mason sync to drop it"}},
		{"none held", map[string]string{
			"artifact/art_a1a1a1.md": issueArtifact(ackOne),
			"task/task_p1p1p1.md":    promotedTask("task_p1p1p1", ""),
		}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, got := run(t, testws.New(t, c.records).Root)
			var warns []string
			for _, l := range strings.Split(got, "\n") {
				if strings.Contains(l, "mason sync") {
					warns = append(warns, l)
				}
			}
			if len(warns) != len(c.want) {
				t.Fatalf("got %d sync warnings, want %d:\n%s", len(warns), len(c.want), got)
			}
			for i, w := range c.want {
				if !strings.Contains(warns[i], w) {
					t.Errorf("warning %d = %q, want it to contain %q", i, warns[i], w)
				}
			}
		})
	}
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
				"task/task_p1p1p1.md":    promotedTask("task_p1p1p1", ""),
			}
			_, got := run(t, testws.New(t, records).Root)
			if !strings.Contains(got, c.want) {
				t.Errorf("missing %q in:\n%s", c.want, got)
			}
		})
	}
}
