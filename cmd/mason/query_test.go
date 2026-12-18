package main

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/foreman/tracker"
)

// task is a task that relies on the belief testws.Belief.
const task = "---\nid: task_9w4hzd\ntitle: Do it\nstatus: accepted\nrelies_on: [bel_7k3m9q]\ncreated: 2026-11-22\n---\n\nThe task.\n" + taskSections

func beliefAndTask(t *testing.T) *testws.Workspace {
	t.Helper()
	return newWorkspace(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief, "task/task_9w4hzd.md": task})
}

func TestFind(t *testing.T) {
	beliefAndTask(t)
	code, out, errOut := mason("find", "utf-8 failures")
	if code != 0 || errOut != "" || out != "bel_7k3m9q  belief  held  validate and encodings\n" {
		t.Errorf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
	if code, out, errOut := mason("find", "nothingmatches"); code != 0 || errOut != "" || out != "" {
		t.Errorf("no match: exit %d, stderr %q, stdout %q", code, errOut, out)
	}
}

func TestShow(t *testing.T) {
	beliefAndTask(t)
	mason("sync")
	code, out, errOut := mason("show", "bel_7k3m9q")
	want := "bel_7k3m9q  belief  held  validate and encodings\n" +
		"\nBoth failures are on files that aren't UTF-8.\n" +
		"\nlinks in:\n" +
		"  relies_on  task_9w4hzd  task  accepted  Do it  pinned r1 " + testws.BeliefFP + "\n"
	if code != 0 || errOut != "" || out != want {
		t.Errorf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	code, out, _ = mason("show", "task_9w4hzd")
	if code != 0 || !strings.Contains(out, "links out:\n  relies_on  bel_7k3m9q  belief  held  validate and encodings  pinned r1 ") {
		t.Errorf("exit %d, stdout:\n%s", code, out)
	}
}

func TestDependents(t *testing.T) {
	beliefAndTask(t)
	code, out, errOut := mason("dependents", "bel_7k3m9q")
	if code != 0 || errOut != "" || out != "1  task_9w4hzd  task  accepted  Do it  via relies_on of bel_7k3m9q\n" {
		t.Errorf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
}

func TestReopened(t *testing.T) {
	newWorkspace(t, map[string]string{
		"belief/bel_7k3m9q.md": strings.Replace(testws.Belief, "status: held", "status: incorrect", 1),
		"task/task_9w4hzd.md":  task,
		// the same task, turned down: it isn't listed
		"task/task_2b4cdf.md": strings.NewReplacer("task_9w4hzd", "task_2b4cdf", "status: accepted", "status: rejected").Replace(task),
	})
	code, out, errOut := mason("reopened")
	if code != 0 || errOut != "" || out != "task_9w4hzd  task  accepted  Do it  rests on  bel_7k3m9q  validate and encodings  (incorrect)\n" {
		t.Errorf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
}

// promotedShowFiles is a hollowed task tracked in the issue at issueURL, in an initiative, and a local task.
func promotedShowFiles(t *testing.T) map[string]string {
	files := initiativeWorkspace(t)
	files["artifact/art_a1a1a1.md"] = rec("art_a1a1a1", "Issue one", "kind: issue", "url: "+issueURL)
	files["task/task_p1p1p1.md"] = "---\nid: task_p1p1p1\ntitle: Promoted one\nstatus: accepted\npart_of: " + ini + "\ntracked_in: [art_a1a1a1]\ncreated: 2026-11-22\n---\n\nPromoted to [Issue one](" + issueURL + ").\n"
	return files
}

func TestStaleWordsAReacknowledgedSource(t *testing.T) {
	a := tracker.Issue{Title: "Issue title", Body: "one\n"}.Fingerprint().String()
	b := tracker.Issue{Title: "Issue title", Body: "two\n"}.Fingerprint().String()
	sessionWorkspaceWith(t, map[string]string{
		"artifact/art_a1a1a1.md": rec("art_a1a1a1", "Issue one", "kind: issue", "url: "+issueURL, "acked_fp: \""+b+"\""),
		"task/task_p1p1p1.md": "---\nid: task_p1p1p1\ntitle: Promoted one\nstatus: accepted\npart_of: " + sessionIni +
			"\ntracked_in: [art_a1a1a1]\ncreated: 2026-11-22\n---\n\nSee the issue.\n",
		"plan/plan_p1p1p1.md": rec("plan_p1p1p1", "Plan", "status: accepted", "derived_from: [{to: task_p1p1p1, rev: 1, fp: \"fp1:000000000000\", acked: \""+a+"\"}]"),
	})
	out := mustMason(t, "stale")
	if want := "task_p1p1p1's source changed and was acknowledged since this link was checked"; !strings.Contains(out, want) || !strings.Contains(out, "plan_p1p1p1") {
		t.Errorf("stale:\n%s", out)
	}
}
