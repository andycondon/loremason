package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/page"
)

// These tests prove the status command is wired: what it prints, its exit
// code, and what it leaves on disk. The rules are tested in pinning and check.

const statusActor = "who_a1a1a1"

func statusTask(id, status string, lines ...string) string {
	return rec(id, "Task "+id, append([]string{"status: " + status, "progress: todo"}, lines...)...)
}

func statusDecision(id, status string, lines ...string) string {
	return rec(id, "Decision "+id, append([]string{"status: " + status}, lines...)...)
}

func iniRec(id, slug string) string {
	return rec(id, "Initiative "+slug, "slug: "+slug, "status: active", "purpose: Find things.")
}

func useSession(t *testing.T, key, actor string) {
	t.Helper()
	t.Setenv("LOREMASON_SESSION", key)
	t.Setenv("LOREMASON_ACTOR", actor)
}

func TestStatusSetsEachRowAndShowNamesWhoDidIt(t *testing.T) {
	for _, c := range []struct {
		name, path, record, id, from, to string
	}{
		{"task proposed to accepted", "task/task_a1a1a1.md", statusTask("task_a1a1a1", "proposed"), "task_a1a1a1", "proposed", "accepted"},
		{"task proposed to rejected", "task/task_a1a1a1.md", statusTask("task_a1a1a1", "proposed"), "task_a1a1a1", "proposed", "rejected"},
		{"decision proposed to leaning", "decision/dec_a1a1a1.md", statusDecision("dec_a1a1a1", "proposed"), "dec_a1a1a1", "proposed", "leaning"},
		{"task accepted to proposed", "task/task_a1a1a1.md", statusTask("task_a1a1a1", "accepted"), "task_a1a1a1", "accepted", "proposed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			newWorkspace(t, map[string]string{c.path: c.record})
			useSession(t, "k1", statusActor)
			code, out, errOut := mason("status", c.to, c.id)
			if want := c.id + ": " + c.from + " -> " + c.to + "\n"; code != 0 || !strings.HasPrefix(out, want) {
				t.Fatalf("exit %d, stderr %q, stdout %q, want %q", code, errOut, out, want)
			}
			code, out, _ = mason("show", c.id)
			if code != 0 || !strings.Contains(out, c.to) || !strings.Contains(out, "set by  mason status, session k1, actor "+statusActor) {
				t.Errorf("show: exit %d\n%s", code, out)
			}
		})
	}
}

func TestStatusSetsSeveralRecordsInTwoInitiatives(t *testing.T) {
	newWorkspace(t, map[string]string{
		"initiative/ini_a1a1a1.md": iniRec("ini_a1a1a1", "one"),
		"initiative/ini_b2b2b2.md": iniRec("ini_b2b2b2", "two"),
		"task/task_a1a1a1.md":      statusTask("task_a1a1a1", "proposed", "part_of: ini_a1a1a1"),
		"task/task_b2b2b2.md":      statusTask("task_b2b2b2", "proposed", "part_of: ini_a1a1a1"),
		"task/task_c3c3c3.md":      statusTask("task_c3c3c3", "proposed", "part_of: ini_b2b2b2"),
	})
	code, out, errOut := mason("status", "accepted", "task_a1a1a1", "task_b2b2b2", "task_c3c3c3")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, errOut, out)
	}
	for _, id := range []string{"task_a1a1a1", "task_b2b2b2", "task_c3c3c3"} {
		if !strings.Contains(out, id+": proposed -> accepted\n") {
			t.Errorf("no line for %s:\n%s", id, out)
		}
	}
}

func TestStatusSupersedingTakesTwoRuns(t *testing.T) {
	newWorkspace(t, map[string]string{
		"decision/dec_a1a1a1.md": statusDecision("dec_a1a1a1", "accepted"),
		"decision/dec_b2b2b2.md": statusDecision("dec_b2b2b2", "proposed", "supersedes: [dec_a1a1a1]"),
	})
	mustMason(t, "sync")
	code, out, _ := mason("status", "accepted", "dec_b2b2b2")
	if code != 0 || !strings.HasPrefix(out, "dec_b2b2b2: proposed -> accepted\n") || !strings.Contains(out, "warning: ") || !strings.Contains(out, "dec_a1a1a1, which is accepted; it should be superseded") {
		t.Fatalf("first run: exit %d\n%s", code, out)
	}
	code, out, _ = mason("status", "superseded", "dec_a1a1a1")
	if code != 0 || out != "dec_a1a1a1: accepted -> superseded\n" {
		t.Fatalf("second run: exit %d\n%s", code, out)
	}
	if _, show, _ := mason("show", "dec_a1a1a1"); !strings.Contains(show, "superseded") {
		t.Errorf("show:\n%s", show)
	}
}

func TestStatusSupersededPrintsTheMentionsWarning(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"decision/dec_a1a1a1.md": statusDecision("dec_a1a1a1", "accepted"),
		"task/task_t1t1t1.md":    statusTask("task_t1t1t1", "accepted", "mentions: [dec_a1a1a1]"),
	})
	mustMason(t, "sync")
	code, out, _ := mason("status", "superseded", "dec_a1a1a1")
	want := fmt.Sprintf("graph/task/task_t1t1t1.md:%d: warning: every decision that `mentions` leads to is superseded: dec_a1a1a1; point it at what is in force now\n",
		keyLine(t, w, "task/task_t1t1t1.md", "mentions"))
	if code != 0 || !strings.HasPrefix(out, "dec_a1a1a1: accepted -> superseded\n") || !strings.Contains(out, want) {
		t.Errorf("exit %d, want %q in:\n%s", code, want, out)
	}
}

func TestStatusRefusesAStatusTheTypeDoesNotHave(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"task/task_a1a1a1.md": statusTask("task_a1a1a1", "proposed"),
		"task/task_b2b2b2.md": statusTask("task_b2b2b2", "proposed"),
	})
	orig := w.Read("task/task_a1a1a1.md")
	code, out, _ := mason("status", "held", "task_a1a1a1")
	if code != 1 || !strings.Contains(out, "task_a1a1a1: not changed: setting this task to held would give") || !strings.Contains(out, "proposed") || !strings.Contains(out, "accepted") {
		t.Errorf("held: exit %d\n%s", code, out)
	}
	if w.Read("task/task_a1a1a1.md") != orig {
		t.Error("the task changed")
	}
	if code, out, _ := mason("status", "accepted", "task_b2b2b2"); code != 0 || !strings.HasPrefix(out, "task_b2b2b2: proposed -> accepted\n") {
		t.Errorf("accepted: exit %d\n%s", code, out)
	}
}

func TestStatusRefusesATypeItDoesNotCover(t *testing.T) {
	finding := "---\nid: fnd_a1a1a1\ntitle: A finding\ncreated: 2026-11-22\n---\n\nBody.\n"
	w := newWorkspace(t, map[string]string{"finding/fnd_a1a1a1.md": finding})
	code, out, _ := mason("status", "accepted", "fnd_a1a1a1")
	if code != 1 || !strings.Contains(out, "mason status sets only these types") {
		t.Errorf("exit %d\n%s", code, out)
	}
	if w.Read("finding/fnd_a1a1a1.md") != finding {
		t.Error("the finding changed")
	}
}

func TestStatusNamesAnIdItCannotFindAndSetsTheRest(t *testing.T) {
	newWorkspace(t, map[string]string{"task/task_a1a1a1.md": statusTask("task_a1a1a1", "proposed")})
	code, out, _ := mason("status", "accepted", "task_zzzzzz", "task_a1a1a1")
	if code != 1 || !strings.Contains(out, "task_a1a1a1: proposed -> accepted\n") || !strings.Contains(out, "task_zzzzzz: not changed: ") {
		t.Errorf("exit %d\n%s", code, out)
	}
	if _, show, _ := mason("show", "task_a1a1a1"); !strings.Contains(show, "accepted") {
		t.Errorf("show:\n%s", show)
	}
}

func questionWorkspace(extra map[string]string) map[string]string {
	files := map[string]string{
		"question/q_a1a1a1.md":   rec("q_a1a1a1", "Which engine?", "question: Which engine do we use?"),
		"decision/dec_a1a1a1.md": statusDecision("dec_a1a1a1", "accepted", "answers: q_a1a1a1"),
		"decision/dec_b2b2b2.md": statusDecision("dec_b2b2b2", "proposed", "answers: q_a1a1a1"),
	}
	for k, v := range extra {
		files[k] = v
	}
	return files
}

func TestStatusReportsAWarningTheChangeCauses(t *testing.T) {
	newWorkspace(t, questionWorkspace(nil))
	mustMason(t, "sync")
	code, out, _ := mason("status", "accepted", "dec_b2b2b2")
	if code != 0 || !strings.Contains(out, "dec_b2b2b2: proposed -> accepted\n") || !strings.Contains(out, "warning: ") || !strings.Contains(out, "only one record in force should") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestStatusDoesNotReportAWarningItsSyncClears(t *testing.T) {
	newWorkspace(t, map[string]string{"decision/dec_a1a1a1.md": statusDecision("dec_a1a1a1", "proposed")})
	code, out, _ := mason("status", "accepted", "dec_a1a1a1")
	if code != 0 || out != "dec_a1a1a1: proposed -> accepted\ngraph/decision/dec_a1a1a1.md: record the fingerprint of revision 1\n" && strings.Contains(out, "warning") {
		t.Errorf("exit %d\n%s", code, out)
	}
	if strings.Contains(out, "warning") {
		t.Errorf("a warning was printed:\n%s", out)
	}
}

func TestStatusSaysAlreadyAndChangesNothing(t *testing.T) {
	w := newWorkspace(t, map[string]string{"task/task_a1a1a1.md": statusTask("task_a1a1a1", "accepted")})
	before := w.Read("task/task_a1a1a1.md")
	code, out, _ := mason("status", "accepted", "task_a1a1a1")
	if code != 0 || out != "task_a1a1a1: already accepted\n" || w.Read("task/task_a1a1a1.md") != before {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestStatusRegeneratesThePages(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/ini_a1a1a1.md": iniRec("ini_a1a1a1", "one"),
		"task/task_a1a1a1.md":      statusTask("task_a1a1a1", "proposed", "part_of: ini_a1a1a1"),
	})
	mustMason(t, "sync")
	pagePath := filepath.Join(w.Root, filepath.FromSlash(page.Path("one")))
	before, _ := os.ReadFile(pagePath)
	mustMason(t, "status", "accepted", "task_a1a1a1")
	after, err := os.ReadFile(pagePath)
	if err != nil || bytes.Equal(before, after) || !strings.Contains(string(after), "accepted") {
		t.Errorf("the page did not change (err %v):\n%s", err, after)
	}
}

func TestStatusSaysWhenSyncFails(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/ini_a1a1a1.md": iniRec("ini_a1a1a1", "one"),
		"decision/dec_a1a1a1.md":   statusDecision("dec_a1a1a1", "proposed", "part_of: ini_a1a1a1"),
	})
	dir := filepath.Dir(filepath.Join(w.Root, filepath.FromSlash(page.Path("one"))))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	if os.Geteuid() == 0 {
		t.Skip("root can write to a read-only directory")
	}
	code, out, _ := mason("status", "accepted", "dec_a1a1a1")
	if code != 1 || !strings.Contains(out, "sync didn't finish (") || !strings.Contains(out, "permission denied") || !strings.Contains(out, "), so the pages are stale until mason sync runs\n") {
		t.Errorf("exit %d\n%s", code, out)
	}
	if strings.Contains(out, page.Path("one")) && strings.Contains(out, "write") {
		t.Errorf("an action line claims a write that didn't happen:\n%s", out)
	}
	if got := w.Read("decision/dec_a1a1a1.md"); !strings.Contains(got, "status: accepted") {
		t.Errorf("the decision wasn't written:\n%s", got)
	}
}

func TestStatusSaysWhenARecordChangesWhileSyncRuns(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/ini_a1a1a1.md": iniRec("ini_a1a1a1", "one"),
		"decision/dec_a1a1a1.md":   statusDecision("dec_a1a1a1", "proposed", "part_of: ini_a1a1a1"),
	})
	hooked := false
	syncBetween := func() {
		if !hooked {
			hooked = true
			w.Write("decision/dec_a1a1a1.md", w.Read("decision/dec_a1a1a1.md")+"\nEdited while sync ran.\n")
		}
	}
	app := &cli.App{Name: "mason", Commands: []*cli.Command{newStatusCmd(nil, syncBetween)}}
	var out, errb bytes.Buffer
	code := app.Run([]string{"status", "accepted", "dec_a1a1a1"}, &out, &errb)
	if !hooked {
		t.Fatal("sync didn't reach its commit")
	}
	if code != 1 || !strings.Contains(out.String(), "dec_a1a1a1: proposed -> accepted\n") ||
		!strings.Contains(out.String(), "sync didn't finish (records changed while it ran), so the pages are stale until mason sync runs\n") ||
		!strings.Contains(out.String(), "graph/decision/dec_a1a1a1.md: changed while sync ran\n") ||
		strings.Contains(out.String(), "nothing written") {
		t.Errorf("exit %d, stderr %q\n%s", code, errb.String(), out.String())
	}
}

func TestStatusReportsAPageSyncLeftAlone(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/ini_a1a1a1.md": iniRec("ini_a1a1a1", "one"),
		"task/task_a1a1a1.md":      statusTask("task_a1a1a1", "proposed", "part_of: ini_a1a1a1"),
	})
	pagePath := filepath.Join(w.Root, filepath.FromSlash(page.Path("one")))
	if err := os.MkdirAll(filepath.Dir(pagePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pagePath, []byte("A hand-written page.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := mason("status", "accepted", "task_a1a1a1")
	_, syncOut, _ := mason("sync", "--dry-run")
	want := ""
	for _, l := range strings.Split(syncOut, "\n") {
		if strings.HasPrefix(l, page.Path("one")+": ") {
			want = l + "\n"
		}
	}
	if want == "" || code != 1 || strings.Count(out, page.Path("one")) != 1 || !strings.Contains(out, want) {
		t.Errorf("exit %d\n%s", code, out)
	}
	if got, _ := os.ReadFile(pagePath); string(got) != "A hand-written page.\n" {
		t.Errorf("the page was written over:\n%s", got)
	}
}

func TestStatusIgnoresAPageLeftAloneForAnUnrelatedInitiative(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/ini_a1a1a1.md": iniRec("ini_a1a1a1", "one"),
		"initiative/ini_b2b2b2.md": iniRec("ini_b2b2b2", "two"),
		"task/task_a1a1a1.md":      statusTask("task_a1a1a1", "proposed", "part_of: ini_a1a1a1"),
	})
	pagePath := filepath.Join(w.Root, filepath.FromSlash(page.Path("two")))
	if err := os.MkdirAll(filepath.Dir(pagePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pagePath, []byte("A hand-written page.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := mason("status", "accepted", "task_a1a1a1")
	if code != 0 || strings.Contains(out, page.Path("two")) {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestStatusTrailWithoutAnActorOrASession(t *testing.T) {
	for _, c := range []struct{ name, key, actor, want string }{
		{"session only", "k1", "", "set by  mason status, session k1; no actor recorded"},
		{"neither", "", "", "set by  mason status; no session or actor recorded"},
	} {
		t.Run(c.name, func(t *testing.T) {
			newWorkspace(t, map[string]string{"task/task_a1a1a1.md": statusTask("task_a1a1a1", "proposed")})
			useSession(t, c.key, c.actor)
			mustMason(t, "status", "accepted", "task_a1a1a1")
			if _, out, _ := mason("show", "task_a1a1a1"); !strings.Contains(out, c.want+"\n") {
				t.Errorf("show:\n%s", out)
			}
		})
	}
}

func TestStatusAHandEditAfterwardsNamesNoOne(t *testing.T) {
	w := newWorkspace(t, map[string]string{"task/task_a1a1a1.md": statusTask("task_a1a1a1", "proposed")})
	mustMason(t, "status", "accepted", "task_a1a1a1")
	w.Edit("task/task_a1a1a1.md", "status: accepted", "status: rejected")
	if _, out, _ := mason("show", "task_a1a1a1"); strings.Contains(out, "set by") {
		t.Errorf("show named someone:\n%s", out)
	}
}

func TestStatusLeavesAPromotedTasksIssueAlone(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "gh-called")
	bin := t.TempDir()
	script := "#!/bin/sh\ntouch " + marker + "\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	files := promotedFiles(t)
	w := newWorkspace(t, files)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("LOREMASON_ISSUES_FETCH", "off")
	code, out, errOut := mason("status", "rejected", "task_p1p1p1")
	if code != 0 || !strings.HasPrefix(out, "task_p1p1p1: accepted -> rejected\n") {
		t.Fatalf("exit %d, stderr %q\n%s", code, errOut, out)
	}
	if !strings.Contains(w.Read("task/task_p1p1p1.md"), "status: rejected") {
		t.Error("the task isn't rejected")
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("gh was called")
	}
}

func TestStatusWritesNothingWhenARecordChangesWhileItRuns(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/ini_a1a1a1.md": iniRec("ini_a1a1a1", "one"),
		"task/task_a1a1a1.md":      statusTask("task_a1a1a1", "proposed", "part_of: ini_a1a1a1"),
	})
	edited := w.Read("task/task_a1a1a1.md") + "\nEdited while status ran.\n"
	app := &cli.App{Name: "mason", Commands: []*cli.Command{newStatusCmd(func() { w.Write("task/task_a1a1a1.md", edited) }, nil)}}
	var out, errb bytes.Buffer
	code := app.Run([]string{"status", "accepted", "task_a1a1a1"}, &out, &errb)
	if code != 1 || !strings.Contains(out.String(), "task_a1a1a1: not changed: changed while the command ran") {
		t.Errorf("exit %d, stderr %q\n%s", code, errb.String(), out.String())
	}
	if got := w.Read("task/task_a1a1a1.md"); got != edited {
		t.Errorf("the record was written over:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(w.Root, filepath.FromSlash(page.Path("one")))); !os.IsNotExist(err) {
		t.Errorf("a page was written: %v", err)
	}
}

func TestStatusABadActorIsAnEnvironmentErrorEvenWithNoSession(t *testing.T) {
	newWorkspace(t, map[string]string{"task/task_a1a1a1.md": statusTask("task_a1a1a1", "proposed")})
	t.Setenv("LOREMASON_ACTOR", "a], status: x")
	if code, _, _ := mason("status", "accepted", "task_a1a1a1"); code != 2 {
		t.Errorf("exit %d, want 2", code)
	}
}

func TestStatusIgnoresAnUnrelatedBrokenRecord(t *testing.T) {
	newWorkspace(t, map[string]string{
		"task/task_a1a1a1.md": statusTask("task_a1a1a1", "proposed"),
		"task/task_b2b2b2.md": "---\nid: task_b2b2b2\ntitle: Broken\nstatus: nonsense\ncreated: 2026-11-22\n---\n\nBody.\n",
	})
	code, out, _ := mason("status", "accepted", "task_a1a1a1")
	if code != 0 || !strings.HasPrefix(out, "task_a1a1a1: proposed -> accepted\n") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestStatusRefusesADecisionWhoseQuestionWouldBreak(t *testing.T) {
	w := newWorkspace(t, questionWorkspace(nil))
	w.Edit("decision/dec_a1a1a1.md", "status: accepted", "status: proposed")
	mustMason(t, "sync")
	w.Edit("question/q_a1a1a1.md", "Which engine do we use?", "Which engine do we pick?")
	before := w.Read("decision/dec_a1a1a1.md")
	code, out, _ := mason("status", "accepted", "dec_a1a1a1")
	if code != 1 || !strings.Contains(out, "dec_a1a1a1: not changed: ") || !strings.Contains(out, "graph/question/q_a1a1a1.md") {
		t.Errorf("exit %d\n%s", code, out)
	}
	if w.Read("decision/dec_a1a1a1.md") != before {
		t.Error("the decision changed")
	}
}

func TestStatusNamesTheRecordIDWhenGivenAnAlias(t *testing.T) {
	newWorkspace(t, map[string]string{"task/task_a1a1a1.md": statusTask("task_a1a1a1", "proposed", "aliases: [old-name]")})
	code, out, _ := mason("status", "accepted", "old-name")
	if code != 0 || !strings.HasPrefix(out, "task_a1a1a1 (old-name): proposed -> accepted\n") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestStatusNamesTheRecordIDInTheAlreadyAndNotChangedLines(t *testing.T) {
	newWorkspace(t, map[string]string{
		"task/task_a1a1a1.md": statusTask("task_a1a1a1", "accepted", "aliases: [old-name]"),
		"task/task_b2b2b2.md": statusTask("task_b2b2b2", "proposed", "aliases: [other]"),
	})
	code, out, _ := mason("status", "accepted", "old-name", "task_b2b2b2")
	if code != 0 || !strings.Contains(out, "task_a1a1a1 (old-name): already accepted\n") {
		t.Errorf("already: exit %d\n%s", code, out)
	}
	code, out, _ = mason("status", "held", "other")
	if code != 1 || !strings.Contains(out, "task_b2b2b2 (other): not changed: ") {
		t.Errorf("not changed: exit %d\n%s", code, out)
	}
}
