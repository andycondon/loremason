package foreman

import (
	"errors"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/pinning"
)

func records() map[string]string {
	return map[string]string{"artifact/art_a1a1a1.md": issueArtifact, "task/task_9w4hzd.md": readyTask}
}

func TestHollowWritesThenSyncs(t *testing.T) {
	s := newStub(t, records())
	code, out, errOut := s.run("hollow", "task_9w4hzd", "--tracked-in", "art_a1a1a1")
	if code != 0 || errOut != "" || !strings.Contains(out, "graph/task/task_9w4hzd.md: link to art_a1a1a1") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if s.syncs != 1 {
		t.Errorf("synced %d times, want once", s.syncs)
	}
	if got := s.ws.Read("task/task_9w4hzd.md"); !strings.Contains(got, "tracked_in:\n  - art_a1a1a1\n") {
		t.Errorf("not hollow:\n%s", got)
	}
}

func TestHollowUsageErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"no artifact":      {[]string{"hollow", "task_9w4hzd"}, "mason: hollow needs --tracked-in, the artifact for the issue; see `mason hollow --help`\n"},
		"unknown artifact": {[]string{"hollow", "task_9w4hzd", "--tracked-in", "art_nope00"}, "mason: --tracked-in: "},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, records())
			code, out, errOut := s.run(tc.args...)
			if code != 2 || out != "" || !strings.HasPrefix(errOut, tc.want) || !strings.HasSuffix(errOut, "; see `mason hollow --help`\n") {
				t.Errorf("exit %d, stdout %q, stderr %q; want exit 2 and %q", code, out, errOut, tc.want)
			}
			if s.syncs != 0 || s.ws.Read("task/task_9w4hzd.md") != readyTask {
				t.Error("the task changed or synced")
			}
		})
	}
}

func TestHollowReportsSyncConflicts(t *testing.T) {
	s := newStub(t, records())
	task, art := s.ws.Node("task_9w4hzd"), s.ws.Node("art_a1a1a1")
	s.conflicts = &pinning.AckConflictError{Conflicts: []pinning.AckConflict{{Artifact: art, Holders: []graph.OldAck{{Holder: task}}}}}
	code, out, errOut := s.run("hollow", "task_9w4hzd", "--tracked-in", "art_a1a1a1")
	if code != 1 || errOut != "" {
		t.Errorf("exit %d, stderr %q; want exit 1 and nothing on stderr", code, errOut)
	}
	if want := s.conflicts.Error() + "\n"; !strings.HasSuffix(out, want) || !strings.Contains(out, "link to art_a1a1a1") {
		t.Errorf("stdout %q; want the actions, then %q", out, want)
	}
	if !strings.Contains(s.ws.Read("task/task_9w4hzd.md"), "tracked_in:") {
		t.Error("the task isn't hollow")
	}
}

func TestHollowSaysWhenSyncFails(t *testing.T) {
	s := newStub(t, records())
	s.syncErr = errors.New("disk full")
	code, out, errOut := s.run("hollow", "task_9w4hzd", "--tracked-in", "art_a1a1a1")
	want := "mason: task_9w4hzd is hollow, but pinning its links or writing the pages failed: disk full; run `mason sync` to finish\n"
	if code != 1 || errOut != want || !strings.Contains(out, "link to art_a1a1a1") {
		t.Errorf("exit %d, stdout %q, stderr %q; want %q", code, out, errOut, want)
	}
	if !strings.Contains(s.ws.Read("task/task_9w4hzd.md"), "tracked_in:") {
		t.Error("the task isn't hollow")
	}
}
