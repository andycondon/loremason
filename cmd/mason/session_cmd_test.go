package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/session"
)

// twoInitiatives is a workspace with initiatives "search" and "billing" and a
// named session that has no initiative anywhere.
func twoInitiatives(t *testing.T) string {
	t.Helper()
	w := newWorkspace(t, map[string]string{
		"initiative/" + sessionIni + ".md": "---\nid: " + sessionIni + "\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
		"initiative/" + otherIni + ".md":   "---\nid: " + otherIni + "\ntitle: Billing\nslug: billing\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
	})
	t.Setenv("LOREMASON_SESSION", "sess-1")
	t.Setenv("LOREMASON_INITIATIVE", "")
	return w.Root
}

func TestSessionNamesTheInitiativeOnce(t *testing.T) {
	twoInitiatives(t)
	if code, out, errOut := mason("session"); code != 0 || out != "" || errOut != "" {
		t.Fatalf("before: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if code, out, errOut := mason("session", "search"); code != 0 || out != "search\n" || errOut != "" {
		t.Fatalf("bind: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if code, out, _ := mason("session"); code != 0 || out != "search  (activity)\n" {
		t.Errorf("show: exit %d, stdout %q", code, out)
	}
	// The same initiative again changes nothing; another is refused.
	if code, out, errOut := mason("session", "search"); code != 0 || out != "search\n" {
		t.Errorf("again: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if code, out, errOut := mason("session", "billing"); code != 2 || out != "" || !strings.Contains(errOut, "search") {
		t.Errorf("other: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if code, _, errOut := mason("session"); code != 0 || errOut != "" {
		t.Errorf("after: exit %d, stderr %q", code, errOut)
	}
}

func TestSessionShowsTheVariableAsItsSource(t *testing.T) {
	twoInitiatives(t)
	t.Setenv("LOREMASON_INITIATIVE", "billing")
	if code, out, _ := mason("session"); code != 0 || out != "billing  (LOREMASON_INITIATIVE)\n" {
		t.Errorf("exit %d, stdout %q", code, out)
	}
	// Once bound, the activity wins over the variable.
	if code, _, errOut := mason("session", "search"); code != 0 {
		t.Fatalf("bind: exit %d, stderr %q", code, errOut)
	}
	if code, out, _ := mason("session"); code != 0 || out != "search  (activity)\n" {
		t.Errorf("exit %d, stdout %q", code, out)
	}
}

func TestSessionNeedsASessionOnlyToBind(t *testing.T) {
	twoInitiatives(t)
	t.Setenv("LOREMASON_SESSION", "")
	// Showing works with no session: nothing, or the variable.
	if code, out, errOut := mason("session"); code != 0 || out != "" || errOut != "" {
		t.Errorf("show: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	t.Setenv("LOREMASON_INITIATIVE", "billing")
	if code, out, _ := mason("session"); code != 0 || out != "billing  (LOREMASON_INITIATIVE)\n" {
		t.Errorf("show with the variable: exit %d, stdout %q", code, out)
	}
	// Binding needs one.
	if code, _, errOut := mason("session", "search"); code != 2 || !strings.Contains(errOut, "LOREMASON_SESSION") {
		t.Errorf("bind: exit %d, stderr %q", code, errOut)
	}
}

func TestSessionRefusesAnEmptyName(t *testing.T) {
	root := twoInitiatives(t)
	for _, arg := range []string{"", "  "} {
		if code, _, errOut := mason("session", arg); code != 2 || !strings.Contains(errOut, "not an empty name") {
			t.Errorf("%q: exit %d, stderr %q", arg, code, errOut)
		}
	}
	if fs, _ := filepath.Glob(filepath.Join(root, "graph", "activity", "*.md")); len(fs) != 0 {
		t.Errorf("an activity was written: %v", fs)
	}
}

func TestSessionNonInitiative(t *testing.T) {
	root := twoInitiatives(t)
	task := newTask(t, root)
	code, _, errOut := mason("session", task)
	if code != 2 || !strings.Contains(errOut, "initiative") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	if fs, _ := filepath.Glob(filepath.Join(root, "graph", "activity", "*.md")); len(fs) != 0 {
		t.Errorf("an activity was written: %v", fs)
	}
}

// newTask makes a task under the first initiative and returns its ID.
func newTask(t *testing.T, root string) string {
	t.Helper()
	code, out, errOut := mason("new", "task", "--title", "A task", "--part-of", "search")
	if code != 0 {
		t.Fatalf("new task: exit %d, stderr %q", code, errOut)
	}
	return strings.TrimSuffix(filepath.Base(out), ".md\n")
}

func TestBadVariableIsAUsageError(t *testing.T) {
	root := twoInitiatives(t)
	t.Setenv("LOREMASON_INITIATIVE", "no-such-initiative")
	for _, args := range [][]string{
		{"session"},
		{"where"},
		{"new", "task", "--title", "Something"},
	} {
		code, out, errOut := mason(args...)
		if code != 2 || out != "" || !strings.Contains(errOut, "LOREMASON_INITIATIVE") {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
	if fs, _ := filepath.Glob(filepath.Join(root, "graph", "task", "*.md")); len(fs) != 0 {
		t.Errorf("a task was written: %v", fs)
	}
}

func TestBadVariableDoesNotStopANewInitiative(t *testing.T) {
	twoInitiatives(t)
	t.Setenv("LOREMASON_INITIATIVE", "no-such-initiative")
	code, _, errOut := mason("new", "initiative", "--title", "Fresh start")
	if code != 0 || !strings.Contains(errOut, "is now the session's initiative") {
		t.Fatalf("new initiative: exit %d, stderr %q", code, errOut)
	}
	// The activity has an initiative now, so the variable is only noted.
	code, _, errOut = mason("new", "finding", "--title", "Caching helps")
	if code != 0 || !strings.Contains(errOut, "ignored") {
		t.Errorf("new finding: exit %d, stderr %q", code, errOut)
	}
	if code, out, _ := mason("session"); code != 0 || !strings.HasSuffix(out, "(activity)\n") {
		t.Errorf("session: exit %d, stdout %q", code, out)
	}
}

func TestVariableAloneServesWithNoSession(t *testing.T) {
	root := twoInitiatives(t)
	t.Setenv("LOREMASON_SESSION", "")
	t.Setenv("LOREMASON_INITIATIVE", "billing")
	code, out, errOut := mason("new", "task", "--title", "Something")
	if code != 0 || !strings.Contains(errOut, "note: part_of is billing") {
		t.Fatalf("new: exit %d, stderr %q", code, errOut)
	}
	if data, _ := os.ReadFile(strings.TrimSuffix(out, "\n")); !strings.Contains(string(data), "part_of:\n  - "+otherIni) {
		t.Errorf("got:\n%s", data)
	}
	if code, out, _ := mason("where"); code != 0 || !strings.Contains(out, "Billing") {
		t.Errorf("where: exit %d, stdout %q", code, out)
	}
	if fs, _ := filepath.Glob(filepath.Join(root, "graph", "activity", "*.md")); len(fs) != 0 {
		t.Errorf("an activity was written: %v", fs)
	}
}

func TestSessionUnknownInitiative(t *testing.T) {
	root := twoInitiatives(t)
	if code, _, errOut := mason("session", "nope"); code != 2 || errOut == "" {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	if fs, _ := filepath.Glob(filepath.Join(root, "graph", "activity", "*.md")); len(fs) != 0 {
		t.Errorf("an activity was written: %v", fs)
	}
}

func TestNewFillsPartOfFromTheSession(t *testing.T) {
	twoInitiatives(t)
	mason("session", "search")
	for _, typ := range []string{"task", "design-doc", "question", "decision"} {
		code, out, errOut := mason("new", typ, "--title", "Something")
		if code != 0 || !strings.Contains(errOut, "note: part_of is search") {
			t.Fatalf("%s: exit %d, stderr %q", typ, code, errOut)
		}
		if data, _ := os.ReadFile(strings.TrimSuffix(out, "\n")); !strings.Contains(string(data), "part_of:\n  - "+sessionIni) {
			t.Errorf("%s:\n%s", typ, data)
		}
	}
	// An explicit --part-of wins and leaves the session where it was.
	code, out, errOut := mason("new", "task", "--title", "Else", "--part-of", "billing")
	if code != 0 || strings.Contains(errOut, "note:") {
		t.Fatalf("explicit: exit %d, stderr %q", code, errOut)
	}
	if data, _ := os.ReadFile(strings.TrimSuffix(out, "\n")); !strings.Contains(string(data), "part_of:\n  - "+otherIni) {
		t.Errorf("explicit:\n%s", data)
	}
	if _, out, _ := mason("session"); out != "search  (activity)\n" {
		t.Errorf("session moved: %q", out)
	}
}

func TestNewFillsPartOfFromTheVariable(t *testing.T) {
	twoInitiatives(t)
	t.Setenv("LOREMASON_INITIATIVE", "billing")
	code, out, errOut := mason("new", "task", "--title", "Something")
	if code != 0 || !strings.Contains(errOut, "note: part_of is billing") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if data, _ := os.ReadFile(strings.TrimSuffix(out, "\n")); !strings.Contains(string(data), "part_of:\n  - "+otherIni) {
		t.Errorf("got:\n%s", data)
	}
}

func TestNewWithoutAnInitiativeIsAUsageError(t *testing.T) {
	root := twoInitiatives(t)
	for key, hint := range map[string]string{
		"sess-1": "name one with --part-of, or run mason session <slug>",
		"":       "name one with --part-of, or set LOREMASON_SESSION and run mason session <slug>, or set LOREMASON_INITIATIVE",
	} {
		t.Setenv("LOREMASON_SESSION", key)
		code, out, errOut := mason("new", "task", "--title", "Something")
		if code != 2 || out != "" || !strings.Contains(errOut, hint) {
			t.Errorf("session %q: exit %d, stdout %q, stderr %q", key, code, out, errOut)
		}
	}
	if fs, _ := filepath.Glob(filepath.Join(root, "graph", "task", "*.md")); len(fs) != 0 {
		t.Errorf("a task was written: %v", fs)
	}
}

func TestNewRequirementNeedsPartOf(t *testing.T) {
	root := twoInitiatives(t)
	mason("session", "search")
	// A requirement's part_of may be a PRD or an initiative, so the session's
	// initiative isn't assumed.
	code, out, errOut := mason("new", "requirement", "--title", "Something")
	if code != 2 || out != "" || !strings.Contains(errOut, "needs --part-of") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if fs, _ := filepath.Glob(filepath.Join(root, "graph", "requirement", "*.md")); len(fs) != 0 {
		t.Errorf("a requirement was written: %v", fs)
	}
}

func TestNewStepIsNotDefaulted(t *testing.T) {
	twoInitiatives(t)
	mason("session", "search")
	// A step's part_of is a plan, so the session's initiative doesn't concern it.
	if code, _, errOut := mason("new", "step", "--title", "Something"); strings.Contains(errOut, "note: part_of") || strings.Contains(errOut, "needs --part-of") {
		t.Errorf("step: exit %d, stderr %q", code, errOut)
	}
	// Findings are attached, not filed under part_of.
	if code, _, errOut := mason("new", "finding", "--title", "Caching helps"); code != 0 || strings.Contains(errOut, "part_of") {
		t.Errorf("finding: exit %d, stderr %q", code, errOut)
	}
}

func TestNewInitiativeCleansUpWhenBindingFails(t *testing.T) {
	root := twoInitiatives(t)
	// Another session's activity sits where this session's would go.
	s := &session.Session{Key: "sess-1"}
	actv := filepath.Join(root, "graph", "activity", s.ActivityID()+".md")
	if err := os.MkdirAll(filepath.Dir(actv), 0o755); err != nil {
		t.Fatal(err)
	}
	other := "---\nid: " + s.ActivityID() + "\ntitle: Other\nsession: someone-else\nstarted_at: 2026-11-28\ncreated: 2026-11-28\n---\n"
	if err := os.WriteFile(actv, []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := mason("new", "initiative", "--title", "Fresh start")
	if code == 0 || !strings.Contains(errOut, "someone-else") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	files, _ := filepath.Glob(filepath.Join(root, "graph", "initiative", "*.md"))
	if len(files) != 2 {
		t.Errorf("initiatives left: %v", files)
	}
}

func TestNewInitiativeBindsTheSession(t *testing.T) {
	root := twoInitiatives(t)
	code, out, errOut := mason("new", "initiative", "--title", "Fresh start")
	if code != 0 || !strings.Contains(errOut, "is now the session's initiative") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	slug := regexp.MustCompile(`note: (\S+) is now`).FindStringSubmatch(errOut)[1]
	if _, got, _ := mason("session"); got != slug+"  (activity)\n" {
		t.Errorf("session: %q, want %q", got, slug)
	}
	if _, err := os.Stat(strings.TrimSuffix(out, "\n")); err != nil {
		t.Error(err)
	}
	// A second initiative leaves the session where it is and says so.
	code, _, errOut = mason("new", "initiative", "--title", "Another")
	if code != 0 || !strings.Contains(errOut, "the session keeps "+slug+" as its initiative") {
		t.Errorf("second: exit %d, stderr %q", code, errOut)
	}
	if _, got, _ := mason("session"); got != slug+"  (activity)\n" {
		t.Errorf("session moved: %q", got)
	}
	if fs, _ := filepath.Glob(filepath.Join(root, "graph", "activity", "*.md")); len(fs) != 1 {
		t.Errorf("activities: %v", fs)
	}
}

func TestNewInitiativeWithoutASessionWritesJustTheRecord(t *testing.T) {
	root := twoInitiatives(t)
	t.Setenv("LOREMASON_SESSION", "")
	code, _, errOut := mason("new", "initiative", "--title", "Fresh start")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if fs, _ := filepath.Glob(filepath.Join(root, "graph", "activity", "*.md")); len(fs) != 0 {
		t.Errorf("an activity was written: %v", fs)
	}
}

func TestWhereDefaultsToTheSessionsInitiative(t *testing.T) {
	twoInitiatives(t)
	code, _, errOut := mason("where")
	if code != 2 || !strings.Contains(errOut, "mason session <slug>") {
		t.Errorf("none: exit %d, stderr %q", code, errOut)
	}
	t.Setenv("LOREMASON_SESSION", "")
	if code, _, errOut := mason("where"); code != 2 || !strings.Contains(errOut, "LOREMASON_SESSION") {
		t.Errorf("unnamed: exit %d, stderr %q", code, errOut)
	}
	t.Setenv("LOREMASON_SESSION", "sess-1")
	mason("session", "search")
	_, want, _ := mason("where", "search")
	if code, out, errOut := mason("where"); code != 0 || out != want || !strings.Contains(out, "Search") {
		t.Errorf("exit %d, stderr %q\n%s\nwant\n%s", code, errOut, out, want)
	}
}
