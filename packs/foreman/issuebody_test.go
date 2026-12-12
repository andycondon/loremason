package foreman

import (
	"strings"
	"testing"
)

func TestIssueBodyPrintsTheBodyAfterItsWarnings(t *testing.T) {
	task := readyTask + "\nSee [notes](../notes.md).\n"
	s := newStub(t, map[string]string{"task/task_9w4hzd.md": task})
	code, out, errOut := s.run("issue-body", "task_9w4hzd")
	if code != 0 || out != readyTaskBody+"\nSee [notes](../notes.md).\n" {
		t.Errorf("exit %d, stdout:\n%s", code, out)
	}
	if want := "mason: warning: task_9w4hzd: relative link ../notes.md won't work in an issue\n"; errOut != want {
		t.Errorf("stderr %q, want %q", errOut, want)
	}
	if s.syncs != 0 || s.ws.Read("task/task_9w4hzd.md") != task {
		t.Error("issue-body wrote or synced")
	}
}

func TestIssueBodyRefusesATaskNotReady(t *testing.T) {
	unready := strings.Replace(readyTask, "Say which file could not be read.", "", 1)
	s := newStub(t, map[string]string{"task/task_9w4hzd.md": unready})
	code, out, errOut := s.run("issue-body", "task_9w4hzd")
	if code != 1 || out != "" || !strings.Contains(errOut, "write Intent first") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}
