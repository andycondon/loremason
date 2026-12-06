package main

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/issuecache"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/tracker"
)

// snapshot is every file under the workspace, by path, with its bytes.
func snapshot(t *testing.T, w *testws.Workspace) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(w.Root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		files[p] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func sameFiles(t *testing.T, w *testws.Workspace, before map[string]string) {
	t.Helper()
	after := snapshot(t, w)
	if len(after) != len(before) {
		t.Errorf("the files changed: %d before, %d after", len(before), len(after))
	}
	for p, b := range before {
		if after[p] != b {
			t.Errorf("%s changed", p)
		}
	}
}

// staleBelief is the worked example after the belief narrows to Latin-1, as a
// breaking revision: the task's link to it is stale.
func staleBelief(t *testing.T, records map[string]string) *testws.Workspace {
	t.Helper()
	w := newWorkspace(t, records)
	mustMason(t, "sync")
	mustMason(t, "revise", "bel_7k3m9q", "--breaking")
	w.Edit("belief/bel_7k3m9q.md", "claim: validate doesn't handle non-UTF-8 input", "claim: validate doesn't handle Latin-1 input")
	mustMason(t, "sync")
	return w
}

func mustMason(t *testing.T, args ...string) string {
	t.Helper()
	code, out, errOut := mason(args...)
	if code != 0 {
		t.Fatalf("mason %v: exit %d\n%s%s", args, code, out, errOut)
	}
	return out
}

var workedExample = map[string]string{"belief/bel_7k3m9q.md": testws.Belief, "task/task_9w4hzd.md": testws.Task}

func TestRecheckShowsWhatChanged(t *testing.T) {
	w := staleBelief(t, workedExample)
	before := snapshot(t, w)
	code, out, errOut := mason("recheck", "task_9w4hzd", "bel_7k3m9q")
	want := "task_9w4hzd relies_on bel_7k3m9q: stale, pinned r1, now r2 (breaking)\n" +
		"  r1 claim: validate doesn't handle non-UTF-8 input\n" +
		"  r2 claim: validate doesn't handle Latin-1 input\n"
	if code != 0 || errOut != "" || out != want {
		t.Errorf("exit %d, stderr %q, stdout:\n%s\nwant:\n%s", code, errOut, out, want)
	}
	sameFiles(t, w, before)
}

// git runs git in dir, as a person with a name, and returns its output.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=T", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestRecheckOfALongRecordNamesTheCommit(t *testing.T) {
	// A task keeps old revisions in git, not inline: the plan relies on it.
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	w := newWorkspace(t, map[string]string{
		"belief/bel_7k3m9q.md": testws.Belief,
		"task/task_9w4hzd.md":  testws.Task,
		"plan/plan_k2x8wd.md":  "---\nid: plan_k2x8wd\ntitle: Plan\nstatus: accepted\nderived_from: task_9w4hzd\ncreated: 2026-11-22\n---\n\nCatch the error.\n",
	})
	git(t, w.Root, "init", "-q")
	mustMason(t, "sync")
	git(t, w.Root, "add", ".")
	git(t, w.Root, "commit", "-q", "-m", "r1")
	commit := git(t, w.Root, "rev-parse", "HEAD")
	mustMason(t, "revise", "task_9w4hzd", "--breaking")
	w.Edit("task/task_9w4hzd.md", "validate names any file it can't read.", "validate names any file it can't read, and why.")
	mustMason(t, "sync")
	before := snapshot(t, w)
	code, out, errOut := mason("recheck", "plan_k2x8wd", "task_9w4hzd")
	if code != 0 || errOut != "" || !strings.HasPrefix(out, "plan_k2x8wd derived_from task_9w4hzd: stale, pinned r1, now r2 (breaking)\n") {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	want := "  r1 is in commit " + commit + "; see git diff " + commit + " -- graph/task/task_9w4hzd.md\n"
	if !strings.Contains(out, want) {
		t.Errorf("want %q in:\n%s", want, out)
	}
	sameFiles(t, w, before)
}

func TestRecheckLeavesOutALinkWithNoConcern(t *testing.T) {
	// A mentions link beside the relies_on link needs nothing, so it isn't shown.
	task := strings.Replace(testws.Task, "relies_on: [bel_7k3m9q]", "relies_on: [bel_7k3m9q]\nmentions: [bel_7k3m9q]", 1)
	staleBelief(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief, "task/task_9w4hzd.md": task})
	out := mustMason(t, "recheck", "task_9w4hzd", "bel_7k3m9q")
	if strings.Contains(out, "mentions") || strings.Count(out, "relies_on") != 1 {
		t.Errorf("output:\n%s", out)
	}
}

func TestRecheckWithABlankReasonIsAUsageError(t *testing.T) {
	w := staleBelief(t, workedExample)
	before := snapshot(t, w)
	for _, m := range []string{"", "  \t"} {
		code, out, errOut := mason("recheck", "task_9w4hzd", "bel_7k3m9q", "-m", m)
		if code != 2 || out != "" || !strings.Contains(errOut, "-m needs a reason") {
			t.Errorf("-m %q: exit %d, stdout %q, stderr %q", m, code, out, errOut)
		}
	}
	sameFiles(t, w, before)
}

func TestRecheckOfRecordsWithNoLinkSaysSo(t *testing.T) {
	w := newWorkspace(t, workedExample)
	mustMason(t, "sync")
	before := snapshot(t, w)
	code, out, errOut := mason("recheck", "bel_7k3m9q", "task_9w4hzd", "-m", "No link at all.")
	if code != 1 || out != "" || !strings.Contains(errOut, "bel_7k3m9q has no link to task_9w4hzd") || strings.Contains(errOut, "needs no re-check") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	sameFiles(t, w, before)
}

func TestRecheckWritesNothingWhenTheRecordCannotBeWritten(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	t.Setenv("LOREMASON_SESSION", "")
	w := staleBelief(t, workedExample)
	dir := filepath.Dir(w.Path("task/task_9w4hzd.md"))
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	code, out, errOut := mason("recheck", "task_9w4hzd", "bel_7k3m9q", "-m", "Still holds.")
	if code != 1 || out != "" || errOut == "" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	os.Chmod(dir, 0o755)
	for _, sub := range []string{"evidence", "activity"} {
		if entries, _ := os.ReadDir(filepath.Dir(w.Path(sub + "/x"))); len(entries) != 0 {
			t.Errorf("%s was left behind: %v", sub, entries)
		}
	}
	if !strings.Contains(w.Read("task/task_9w4hzd.md"), "{to: bel_7k3m9q, rev: 1, fp: \""+testws.BeliefFP+"\"}") {
		t.Errorf("the task changed:\n%s", w.Read("task/task_9w4hzd.md"))
	}
}

func TestRecheckStillHoldsStopsEarly(t *testing.T) {
	w := sessionWorkspaceWith(t, workedExample)
	mustMason(t, "sync")
	mustMason(t, "revise", "bel_7k3m9q", "--breaking")
	w.Edit("belief/bel_7k3m9q.md", "claim: validate doesn't handle non-UTF-8 input", "claim: validate doesn't handle Latin-1 input")
	mustMason(t, "sync")

	out := mustMason(t, "recheck", "task_9w4hzd", "bel_7k3m9q", "-m", "The outcome doesn't depend on which encodings fail.")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 || !strings.Contains(lines[1], "re-pin `relies_on[0]` to bel_7k3m9q@r2") {
		t.Fatalf("output:\n%s", out)
	}
	ev := lines[0]
	id := strings.TrimSuffix(filepath.Base(ev), ".md")
	text, err := os.ReadFile(ev)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?m)^generated_by: actv_[0-9a-z]{6}$`).Match(text) ||
		!regexp.MustCompile(`(?m)^about:\n  - task_9w4hzd$`).Match(text) ||
		!strings.Contains(string(text), "The outcome doesn't depend on which encodings fail.") ||
		!strings.Contains(string(text), "title: Re-check of task_9w4hzd against bel_7k3m9q@r2\n") {
		t.Errorf("the evidence:\n%s", text)
	}
	fp := w.Node("bel_7k3m9q").Fingerprint().String()
	if task := w.Read("task/task_9w4hzd.md"); !strings.Contains(task, "{to: bel_7k3m9q, rev: 2, fp: \""+fp+"\", via: "+id+"}") {
		t.Errorf("the pin:\n%s", task)
	}
	if n := w.Node("task_9w4hzd"); len(n.Revisions) != 1 {
		t.Errorf("the task got a new revision: %+v", n.Revisions)
	}
	if out := mustMason(t, "stale"); strings.Contains(out, "task_9w4hzd") {
		t.Errorf("stale before sync:\n%s", out)
	}
	if out := mustMason(t, "where", "search"); strings.Contains(out, "task_9w4hzd") {
		t.Errorf("where before sync:\n%s", out)
	}
	mustMason(t, "sync")
	if out := mustMason(t, "stale"); strings.Contains(out, "task_9w4hzd") {
		t.Errorf("stale:\n%s", out)
	}
	if code, out, errOut := mason("validate"); code != 0 {
		t.Errorf("validate: exit %d\n%s%s", code, out, errOut)
	}
}

// sessionWorkspaceWith is sessionWorkspace, with more records.
func sessionWorkspaceWith(t *testing.T, records map[string]string) *testws.Workspace {
	t.Helper()
	all := map[string]string{
		"initiative/" + sessionIni + ".md": "---\nid: " + sessionIni + "\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
	}
	for k, v := range records {
		all[k] = v
	}
	w := newWorkspace(t, all)
	t.Setenv("LOREMASON_SESSION", "sess-1")
	if code, _, errOut := mason("session", "search"); code != 0 {
		t.Fatalf("mason session search: exit %d, stderr %q", code, errOut)
	}
	return w
}

func TestRecheckMovesEveryLinkToTheTargetTogether(t *testing.T) {
	two := strings.Replace(testws.Task, "relies_on: [bel_7k3m9q]", "relies_on: [bel_7k3m9q, bel_7k3m9q]", 1)
	w := staleBelief(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief, "task/task_9w4hzd.md": two})
	if out := mustMason(t, "recheck", "task_9w4hzd", "bel_7k3m9q"); strings.Count(out, "stale, pinned r1") != 2 {
		t.Errorf("both links should show:\n%s", out)
	}
	out := mustMason(t, "recheck", "task_9w4hzd", "bel_7k3m9q", "-m", "Both still hold.")
	id := strings.TrimSuffix(filepath.Base(strings.Split(out, "\n")[0]), ".md")
	if n := strings.Count(w.Read("task/task_9w4hzd.md"), "via: "+id+"}"); n != 2 {
		t.Errorf("both pins should name %s, got %d:\n%s", id, n, w.Read("task/task_9w4hzd.md"))
	}
	if stale := w.Stale(); len(stale) != 0 {
		t.Errorf("still stale: %v", stale)
	}
}

func TestRecheckClearsAnUnderminedSupport(t *testing.T) {
	// The undermining evidence was seen a minute ago, as a timed value with
	// its offset, so the re-check made now is observed after it.
	earlier := time.Now().Add(-time.Minute)
	sessionWorkspaceWith(t, map[string]string{
		"belief/bel_b1b1b1.md": rec("bel_b1b1b1", "Belief", "claim: it is so", "status: held", "asserted_by: agent",
			"support: [{id: s1, evidence: ev_e1e1e1, direction: supports}]"),
		"evidence/ev_e1e1e1.md":  rec("ev_e1e1e1", "Old", "observed_at: 2026-11-22T10:00:00Z", "from: []"),
		"evidence/ev_e2e2e2.md":  rec("ev_e2e2e2", "New", "observed_at: "+earlier.Format(time.RFC3339), "from: []", "undermines: [ev_e1e1e1]"),
		"decision/dec_d1d1d1.md": rec("dec_d1d1d1", "Dec", "status: accepted", "part_of: "+sessionIni, "relies_on: [bel_b1b1b1]"),
	})
	mustMason(t, "sync")
	if out := mustMason(t, "where", "search"); !strings.Contains(out, "dec_d1d1d1") {
		t.Fatalf("where before:\n%s", out)
	}
	out := mustMason(t, "recheck", "dec_d1d1d1", "bel_b1b1b1")
	if !strings.HasPrefix(out, "dec_d1d1d1 relies_on bel_b1b1b1: doubted\n") || !strings.Contains(out, "  doubted by:\n    ev_e2e2e2  New\n") {
		t.Errorf("without a reason:\n%s", out)
	}
	mustMason(t, "recheck", "dec_d1d1d1", "bel_b1b1b1", "-m", "The new reading doesn't change the claim.")
	if out := mustMason(t, "where", "search"); strings.Contains(out, "dec_d1d1d1") {
		t.Errorf("where before sync:\n%s", out)
	}
	if out := mustMason(t, "stale"); strings.Contains(out, "dec_d1d1d1") {
		t.Errorf("stale before sync:\n%s", out)
	}
	mustMason(t, "sync")
	if out := mustMason(t, "where", "search"); strings.Contains(out, "dec_d1d1d1") {
		t.Errorf("where after:\n%s", out)
	}
}

func TestRecheckOfAClosedTargetWritesNothing(t *testing.T) {
	w := sessionWorkspaceWith(t, map[string]string{
		"task/task_t1t1t1.md": rec("task_t1t1t1", "Old", "status: superseded", "part_of: "+sessionIni),
		"task/task_t2t2t2.md": rec("task_t2t2t2", "New", "status: accepted", "part_of: "+sessionIni),
		"plan/plan_p1p1p1.md": rec("plan_p1p1p1", "Live", "status: accepted", "part_of: "+sessionIni, "derived_from: [task_t1t1t1]"),
	})
	mustMason(t, "sync")
	before := snapshot(t, w)
	for _, args := range [][]string{
		{"recheck", "plan_p1p1p1", "task_t1t1t1", "-m", "Still fine."},
		{"recheck", "plan_p1p1p1", "task_t1t1t1"},
	} {
		code, out, errOut := mason(args...)
		if code != 1 || out != "" || !strings.Contains(errOut, "task_t1t1t1 is superseded, so it can't still hold; drop the link, or point it at what replaced it") {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
		sameFiles(t, w, before)
	}
	if out := mustMason(t, "where", "search"); !strings.Contains(out, "plan_p1p1p1") {
		t.Fatalf("where before:\n%s", out)
	}
	// Retarget with a bare ID: sync pins it afresh.
	plan := regexp.MustCompile(`(?s)derived_from:.*?\n(\w+:)`).ReplaceAllString(w.Read("plan/plan_p1p1p1.md"), "derived_from: [task_t2t2t2]\n$1")
	w.Write("plan/plan_p1p1p1.md", plan)
	mustMason(t, "sync")
	if out := mustMason(t, "stale"); strings.Contains(out, "plan_p1p1p1") {
		t.Errorf("stale:\n%s", out)
	}
	if out := mustMason(t, "where", "search"); strings.Contains(out, "plan_p1p1p1") {
		t.Errorf("where after:\n%s", out)
	}
}

func TestRecheckWithNothingToRecheck(t *testing.T) {
	w := newWorkspace(t, workedExample)
	mustMason(t, "sync")
	before := snapshot(t, w)
	for _, args := range [][]string{
		{"recheck", "task_9w4hzd", "bel_7k3m9q", "-m", "Fine."},
		{"recheck", "task_9w4hzd", "bel_7k3m9q"},
	} {
		code, out, errOut := mason(args...)
		want := "the link from " + args[1] + " to " + args[2] + " needs no re-check"
		if code != 1 || out != "" || !strings.Contains(errOut, want) {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
		sameFiles(t, w, before)
	}
}

func TestRecheckIsWired(t *testing.T) {
	newWorkspace(t, workedExample)
	if code, out, _ := mason("recheck", "--help"); code != 0 || !strings.Contains(out, "mason recheck <record> <target>") || !strings.Contains(out, "-m") {
		t.Errorf("--help: exit %d\n%s", code, out)
	}
	for _, args := range [][]string{{"recheck", "tsk_9w4hzd", "bel_7k3m9q"}, {"recheck", "task_9w4hzd", "bel_7k3m9r"}} {
		code, _, errOut := mason(args...)
		if code != 1 || !strings.Contains(errOut, "did you mean") {
			t.Errorf("%v: exit %d, stderr %q", args, code, errOut)
		}
	}
}

func TestParallelRechecksWriteOneEvidence(t *testing.T) {
	// Six processes re-check the same stale link at once. They take turns:
	// the first writes the evidence and re-pins, and the rest then find the
	// link needs no re-check. Nothing is left half-written.
	bin := filepath.Join(t.TempDir(), "mason")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	w := staleBelief(t, workedExample)
	runMason := func(args ...string) (int, string) {
		cmd := exec.Command(bin, args...)
		cmd.Env = append(os.Environ(), "LOREMASON_WORKSPACE="+w.Root)
		out, err := cmd.CombinedOutput()
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), string(out)
		} else if err != nil {
			t.Fatal(err)
		}
		return 0, string(out)
	}
	const n = 6
	codes, outs := make([]int, n), make([]string, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i], outs[i] = runMason("recheck", "task_9w4hzd", "bel_7k3m9q", "-m", fmt.Sprintf("r%d", i))
		}()
	}
	wg.Wait()
	wins := 0
	for i := range n {
		switch {
		case codes[i] == 0:
			wins++
		case codes[i] != 1 || !strings.Contains(outs[i], "needs no re-check"):
			t.Errorf("run %d: exit %d\n%s", i, codes[i], outs[i])
		}
	}
	if wins != 1 {
		t.Errorf("%d runs succeeded, want 1", wins)
	}
	files, _ := filepath.Glob(filepath.Join(w.Root, "graph", "evidence", "*.md"))
	if len(files) != 1 {
		t.Errorf("evidence files: %v", files)
	}
	if code, out := runMason("validate"); code != 0 {
		t.Errorf("validate: exit %d\n%s", code, out)
	}
}

func TestRecheckWithASessionButNoInitiativeNamesTheFlag(t *testing.T) {
	w := staleBelief(t, workedExample)
	t.Setenv("LOREMASON_SESSION", "sess-2") // a session with no activity
	code, out, errOut := mason("recheck", "task_9w4hzd", "bel_7k3m9q", "-m", "Still holds")
	if code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if !strings.Contains(errOut, "run mason session <slug>") || strings.Count(errOut, "\n") != 1 {
		t.Errorf("stderr %q", errOut)
	}
	if fs, _ := filepath.Glob(filepath.Join(w.Root, "graph", "activity", "*.md")); len(fs) != 0 {
		t.Errorf("an activity was written: %v", fs)
	}
}

// driftedIssue is a workspace where a plan derives from a promoted task whose
// issue was acknowledged as textA and now reads textB in the cache. When
// keepA is false the cache doesn't hold the acknowledged copy.
func driftedIssue(t *testing.T, keepA bool) (w *testws.Workspace, fpB string) {
	t.Helper()
	a := tracker.Issue{Title: "Issue title", Body: "one\nsame\n"}
	b := tracker.Issue{Title: "Issue title", Body: "two\nsame\n"}
	w = sessionWorkspaceWith(t, map[string]string{
		"artifact/art_a1a1a1.md": rec("art_a1a1a1", "Issue one", "kind: issue", "url: "+issueURL),
		"task/task_p1p1p1.md": "---\nid: task_p1p1p1\ntitle: Promoted one\nstatus: accepted\npart_of: " + sessionIni +
			"\ntracked_in: [art_a1a1a1]\nissue_fp: \"" + a.Fingerprint().String() + "\"\ncreated: 2026-11-22\n---\n\nSee the issue.\n",
		"plan/plan_p1p1p1.md": rec("plan_p1p1p1", "Plan", "status: accepted", "derived_from: [task_p1p1p1]"),
	})
	mustMason(t, "sync")
	e := issuecache.Entry{URL: issueURL, CurrentURL: issueURL, Result: issuecache.Found, CheckedAt: time.Now().Add(-12 * time.Minute),
		Title: b.Title, Body: b.Body, State: tracker.Open, FP: b.Fingerprint()}
	if keepA {
		e.Acknowledged = &issuecache.Copy{FP: a.Fingerprint(), Title: a.Title, Body: a.Body, FetchedAt: e.CheckedAt.Add(-time.Hour)}
	}
	if err := issuecache.Write(w.Root, e); err != nil {
		t.Fatal(err)
	}
	return w, b.Fingerprint().String()
}

func TestRecheckShowsADriftedIssue(t *testing.T) {
	w, _ := driftedIssue(t, true)
	before := snapshot(t, w)
	code, out, errOut := mason("recheck", "plan_p1p1p1", "task_p1p1p1")
	if code != 0 || !strings.HasPrefix(out, "plan_p1p1p1 derived_from task_p1p1p1: drifted") {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	for _, want := range []string{"fetched 12m ago", "    two\n", "    - one\n", "    + two\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	sameFiles(t, w, before)
}

func TestRecheckInAFreshCheckoutSaysTheEarlierTextIsMissing(t *testing.T) {
	driftedIssue(t, false)
	out := mustMason(t, "recheck", "plan_p1p1p1", "task_p1p1p1")
	if want := "isn't in this checkout's cache; see the issue's edit history at " + issueURL; !strings.Contains(out, want) {
		t.Errorf("missing %q in:\n%s", want, out)
	}
}

func TestRecheckWithAReasonClearsADriftedIssue(t *testing.T) {
	w, fpB := driftedIssue(t, true)
	mustMason(t, "recheck", "plan_p1p1p1", "task_p1p1p1", "-m", "still holds")
	if got := w.Read("task/task_p1p1p1.md"); !strings.Contains(got, `issue_fp: "`+fpB+`"`) {
		t.Errorf("issue_fp should be %s:\n%s", fpB, got)
	}
	if out := mustMason(t, "stale"); out != "" {
		t.Errorf("stale:\n%s", out)
	}
	if err := os.RemoveAll(filepath.Join(w.Root, ".loremason", "cache")); err != nil {
		t.Fatal(err)
	}
	if out := mustMason(t, "stale"); out != "" {
		t.Errorf("stale without the cache:\n%s", out)
	}
	e := issuecache.Entry{URL: issueURL, CurrentURL: issueURL, Result: issuecache.Found, CheckedAt: time.Now(),
		Title: "Issue title", Body: "two\nsame\n", State: tracker.Open, FP: tracker.Issue{Title: "Issue title", Body: "two\nsame\n"}.Fingerprint()}
	if err := issuecache.Write(w.Root, e); err != nil {
		t.Fatal(err)
	}
	if out := mustMason(t, "stale"); out != "" {
		t.Errorf("stale with the cache back:\n%s", out)
	}
}
