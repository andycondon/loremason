package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/session"
)

// activityPath is where the session sess-1's activity lives in root.
func activityPath(root string) string {
	s := &session.Session{Key: "sess-1"}
	return filepath.Join(root, "graph", "activity", s.ActivityID()+".md")
}

// writeActivity puts an activity for session sess-1 in root, with partOf as
// the text after "part_of:" (starting with a space or a newline), or no
// part_of when partOf is "".
func writeActivity(t *testing.T, root, partOf string) {
	t.Helper()
	s := &session.Session{Key: "sess-1"}
	text := "---\nid: " + s.ActivityID() + "\ntitle: Work\nsession: sess-1\nstarted_at: 2026-11-28\ncreated: 2026-11-28\n"
	if partOf != "" {
		text += "part_of:" + partOf + "\n"
	}
	text += "---\n"
	p := activityPath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPartOfAloneNeverBindsTheSession(t *testing.T) {
	root := twoInitiatives(t)
	if code, _, errOut := mason("new", "task", "--title", "A task", "--part-of", "search"); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if _, err := os.Stat(activityPath(root)); err == nil {
		t.Error("an activity was written")
	}
	if code, out, _ := mason("session"); code != 0 || out != "" {
		t.Errorf("session: exit %d, stdout %q", code, out)
	}
}

func TestNewInitiativeTakesOverFromAValidVariable(t *testing.T) {
	root := twoInitiatives(t)
	t.Setenv("LOREMASON_INITIATIVE", "billing")
	code, _, errOut := mason("new", "initiative", "--title", "Fresh start")
	if code != 0 || !strings.Contains(errOut, "is now the session's initiative") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if _, err := os.Stat(activityPath(root)); err != nil {
		t.Errorf("no activity: %v", err)
	}
	if _, out, _ := mason("session"); !strings.HasSuffix(out, "(activity)\n") || strings.HasPrefix(out, "billing") {
		t.Errorf("session: %q", out)
	}
	// With no session, nothing is bound.
	root = twoInitiatives(t)
	t.Setenv("LOREMASON_SESSION", "")
	t.Setenv("LOREMASON_INITIATIVE", "billing")
	if code, _, errOut := mason("new", "initiative", "--title", "Another"); code != 0 || errOut != "" {
		t.Errorf("no session: exit %d, stderr %q", code, errOut)
	}
	if fs, _ := filepath.Glob(filepath.Join(root, "graph", "activity", "*.md")); len(fs) != 0 {
		t.Errorf("an activity was written: %v", fs)
	}
}

func TestNewPrdAndPlanDefaultToTheSessionsInitiative(t *testing.T) {
	twoInitiatives(t)
	mason("session", "search")
	for _, typ := range []string{"prd", "plan"} {
		code, out, errOut := mason("new", typ, "--title", "Something")
		if code != 0 {
			t.Errorf("%s: exit %d, stderr %q", typ, code, errOut)
			continue
		}
		if data, _ := os.ReadFile(strings.TrimSuffix(out, "\n")); !strings.Contains(string(data), "part_of:\n  - "+sessionIni) {
			t.Errorf("%s:\n%s", typ, data)
		}
	}
}

func TestDanglingActivityIsAnErrorThatSaysHowToRecover(t *testing.T) {
	root := twoInitiatives(t)
	writeActivity(t, root, " ini_zzzzzz")
	for _, args := range [][]string{
		{"session"},
		{"where"},
		{"new", "task", "--title", "Something"},
		{"new", "finding", "--title", "Caching helps"},
	} {
		code, out, errOut := mason(args...)
		if code == 0 || out != "" || !strings.Contains(errOut, "ini_zzzzzz") || !strings.Contains(errOut, "delete") {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
	if fs, _ := filepath.Glob(filepath.Join(root, "graph", "finding", "*.md")); len(fs) != 0 {
		t.Errorf("a finding was written: %v", fs)
	}
}

func TestActivityPartOfReadsEveryListForm(t *testing.T) {
	root := twoInitiatives(t)
	for name, partOf := range map[string]string{
		"scalar": " " + sessionIni,
		"flow":   " [" + sessionIni + "]",
		"block":  "\n  - " + sessionIni,
	} {
		writeActivity(t, root, partOf)
		if code, out, errOut := mason("session"); code != 0 || out != "search  (activity)\n" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, out, errOut)
		}
	}
	writeActivity(t, root, "\n  - "+sessionIni+"\n  - "+otherIni)
	if code, _, errOut := mason("session"); code == 0 || !strings.Contains(errOut, "part_of") {
		t.Errorf("two entries: exit %d, stderr %q", code, errOut)
	}
}

func TestIgnoredVariableIsNotedByEveryCommand(t *testing.T) {
	twoInitiatives(t)
	mason("session", "search")
	for _, v := range []string{"billing", "no-such-initiative"} {
		t.Setenv("LOREMASON_INITIATIVE", v)
		for _, args := range [][]string{
			{"session"},
			{"where"},
			{"new", "task", "--title", "Something"},
		} {
			code, _, errOut := mason(args...)
			if code != 0 || strings.Count(errOut, "ignored") != 1 || !strings.Contains(errOut, "LOREMASON_INITIATIVE="+v) {
				t.Errorf("%s %v: exit %d, stderr %q", v, args, code, errOut)
			}
		}
	}
}

func TestBadVariableWithRecheckIsAnEnvironmentError(t *testing.T) {
	w := staleBelief(t, workedExample)
	t.Setenv("LOREMASON_SESSION", "sess-1")
	t.Setenv("LOREMASON_INITIATIVE", "no-such-initiative")
	code, _, errOut := mason("recheck", "task_9w4hzd", "bel_7k3m9q", "-m", "Still holds")
	if code != 2 || !strings.Contains(errOut, "LOREMASON_INITIATIVE") || strings.Contains(errOut, "--help") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	if fs, _ := filepath.Glob(filepath.Join(w.Root, "graph", "evidence", "*.md")); len(fs) != 0 {
		t.Errorf("evidence written: %v", fs)
	}
}

func TestEnvironmentErrorsExitTwoWithoutAPointerToHelp(t *testing.T) {
	twoInitiatives(t)
	t.Setenv("LOREMASON_INITIATIVE", "no-such-initiative")
	for _, args := range [][]string{{"session"}, {"where"}, {"new", "task", "--title", "X"}} {
		code, _, errOut := mason(args...)
		if code != 2 || strings.Contains(errOut, "--help") {
			t.Errorf("%v: exit %d, stderr %q", args, code, errOut)
		}
	}
	t.Setenv("LOREMASON_INITIATIVE", "")
	t.Setenv("LOREMASON_SESSION", "a\nb")
	for _, args := range [][]string{{"session"}, {"where"}, {"new", "finding", "--title", "X"}, {"new", "initiative", "--title", "Y"}} {
		code, _, errOut := mason(args...)
		if code != 2 || strings.Contains(errOut, "--help") {
			t.Errorf("%v: exit %d, stderr %q", args, code, errOut)
		}
	}
}

func TestWhereRefusesAnEmptyName(t *testing.T) {
	twoInitiatives(t)
	mason("session", "search")
	if code, out, errOut := mason("where", ""); code != 2 || out != "" || !strings.Contains(errOut, "where needs an initiative") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestFindingHintsMentionMasonSession(t *testing.T) {
	twoInitiatives(t)
	if code, _, errOut := mason("new", "finding", "--title", "Caching helps"); code != 0 || !strings.Contains(errOut, "mason session <slug>") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}
