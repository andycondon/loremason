package main

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/workspace"
)

// These tests cover how a record is written as a link, and that show, where
// and find take --links and show takes --review.

func TestRecordFormatLine(t *testing.T) {
	w := newWorkspace(t, nil)
	ws, err := workspace.Find(w.Root, "")
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.ToSlash(ws.Root)
	s := index.Summary{ID: "bel_a1a1a1", Type: "belief", Status: "held", Title: "A", Path: "graph/belief/bel_a1a1a1.md"}
	tests := []struct {
		name string
		f    recordFormat
		s    index.Summary
		want string
	}{
		{"plain without the flag", recordFormat{ws: ws}, s, "bel_a1a1a1  belief  held  A"},
		{"link", recordFormat{ws: ws, links: true}, s, "[A](file://" + root + "/graph/belief/bel_a1a1a1.md) (bel_a1a1a1)  belief  held"},
		{"no status", recordFormat{ws: ws, links: true}, withStatus(s, ""), "[A](file://" + root + "/graph/belief/bel_a1a1a1.md) (bel_a1a1a1)  belief  -"},
		{"brackets in the title", recordFormat{ws: ws, links: true}, withTitle(s, "a [b] c"), "[a \\[b\\] c](file://" + root + "/graph/belief/bel_a1a1a1.md) (bel_a1a1a1)  belief  held"},
		{"no path falls back", recordFormat{ws: ws, links: true}, withPath(s, ""), "bel_a1a1a1  belief  held  A"},
	}
	for _, tc := range tests {
		if got := tc.f.line(tc.s); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

func withStatus(s index.Summary, v string) index.Summary { s.Status = v; return s }
func withTitle(s index.Summary, v string) index.Summary  { s.Title = v; return s }
func withPath(s index.Summary, v string) index.Summary   { s.Path = v; return s }

// addressOf pulls the address out of the first link in a line.
func addressOf(t *testing.T, line string) string {
	t.Helper()
	i := strings.Index(line, "](file://")
	if i < 0 {
		t.Fatalf("no link in %q", line)
	}
	rest := line[i+2:]
	j := strings.Index(rest, ") (")
	if j < 0 {
		t.Fatalf("no end of link in %q", line)
	}
	return rest[:j]
}

func TestLinkAddressLeadsToTheFileWhateverTheRootIsCalled(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a % and spaces in a path are checked on Unix paths")
	}
	w := testws.New(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	odd := filepath.Join(t.TempDir(), "my ws 50% (a) [b]")
	if err := os.Rename(w.Root, odd); err != nil {
		t.Fatal(err)
	}
	useVersion(t, testws.Version)
	t.Setenv("LOREMASON_WORKSPACE", odd)
	code, out, errOut := mason("find", "--links", "utf-8 failures")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if strings.Count(out, "\n") != 1 || strings.Contains(strings.TrimSuffix(out, "\n"), " 50%") {
		t.Errorf("want one line with the address escaped, got %q", out)
	}
	u, err := url.Parse(addressOf(t, out))
	if err != nil || u.Scheme != "file" {
		t.Fatalf("bad address in %q: %v", out, err)
	}
	if want := filepath.Join(odd, "graph", "belief", "bel_7k3m9q.md"); u.Path != want {
		t.Errorf("address leads to %q, want %q", u.Path, want)
	}
	if _, err := os.Stat(u.Path); err != nil {
		t.Errorf("the address leads nowhere: %v", err)
	}
}

func TestWhereLinksEachRecordToItsFile(t *testing.T) {
	w := newWorkspace(t, initiativeWorkspace(t))
	code, out, errOut := mason("where", "search", "--links")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	for _, r := range []struct{ id, title, rel string }{
		{ini, "Search", "initiative/" + ini + ".md"},
		{"task_a1a1a1", "Build the index", "task/task_a1a1a1.md"},
		{"task_b2b2b2", "Ship it", "task/task_b2b2b2.md"},
		{qid, "Which engine?", "question/" + qid + ".md"},
		{"dec_c3c3c3", "Use SQLite", "decision/dec_c3c3c3.md"},
	} {
		want := "[" + r.title + "](file://" + filepath.ToSlash(w.Path(r.rel)) + ") (" + r.id + ")"
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestShowLinksTheRecordAndEachLinkedRecord(t *testing.T) {
	plan := "---\nid: plan_k2x8wd\ntitle: A plan\nstatus: accepted\nderived_from: task_9w4hzd\ncreated: 2026-11-22\n---\n\nDo it.\n"
	w := newWorkspace(t, map[string]string{
		"belief/bel_7k3m9q.md": testws.Belief,
		"task/task_9w4hzd.md":  task,
		"plan/plan_k2x8wd.md":  plan,
	})
	mason("sync")
	code, out, errOut := mason("show", "task_9w4hzd", "--links")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	for _, r := range []struct{ id, title, rel string }{
		{"task_9w4hzd", "Do it", "task/task_9w4hzd.md"},
		{"plan_k2x8wd", "A plan", "plan/plan_k2x8wd.md"},
		{"bel_7k3m9q", "validate and encodings", "belief/bel_7k3m9q.md"},
	} {
		want := "[" + r.title + "](file://" + filepath.ToSlash(w.Path(r.rel)) + ") (" + r.id + ")"
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "links in:") || !strings.Contains(out, "links out:") {
		t.Errorf("want both directions in:\n%s", out)
	}
}

// reviewWorkspace is a workspace with a task, a review setting, and a root
// whose name needs quoting.
func reviewWorkspace(t *testing.T, name, review string) string {
	t.Helper()
	w := testws.New(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	root := filepath.Join(t.TempDir(), name)
	if err := os.Rename(w.Root, root); err != nil {
		t.Fatal(err)
	}
	if review != "" {
		cfg := filepath.Join(root, ".loremason", "config.yaml")
		data, err := os.ReadFile(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(cfg, append(data, []byte("review: "+review+"\n")...), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	useVersion(t, testws.Version)
	t.Setenv("LOREMASON_WORKSPACE", root)
	return root
}

func TestShowReviewPrintsTheCommand(t *testing.T) {
	root := reviewWorkspace(t, "plain", "bin/review")
	code, out, errOut := mason("show", "bel_7k3m9q", "--review")
	if want := "cd " + root + " && bin/review bel_7k3m9q\n"; code != 0 || errOut != "" || out != want {
		t.Errorf("exit %d, stderr %q, stdout %q, want %q", code, errOut, out, want)
	}
}

func TestShowReviewRunsInTheWorkspaceWhateverTheRootIsCalled(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the command line is for a POSIX shell")
	}
	root := reviewWorkspace(t, "my ws 50% it's", "./review.sh")
	script := "#!/bin/sh\nprintf '%s|%s' \"$PWD\" \"$1\" > ran.txt\n"
	if err := os.WriteFile(filepath.Join(root, "review.sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := mason("show", "bel_7k3m9q", "--review")
	if code != 0 || errOut != "" || strings.Count(out, "\n") != 1 {
		t.Fatalf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
	if !strings.Contains(out, "'") {
		t.Errorf("the root needs quoting: %q", out)
	}
	if b, err := exec.Command("sh", "-c", out).CombinedOutput(); err != nil {
		t.Fatalf("running %q: %v\n%s", out, err, b)
	}
	got, err := os.ReadFile(filepath.Join(root, "ran.txt"))
	if err != nil {
		t.Fatal(err)
	}
	wd, _ := filepath.EvalSymlinks(root)
	gotDir, id, _ := strings.Cut(string(got), "|")
	if gotDir2, _ := filepath.EvalSymlinks(gotDir); gotDir2 != wd || id != "bel_7k3m9q" {
		t.Errorf("ran in %q with %q, want %q and the ID", gotDir, id, wd)
	}
}

func TestShowReviewWithoutTheSetting(t *testing.T) {
	reviewWorkspace(t, "plain", "")
	code, out, errOut := mason("show", "bel_7k3m9q", "--review")
	if code == 0 || out != "" || !strings.Contains(errOut, ".loremason/config.yaml") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestShowReviewUnknownID(t *testing.T) {
	reviewWorkspace(t, "plain", "bin/review")
	code, out, errOut := mason("show", "bel_zzzzzz", "--review")
	if code == 0 || out != "" || errOut == "" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestShowReviewWithLinksIsAUsageMistake(t *testing.T) {
	reviewWorkspace(t, "plain", "bin/review")
	code, out, errOut := mason("show", "bel_7k3m9q", "--review", "--links")
	if code != 2 || out != "" || !strings.Contains(errOut, "--review") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestWithoutTheFlagsNothingLooksLikeALink(t *testing.T) {
	newWorkspace(t, initiativeWorkspace(t))
	for _, args := range [][]string{{"where", "search"}, {"find", "Search"}, {"show", "task_a1a1a1"}} {
		if _, out, _ := mason(args...); strings.Contains(out, "file://") || strings.Contains(out, "](") {
			t.Errorf("%v wrote a link:\n%s", args, out)
		}
	}
}

func TestRelativeWorkspaceOverrideGivesAbsoluteLinksAndReviewCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the command line is for a POSIX shell")
	}
	root := reviewWorkspace(t, "ws", "bin/review")
	t.Chdir(filepath.Dir(root))
	t.Setenv("LOREMASON_WORKSPACE", "./ws/../ws")
	code, out, errOut := mason("show", "bel_7k3m9q", "--links")
	if code != 0 || errOut != "" || !strings.Contains(out, "](file:///") {
		t.Errorf("exit %d, stderr %q, stdout %q, want an absolute file:// address", code, errOut, out)
	}
	code, out, errOut = mason("show", "bel_7k3m9q", "--review")
	if want := "cd " + root + " && bin/review bel_7k3m9q\n"; code != 0 || errOut != "" || out != want {
		t.Errorf("exit %d, stderr %q, stdout %q, want %q", code, errOut, out, want)
	}
}

func TestShowHelpShowsReviewAsASwitch(t *testing.T) {
	code, out, _ := mason("show", "--help")
	if code != 0 || !strings.Contains(out, "--review") || strings.Contains(out, "--review <") {
		t.Errorf("exit %d, help:\n%s", code, out)
	}
}

func TestWhereLinksEverySection(t *testing.T) {
	files := initiativeWorkspace(t)
	files["task/task_c3c3c3.md"] = rec("task_c3c3c3", "Write the docs", "status: proposed", "part_of: "+ini)
	files["artifact/art_a1a1a1.md"] = rec("art_a1a1a1", "Issue one", "kind: issue", "url: https://github.com/o/r/issues/1")
	files["task/task_p1p1p1.md"] = "---\nid: task_p1p1p1\ntitle: Promoted one\nstatus: accepted\npart_of: " + ini + "\ntracked_in: [art_a1a1a1]\ncreated: 2026-11-22\n---\n\nSee the issue.\n"
	files["belief/bel_7k3m9q.md"] = strings.Replace(testws.Belief, "status: held", "status: withdrawn", 1)
	files["task/task_d4d4d4.md"] = rec("task_d4d4d4", "Relies", "status: accepted", "part_of: "+ini, "relies_on: [bel_7k3m9q]")
	newWorkspace(t, files)
	f := issueFake("Issue title", "Body.")
	useTracker(t, f)
	code, out, errOut := mason("where", "search", "--links")
	if code != 0 || errOut != ackLine(f) {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	// Each section, by heading, and the records that must be links in it.
	sections := map[string][]string{
		"in progress":      {"task_a1a1a1"},
		"next up":          {"task_c3c3c3"},
		"blocked":          {"task_b2b2b2", "task_a1a1a1"}, // the task, then what it waits on
		"promoted":         {"task_p1p1p1"},
		"open questions":   {qid, "dec_c3c3c3"}, // the question, then its answer waiting
		"needs a re-check": {"bel_7k3m9q", "task_d4d4d4"},
	}
	for heading, ids := range sections {
		_, rest, ok := strings.Cut(out, "\n"+heading+"\n")
		if !ok {
			t.Errorf("no %q section in:\n%s", heading, out)
			continue
		}
		body, _, _ := strings.Cut(rest, "\n\n")
		lines := strings.Split(body, "\n")
		for _, id := range ids {
			found := false
			for _, l := range lines {
				if i := strings.Index(l, "](file://"); i > 0 && strings.Contains(l[i:], ") ("+id+")") {
					found = true
				}
			}
			if !found {
				t.Errorf("%s: %s is not a link in:\n%s", heading, id, body)
			}
		}
	}
}
