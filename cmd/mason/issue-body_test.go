package main

import (
	"strings"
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

func TestIssueBodyWarnsOfLinksThatWontWork(t *testing.T) {
	body := readyTaskFile("") + "\nSee task_k3m9qx, [notes](../notes.md) and [site](https://example.com).\n"
	newWorkspace(t, map[string]string{"task/task_9w4hzd.md": body, "task/task_k3m9qx.md": rec("task_k3m9qx", "Other", "status: proposed", "progress: todo")})
	code, out, errOut := mason("issue-body", "task_9w4hzd")
	if code != 0 || out != strings.SplitN(body, "---\n", 3)[2] {
		t.Errorf("exit %d, stdout:\n%s", code, out)
	}
	if strings.Count(errOut, "warning") != 2 || !strings.Contains(errOut, "record ID task_k3m9qx") || !strings.Contains(errOut, "relative link ../notes.md") || strings.Contains(errOut, "example.com") {
		t.Errorf("stderr %q", errOut)
	}
}

func TestIssueBodyRefusals(t *testing.T) {
	unready := strings.Replace(readyTaskFile(""), "Say which file could not be read.", "", 1)
	for name, tc := range map[string]struct {
		records map[string]string
		want    string
	}{
		"no intent": {map[string]string{"task/task_9w4hzd.md": unready}, "write Intent first"},
		"a plan":    {map[string]string{"plan/plan_k2x8wd.md": "---\nid: plan_k2x8wd\ntitle: A plan\nstatus: proposed\nderived_from: task_9w4hzd\ncreated: 2026-11-22\n---\n\nDo it.\n", "task/task_9w4hzd.md": readyTaskFile("")}, "plan_k2x8wd is of type plan, which can't be tracked in an issue"},
		"promoted": {map[string]string{
			"artifact/art_a1a1a1.md": issueArtifact,
			"task/task_9w4hzd.md":    "---\nid: task_9w4hzd\ntitle: Report files\nstatus: accepted\ntracked_in: [art_a1a1a1]\ncreated: 2026-11-22\n---\n\nPromoted.\n",
		}, "already promoted"},
	} {
		t.Run(name, func(t *testing.T) {
			newWorkspace(t, tc.records)
			target := "task_9w4hzd"
			if strings.HasPrefix(tc.want, "plan_") {
				target = "plan_k2x8wd"
			}
			code, out, errOut := mason("issue-body", target)
			if code != 1 || out != "" || !strings.Contains(errOut, tc.want) {
				t.Errorf("exit %d, stdout %q, stderr %q; want %q", code, out, errOut, tc.want)
			}
		})
	}
}

func TestIssueBodyRefusesATaskEditedUnderAPin(t *testing.T) {
	plan := "---\nid: plan_k2x8wd\ntitle: A plan\nstatus: accepted\nderived_from: task_9w4hzd\ncreated: 2026-11-22\n---\n\nDo it.\n"
	w := newWorkspace(t, map[string]string{"plan/plan_k2x8wd.md": plan, "task/task_9w4hzd.md": readyTaskFile("")})
	mustMason(t, "sync")
	w.Edit("task/task_9w4hzd.md", "Say which file", "Name the file")
	code, out, errOut := mason("issue-body", "task_9w4hzd")
	if code != 1 || out != "" || !strings.Contains(errOut, "has errors; fix them first") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestIssueBodyWarnsOfTemplateSectionsAndDropsEmptyNotes(t *testing.T) {
	body := readyTaskFile("") + "\n## Notes\n\n_Only what the builder needs that the criteria can't say. Delete this section if there is nothing for it._\n"
	body = strings.Replace(body, "People find the file.", "_Why it is worth doing: what it makes possible, or what goes wrong without it._", 1)
	newWorkspace(t, map[string]string{"task/task_9w4hzd.md": body})
	code, out, errOut := mason("issue-body", "task_9w4hzd")
	if code != 0 || strings.Contains(out, "Notes") || !strings.Contains(out, "## Scope") {
		t.Errorf("exit %d, stdout:\n%s", code, out)
	}
	if strings.Count(errOut, "warning") != 1 || !strings.Contains(errOut, "Value still holds only the template; it will be filed as is") {
		t.Errorf("stderr %q", errOut)
	}
}
