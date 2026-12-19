package main

import (
	"testing"
)

const readyTaskBody = "\n## Intent\n\nSay which file could not be read.\n\n## Value\n\nPeople find the file.\n\n## Scope\n\nValidate only.\n\n## Acceptance criteria\n\n```gherkin\nFeature: reporting\n  Scenario: an unreadable file\n    Given a file that cannot be read\n    When validate runs\n    Then it names the file\n```\n"

const issueArtifact = "---\nid: art_a1a1a1\ntitle: o/r#1\nkind: issue\nurl: https://github.com/o/r/issues/1\ncreated: 2026-11-22\n---\n"

func readyTaskFile(extra string) string {
	return "---\nid: task_9w4hzd\ntitle: Report files\nstatus: accepted\nprogress: todo\n" + extra + "created: 2026-11-22\n---\n" + readyTaskBody
}

func TestIssueBodyPrintsTheWholeBody(t *testing.T) {
	newWorkspace(t, map[string]string{"task/task_9w4hzd.md": readyTaskFile("")})
	code, out, errOut := mason("issue-body", "task_9w4hzd")
	if code != 0 || errOut != "" || out != readyTaskBody {
		t.Errorf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
}
