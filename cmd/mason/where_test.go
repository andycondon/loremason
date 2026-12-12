package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/observe/observetest"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/foreman/issuecache/cachetest"
	"github.com/andycondon/loremason/packs/foreman/tracker"
	"github.com/andycondon/loremason/packs/foreman/tracker/trackertest"
)

// These tests only prove the commands are wired to the index and the pages.
// What the view holds is proved in package index, and the pages in package
// page.

const (
	ini = "ini_a1b2c3"
	qid = "q_a1b2c3"
)

// taskSections are the headings a task in force must have.
const taskSections = "\n## Intent\n\n## Value\n\n## Scope\n\n## Acceptance criteria\n"

func rec(id, title string, lines ...string) string {
	body := "Body.\n"
	if strings.HasPrefix(id, "task_") {
		body += taskSections
	}
	return "---\nid: " + id + "\ntitle: " + title + "\n" + strings.Join(lines, "\n") + "\ncreated: 2026-11-22\n---\n\n" + body
}

// initiativeWorkspace has an initiative with a task in progress, a blocked
// task, a question with a leaning decision, and no pages yet.
func initiativeWorkspace(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"initiative/" + ini + ".md": rec(ini, "Search", "slug: search", "status: active", "purpose: Find things."),
		"task/task_a1a1a1.md":       rec("task_a1a1a1", "Build the index", "status: accepted", "part_of: "+ini, "progress: in_progress"),
		"task/task_b2b2b2.md":       rec("task_b2b2b2", "Ship it", "status: accepted", "part_of: "+ini, "progress: blocked", "blocked_by: [task_a1a1a1]"),
		"question/" + qid + ".md":   rec(qid, "Which engine?", "part_of: "+ini, "question: Which engine do we use?"),
		"decision/dec_c3c3c3.md":    rec("dec_c3c3c3", "Use SQLite", "status: leaning", "part_of: "+ini, "answers: "+qid),
	}
}

func TestWhere(t *testing.T) {
	files := initiativeWorkspace(t)
	files["task/task_c3c3c3.md"] = rec("task_c3c3c3", "Write the docs", "status: proposed", "part_of: "+ini)
	newWorkspace(t, files)
	code, out, errOut := mason("where", "search")
	want := "ini_a1b2c3  initiative  active  Search\n" +
		"\nstage\n  ideation\n    missing  no PRD\n" +
		"\nin progress\n  task_a1a1a1  task  accepted  Build the index\n" +
		"\nnext up\n  task_c3c3c3  task  proposed  Write the docs\n" +
		"\nblocked\n  task_b2b2b2  task  accepted  Ship it\n    waiting on  task_a1a1a1  task  accepted  Build the index\n" +
		"\npromoted\n  none\n" +
		"\nopen questions\n  q_a1b2c3  question  -  Which engine?\n    answer waiting  dec_c3c3c3  decision  leaning  Use SQLite\n" +
		"\nneeds a re-check\n  none\n" +
		"\nnotes\n  Body.\n"
	if code != 0 || errOut != "" || out != want {
		t.Errorf("exit %d, stderr %q, stdout:\n%s\nwant:\n%s", code, errOut, out, want)
	}
}

func TestWherePrintsTheBillOfMaterials(t *testing.T) {
	files := initiativeWorkspace(t)
	files["bom-line/bom_a1a1a1.md"] = rec("bom_a1a1a1", "Level shifter", "status: need", "quantity: 4", "part_of: ["+ini+"]", "serves: []")
	newWorkspace(t, files)
	code, out, errOut := mason("where", "search")
	want := "\nbill of materials\n  bom_a1a1a1  bom_line  need  Level shifter\n"
	if code != 0 || errOut != "" || !strings.Contains(out, want) {
		t.Errorf("exit %d, stderr %q, stdout lacks %q:\n%s", code, errOut, want, out)
	}
}

const issueURL = "https://github.com/o/r/issues/1"

var issueTime = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

// issueFake is a Fake that holds the issue at issueURL, open.
func issueFake(title, body string) *trackertest.Fake {
	f := trackertest.New()
	f.Issues[issueURL] = tracker.Issue{Ref: tracker.Ref{URL: issueURL}, Title: title, Body: body, State: tracker.Open, Updated: issueTime}
	return f
}

// promotedFiles is initiativeWorkspace with a local task and a promoted one.
func promotedFiles(t *testing.T) map[string]string {
	files := initiativeWorkspace(t)
	files["artifact/art_a1a1a1.md"] = rec("art_a1a1a1", "Issue one", "kind: issue", "url: "+issueURL)
	files["task/task_p1p1p1.md"] = "---\nid: task_p1p1p1\ntitle: Promoted one\nstatus: accepted\npart_of: " + ini + "\ntracked_in: [art_a1a1a1]\ncreated: 2026-11-22\n---\n\nSee the issue.\n"
	files["task/task_c3c3c3.md"] = rec("task_c3c3c3", "Write the docs", "status: proposed", "part_of: "+ini)
	return files
}

const promotedLines = "\npromoted\n  task_p1p1p1  task  accepted  Issue title\n    issue  " + issueURL + "  open\n"

func TestWhereListsPromotedTasks(t *testing.T) {
	newWorkspace(t, promotedFiles(t))
	f := issueFake("Issue title", "Body.")
	useTracker(t, f)
	code, out, errOut := mason("where", "search")
	if code != 0 || errOut != ackLine(f) {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, promotedLines) {
		t.Errorf("stdout lacks %q:\n%s", promotedLines, out)
	}
	if want := "\nnext up\n  task_c3c3c3  task  proposed  Write the docs\n"; !strings.Contains(out, want) {
		t.Errorf("stdout lacks %q:\n%s", want, out)
	}
}

func TestWhereFollowsATransfer(t *testing.T) {
	newWorkspace(t, promotedFiles(t))
	const to = "https://github.com/o/r/issues/9"
	f := trackertest.New()
	f.Transfers[issueURL] = to
	f.Issues[to] = tracker.Issue{Ref: tracker.Ref{URL: to}, Title: "Moved", Body: "B", State: tracker.Open, Updated: issueTime}
	useTracker(t, f)
	_, out, _ := mason("where", "search")
	if want := "    issue  " + to + "  open  (moved from " + issueURL + ")\n"; !strings.Contains(out, want) {
		t.Errorf("stdout lacks %q:\n%s", want, out)
	}
}

func TestWhereDropsAClosedIssue(t *testing.T) {
	newWorkspace(t, promotedFiles(t))
	f := issueFake("Issue title", "Body.")
	iss := f.Issues[issueURL]
	iss.State = tracker.Closed
	f.Issues[issueURL] = iss
	useTracker(t, f)
	_, out, _ := mason("where", "search")
	if !strings.Contains(out, "\npromoted\n  none\n") {
		t.Errorf("closed task listed:\n%s", out)
	}
}

func TestWhereNotFoundShowsTheFrozenTitle(t *testing.T) {
	newWorkspace(t, promotedFiles(t))
	useTracker(t, trackertest.New())
	code, out, _ := mason("where", "search")
	if code != 0 || !strings.Contains(out, "Promoted one") || !strings.Contains(out, "couldn't be found or read") {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

func TestWhereUnreachableNeverFetched(t *testing.T) {
	newWorkspace(t, promotedFiles(t))
	f := trackertest.New()
	f.Errs["Updated"] = &tracker.Error{Kind: tracker.Unreachable, Err: errors.New("boom")}
	useTracker(t, f)
	code, out, errOut := mason("where", "search")
	if code != 0 || !strings.Contains(out, "Promoted one") || !strings.Contains(out, "its content couldn't be fetched") || !strings.Contains(errOut, "GitHub couldn't be reached: boom") {
		t.Errorf("exit %d, stderr %q:\n%s", code, errOut, out)
	}
}

func TestWhereNotLoggedInSaysSoOnce(t *testing.T) {
	newWorkspace(t, promotedFiles(t))
	f := trackertest.New()
	f.Errs["Updated"] = &tracker.Error{Kind: tracker.NotLoggedIn}
	useTracker(t, f)
	code, _, errOut := mason("where", "search")
	if code != 0 || strings.Count(errOut, "run `gh auth login`") != 1 {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

func TestWhereFetchingOff(t *testing.T) {
	newWorkspace(t, promotedFiles(t))
	t.Setenv("LOREMASON_ISSUES_FETCH", "off")
	code, out, _ := mason("where", "search")
	if code != 0 || !strings.Contains(out, "fetching is off (LOREMASON_ISSUES_FETCH=off)") {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

func TestWhereRejectsABadFetchSetting(t *testing.T) {
	newWorkspace(t, promotedFiles(t))
	t.Setenv("LOREMASON_ISSUES_FETCH", "maybe")
	code, _, errOut := mason("where", "search")
	if code != 1 || !strings.Contains(errOut, "LOREMASON_ISSUES_FETCH") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

func TestWhereHelpListsRefresh(t *testing.T) {
	if _, out, _ := mason("where", "--help"); !strings.Contains(out, "--refresh") {
		t.Errorf("help:\n%s", out)
	}
}

func TestWhereAcceptsAnID(t *testing.T) {
	newWorkspace(t, initiativeWorkspace(t))
	if code, out, _ := mason("where", ini); code != 0 || !strings.HasPrefix(out, "ini_a1b2c3  initiative") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestWhereEmptySectionsSayNone(t *testing.T) {
	newWorkspace(t, map[string]string{"initiative/" + ini + ".md": rec(ini, "Search", "slug: search", "status: active")})
	_, out, _ := mason("where", "search")
	if strings.Count(out, "  none\n") != 6 {
		t.Errorf("stdout:\n%s", out)
	}
}

func TestWhereLeavesOutEmptyNotes(t *testing.T) {
	newWorkspace(t, map[string]string{"initiative/" + ini + ".md": "---\nid: " + ini + "\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n"})
	_, out, _ := mason("where", "search")
	if strings.Contains(out, "notes") {
		t.Errorf("stdout:\n%s", out)
	}
}

func TestWhereIndentsTheNotes(t *testing.T) {
	newWorkspace(t, map[string]string{"initiative/" + ini + ".md": "---\nid: " + ini + "\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n\nFirst.\n\nSecond.\n"})
	_, out, _ := mason("where", "search")
	if !strings.HasSuffix(out, "\nnotes\n  First.\n\n  Second.\n") {
		t.Errorf("stdout:\n%s", out)
	}
}

func TestWhereUnknownInitiative(t *testing.T) {
	newWorkspace(t, initiativeWorkspace(t))
	code, out, errOut := mason("where", "serch")
	if code != 1 || out != "" || !strings.Contains(errOut, "did you mean `search`?") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if code, _, errOut := mason("where", "task_a1a1a1"); code != 1 || !strings.Contains(errOut, "is a task, not an initiative") {
		t.Errorf("not an initiative: exit %d, stderr %q", code, errOut)
	}
}

func TestWhereAnswersWhenTheGraphHasErrors(t *testing.T) {
	records := initiativeWorkspace(t)
	records["task/task_b2b2b2.md"] = strings.Replace(records["task/task_b2b2b2.md"], "status: accepted", "status: acepted", 1)
	newWorkspace(t, records)
	code, out, errOut := mason("where", "search")
	if code != 0 || !strings.HasPrefix(out, "ini_a1b2c3  initiative") || errOut != "mason: warning: the graph has 1 error; run mason validate\n" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

const (
	pagePath = "initiatives/search/README.md"
	attrPath = "initiatives/.gitattributes"
)

func TestSyncWritesThePageAndAttributes(t *testing.T) {
	w := newWorkspace(t, initiativeWorkspace(t))
	code, out, errOut := mason("sync")
	if code != 0 || errOut != "" || !strings.Contains(out, pagePath+": ") || !strings.Contains(out, attrPath+": ") {
		t.Errorf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	page, err := os.ReadFile(filepath.Join(w.Root, pagePath))
	if err != nil || !strings.HasPrefix(string(page), "# Search\n") || !strings.Contains(string(page), "[Build the index](../../graph/task/task_a1a1a1.md)") {
		t.Errorf("page %q, err %v", page, err)
	}
	attr, err := os.ReadFile(filepath.Join(w.Root, attrPath))
	if err != nil || string(attr) != "search/README.md linguist-generated=true\n" {
		t.Errorf("attributes %q, err %v", attr, err)
	}
	if code, out, _ := mason("sync"); code != 0 || out != "nothing to sync\n" {
		t.Errorf("second sync: exit %d\n%s", code, out)
	}
}

func TestSyncDryRunWritesNoPages(t *testing.T) {
	w := newWorkspace(t, initiativeWorkspace(t))
	code, out, _ := mason("sync", "--dry-run")
	if code != 0 || !strings.Contains(out, pagePath+": would ") || !strings.Contains(out, attrPath+": would ") {
		t.Errorf("exit %d\n%s", code, out)
	}
	for _, p := range []string{pagePath, attrPath} {
		if _, err := os.Stat(filepath.Join(w.Root, p)); err == nil {
			t.Errorf("a dry run wrote %s", p)
		}
	}
}

func TestSyncSkipsAHandWrittenPage(t *testing.T) {
	w := newWorkspace(t, initiativeWorkspace(t))
	mason("sync") // pins the links and writes the attributes, so only the page is left
	path := filepath.Join(w.Root, pagePath)
	if err := os.WriteFile(path, []byte("my notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := mason("sync")
	if code != 1 || !strings.Contains(out, pagePath+": skipped, since it is hand-written") {
		t.Errorf("exit %d\n%s", code, out)
	}
	if strings.Contains(out, "nothing to sync") {
		t.Errorf("said there was nothing to sync, with a page skipped:\n%s", out)
	}
	if got, _ := os.ReadFile(path); string(got) != "my notes\n" {
		t.Errorf("the page was overwritten: %q", got)
	}
}

func TestValidateFailsOnAStalePageUntilSync(t *testing.T) {
	w := newWorkspace(t, initiativeWorkspace(t))
	if code, out, _ := mason("validate"); code != 1 || !strings.Contains(out, pagePath+":1: error: is missing") {
		t.Errorf("before sync: exit %d\n%s", code, out)
	}
	mason("sync")
	if code, out, _ := mason("validate"); code != 0 || out != "5 records: 0 errors, 0 warnings\n" {
		t.Errorf("after sync: exit %d\n%s", code, out)
	}
	w.Edit("task/task_a1a1a1.md", "Build the index", "Build the index, fast")
	code, out, _ := mason("validate")
	if code != 1 || !strings.Contains(out, pagePath+":") || !strings.Contains(out, "is out of date") || !strings.Contains(out, "run `mason sync`") || !strings.HasSuffix(out, "1 error, 0 warnings\n") {
		t.Errorf("stale: exit %d\n%s", code, out)
	}
	mason("sync")
	if code, _, _ := mason("validate"); code != 0 {
		t.Errorf("after the second sync: exit %d", code)
	}
}

func TestWhereAndStaleShowALinkRestingOnAWithdrawnBelief(t *testing.T) {
	newWorkspace(t, map[string]string{
		"initiative/" + ini + ".md": rec(ini, "Search", "slug: search", "status: active"),
		"belief/bel_b1b1b1.md":      rec("bel_b1b1b1", "Gone", "claim: it is so", "status: withdrawn", "asserted_by: agent"),
		"task/task_a1a1a1.md":       rec("task_a1a1a1", "Build", "status: accepted", "part_of: "+ini, "relies_on: [bel_b1b1b1]"),
	})
	want := "rests on bel_b1b1b1, which is withdrawn"
	for _, cmd := range [][]string{{"where", "search"}, {"stale"}} {
		if _, out, _ := mason(cmd...); !strings.Contains(out, want) {
			t.Errorf("%v:\n%s", cmd, out)
		}
	}
	if _, out, _ := mason("reopened"); out != "" {
		t.Errorf("reopened:\n%s", out)
	}
}

// A stale pin from a record that is no longer in force is no concern: neither
// where nor stale lists it, while the same pin from an accepted record is.
func TestWhereAndStaleOmitAStalePinFromARejectedDecision(t *testing.T) {
	pin := `relies_on: [{to: bel_b1b1b1, rev: 1, fp: "fp1:000000000000"}]`
	newWorkspace(t, map[string]string{
		"initiative/" + ini + ".md": rec(ini, "Search", "slug: search", "status: active"),
		"belief/bel_b1b1b1.md":      rec("bel_b1b1b1", "Held", "claim: it is so", "status: held", "asserted_by: agent"),
		"decision/dec_d1d1d1.md":    rec("dec_d1d1d1", "Accepted choice", "status: accepted", "part_of: "+ini, pin),
		"decision/dec_d2d2d2.md":    rec("dec_d2d2d2", "Rejected choice", "status: rejected", "part_of: "+ini, pin),
	})
	for _, cmd := range [][]string{{"where", "search"}, {"stale"}} {
		_, out, _ := mason(cmd...)
		if !strings.Contains(out, "dec_d1d1d1  decision  accepted  Accepted choice  pinned r1 fp1:000000000000  (stale)") {
			t.Errorf("%v lists no stale link from the accepted decision:\n%s", cmd, out)
		}
		if strings.Contains(out, "dec_d2d2d2") {
			t.Errorf("%v lists the rejected decision's stale pin:\n%s", cmd, out)
		}
	}
}

func TestTrackedSection(t *testing.T) {
	sum := func(id, title string) index.Summary { return index.Summary{ID: id, Title: title} }
	v := &index.View{Tracked: []index.Tracked{
		{Task: sum("task_a1a1a1", "Frozen A"), URL: "https://github.com/o/r/issues/1"},
		{Task: sum("task_b2b2b2", "Frozen B"), URL: "https://github.com/o/r/issues/2"},
		{Task: sum("task_c3c3c3", "Frozen C"), URL: "https://github.com/o/r/issues/3"},
	}}
	rep := &observe.Report{Shown: map[string]observe.Shown{
		"task_a1a1a1": {Title: "Closed A", State: "closed", Closed: true},
		"task_b2b2b2": {Title: "Reopened B", State: "open", URL: "https://github.com/o/r/issues/2"},
	}}
	got := trackedSection(v, rep)
	if len(got) != 2 || got[0].Task.ID != "task_b2b2b2" || got[0].Shown.Title != "Reopened B" {
		t.Fatalf("got %+v", got)
	}
	if got[1].Task.ID != "task_c3c3c3" || got[1].Shown.Title != "Frozen C" || got[1].Shown.URL != "https://github.com/o/r/issues/3" {
		t.Errorf("fallback = %+v", got[1])
	}
	if n := len(trackedSection(v, nil)); n != 3 {
		t.Errorf("nil report listed %d, want 3", n)
	}
}

// sectionOf returns the lines of out under heading, up to the blank line that
// ends the section.
func sectionOf(out, heading string) string {
	_, rest, ok := strings.Cut(out, "\n"+heading+"\n")
	if !ok {
		return ""
	}
	sec, _, _ := strings.Cut(rest, "\n\n")
	return sec
}

// waitingFiles is promotedFiles with a done task, a todo task, and the task
// task_w1w1w1, which is part of the initiative with the given progress and
// blockers.
func waitingFiles(t *testing.T, progress string, blockedBy ...string) map[string]string {
	files := promotedFiles(t)
	files["task/task_d1d1d1.md"] = rec("task_d1d1d1", "Done one", "status: accepted", "part_of: "+ini, "progress: done")
	files["task/task_t1t1t1.md"] = rec("task_t1t1t1", "Todo one", "status: accepted", "part_of: "+ini, "progress: todo")
	lines := []string{"status: accepted", "part_of: " + ini, "progress: " + progress}
	if len(blockedBy) > 0 {
		lines = append(lines, "blocked_by: ["+strings.Join(blockedBy, ", ")+"]")
	}
	files["task/task_w1w1w1.md"] = rec("task_w1w1w1", "Waits", lines...)
	return files
}

// judgedLine finds the line "    <label>  <id>  ..." in sec and returns it with
// the notice line under it, "" when there is none.
func judgedLine(t *testing.T, sec, label, id string) (line, notice string) {
	t.Helper()
	lines := strings.Split(sec, "\n")
	prefix := "    " + label + "  " + id + "  "
	for i, l := range lines {
		if strings.HasPrefix(l, prefix) {
			if i+1 < len(lines) && strings.HasPrefix(lines[i+1], "      ") {
				notice = strings.TrimPrefix(lines[i+1], "      ")
			}
			return l, notice
		}
	}
	t.Errorf("no %q line for %s in:\n%s", label, id, sec)
	return "", ""
}

// wantJudged checks that sec has the line for id under label, ending in suffix,
// with notice under it.
func wantJudged(t *testing.T, sec, label, id, suffix, notice string) {
	t.Helper()
	line, got := judgedLine(t, sec, label, id)
	if line == "" {
		return
	}
	if !strings.HasSuffix(line, suffix) {
		t.Errorf("line %q doesn't end %q", line, suffix)
	}
	if got != notice {
		t.Errorf("notice under %q = %q, want %q", line, got, notice)
	}
}

func TestWhereReleasesATaskWhoseBlockerIsDone(t *testing.T) {
	for _, progress := range []string{"todo", "blocked"} {
		t.Run(progress, func(t *testing.T) {
			w := newWorkspace(t, waitingFiles(t, progress, "task_d1d1d1"))
			useTracker(t, issueFake("Issue title", "Body."))
			before := w.Read("task/task_w1w1w1.md")
			_, out, _ := mason("where", "search")
			next := sectionOf(out, "next up")
			if !strings.Contains(next, "  task_w1w1w1  ") {
				t.Errorf("not under next up:\n%s", out)
			}
			wantJudged(t, next, "released by", "task_d1d1d1", "", "")
			if strings.Contains(sectionOf(out, "blocked"), "task_w1w1w1") {
				t.Errorf("still under blocked:\n%s", out)
			}
			if _, show, _ := mason("show", "task_w1w1w1"); !strings.Contains(show, "task_d1d1d1") {
				t.Errorf("show lacks the blocked_by link:\n%s", show)
			}
			if after := w.Read("task/task_w1w1w1.md"); after != before {
				t.Errorf("the task file changed:\n%s", after)
			}
		})
	}
}

func TestWhereBlocksATaskWhoseBlockerIsNotDone(t *testing.T) {
	for _, progress := range []string{"todo", "blocked"} {
		t.Run(progress, func(t *testing.T) {
			newWorkspace(t, waitingFiles(t, progress, "task_t1t1t1"))
			useTracker(t, issueFake("Issue title", "Body."))
			_, out, _ := mason("where", "search")
			if strings.Contains(sectionOf(out, "next up"), "task_w1w1w1") {
				t.Errorf("under next up:\n%s", out)
			}
			blocked := sectionOf(out, "blocked")
			if !strings.Contains(blocked, "  task_w1w1w1  ") {
				t.Errorf("not under blocked:\n%s", out)
			}
			wantJudged(t, blocked, "waiting on", "task_t1t1t1", "", "")
		})
	}
}

func TestWhereWaitsForEveryBlocker(t *testing.T) {
	w := newWorkspace(t, waitingFiles(t, "todo", "task_d1d1d1", "task_t1t1t1"))
	useTracker(t, issueFake("Issue title", "Body."))
	_, out, _ := mason("where", "search")
	blocked := sectionOf(out, "blocked")
	if !strings.Contains(blocked, "  task_w1w1w1  ") || strings.Contains(blocked, "waiting on  task_d1d1d1") {
		t.Errorf("blocked section:\n%s", blocked)
	}
	wantJudged(t, blocked, "waiting on", "task_t1t1t1", "", "")
	w.Edit("task/task_t1t1t1.md", "progress: todo", "progress: done")
	_, out, _ = mason("where", "search")
	next := sectionOf(out, "next up")
	if !strings.Contains(next, "  task_w1w1w1  ") {
		t.Fatalf("not under next up:\n%s", out)
	}
	wantJudged(t, next, "released by", "task_d1d1d1", "", "")
	wantJudged(t, next, "released by", "task_t1t1t1", "", "")
	_, show, _ := mason("show", "task_w1w1w1")
	if !strings.Contains(show, "task_d1d1d1") || !strings.Contains(show, "task_t1t1t1") {
		t.Errorf("show lacks a link:\n%s", show)
	}
}

func TestWhereKeepsATaskInProgressWhateverItsBlockers(t *testing.T) {
	newWorkspace(t, waitingFiles(t, "in_progress", "task_t1t1t1"))
	useTracker(t, issueFake("Issue title", "Body."))
	_, out, _ := mason("where", "search")
	if !strings.Contains(sectionOf(out, "in progress"), "  task_w1w1w1  ") {
		t.Errorf("not under in progress:\n%s", out)
	}
	if strings.Contains(out, "waiting on  task_t1t1t1") || strings.Contains(sectionOf(out, "next up"), "task_w1w1w1") || strings.Contains(sectionOf(out, "blocked"), "task_w1w1w1") {
		t.Errorf("listed elsewhere:\n%s", out)
	}
}

func TestWhereKeepsABlockedTaskThatNamesNoBlocker(t *testing.T) {
	newWorkspace(t, waitingFiles(t, "blocked"))
	useTracker(t, issueFake("Issue title", "Body."))
	_, out, _ := mason("where", "search")
	blocked := sectionOf(out, "blocked")
	if !strings.Contains(blocked, "  task_w1w1w1  ") {
		t.Errorf("not under blocked:\n%s", blocked)
	}
	// task_w1w1w1 sorts after task_b2b2b2, so it is the last task listed:
	// nothing may follow its line.
	if !strings.HasSuffix(blocked, "  task_w1w1w1  task  accepted  Waits") {
		t.Errorf("the task has lines under it:\n%s", blocked)
	}
	if strings.Contains(sectionOf(out, "next up"), "task_w1w1w1") {
		t.Errorf("under next up:\n%s", out)
	}
}

func TestWhereNeverReleasesOnABlockerNoLongerInForce(t *testing.T) {
	for _, status := range []string{"rejected", "superseded"} {
		t.Run(status, func(t *testing.T) {
			files := waitingFiles(t, "todo", "task_d1d1d1")
			files["task/task_d1d1d1.md"] = strings.Replace(files["task/task_d1d1d1.md"], "status: accepted", "status: "+status, 1)
			newWorkspace(t, files)
			useTracker(t, issueFake("Issue title", "Body."))
			_, out, _ := mason("where", "search")
			blocked := sectionOf(out, "blocked")
			if !strings.Contains(blocked, "  task_w1w1w1  ") {
				t.Errorf("not under blocked:\n%s", out)
			}
			line, _ := judgedLine(t, blocked, "waiting on", "task_d1d1d1")
			if !strings.Contains(line, "  "+status+"  ") {
				t.Errorf("line %q lacks the status %q", line, status)
			}
			wantJudged(t, blocked, "waiting on", "task_d1d1d1", "  (no longer in force, so it never releases this task)", "")
		})
	}
}

func TestWhereNeverReleasesOnABlockerWithNoProgress(t *testing.T) {
	files := waitingFiles(t, "todo", "dec_c3c3c3")
	newWorkspace(t, files)
	useTracker(t, issueFake("Issue title", "Body."))
	_, out, _ := mason("where", "search")
	blocked := sectionOf(out, "blocked")
	if !strings.Contains(blocked, "  task_w1w1w1  ") {
		t.Errorf("not under blocked:\n%s", out)
	}
	wantJudged(t, blocked, "waiting on", "dec_c3c3c3", "(a decision has no progress, so it never releases this task)", "")
}

func closedIssueFake() *trackertest.Fake {
	f := issueFake("Issue title", "Body.")
	iss := f.Issues[issueURL]
	iss.State = tracker.Closed
	f.Issues[issueURL] = iss
	return f
}

func TestWhereReleasesATaskWhosePromotedBlockersIssueIsClosed(t *testing.T) {
	newWorkspace(t, waitingFiles(t, "blocked", "task_p1p1p1"))
	useTracker(t, closedIssueFake())
	_, out, _ := mason("where", "search")
	next := sectionOf(out, "next up")
	if !strings.Contains(next, "  task_w1w1w1  ") {
		t.Fatalf("not under next up:\n%s", out)
	}
	wantJudged(t, next, "released by", "task_p1p1p1", "(promoted, issue closed)", "")
	if _, show, _ := mason("show", "task_w1w1w1"); !strings.Contains(show, "task_p1p1p1") {
		t.Errorf("show lacks the link:\n%s", show)
	}
}

func TestWhereReleasesOnAMovedClosedIssue(t *testing.T) {
	newWorkspace(t, waitingFiles(t, "blocked", "task_p1p1p1"))
	const to = "https://github.com/o/r/issues/9"
	f := trackertest.New()
	f.Transfers[issueURL] = to
	f.Issues[to] = tracker.Issue{Ref: tracker.Ref{URL: to}, Title: "Moved", Body: "B", State: tracker.Closed, Updated: issueTime}
	useTracker(t, f)
	_, out, _ := mason("where", "search")
	next := sectionOf(out, "next up")
	if !strings.Contains(next, "  task_w1w1w1  ") {
		t.Fatalf("not under next up:\n%s", out)
	}
	wantJudged(t, next, "released by", "task_p1p1p1", "(promoted, issue closed)", "")
}

// unreachedFake is a Fake whose calls fail with kind.
func unreachedFake(kind tracker.ErrorKind) *trackertest.Fake {
	f := trackertest.New()
	f.Errs["Updated"] = &tracker.Error{Kind: kind}
	return f
}

func TestWhereReleasesOnACachedClosedCopy(t *testing.T) {
	cases := []struct {
		name   string
		fake   *trackertest.Fake
		off    bool
		notice string
	}{
		{"not reached", unreachedFake(tracker.NotReached), false, "shown from the copy fetched 3h ago; GitHub couldn't be reached in time (5s)"},
		{"not logged in", unreachedFake(tracker.NotLoggedIn), false, "shown from the copy fetched 3h ago; gh isn't logged in"},
		{"rate limited", unreachedFake(tracker.RateLimited), false, "shown from the copy fetched 3h ago; GitHub's rate limit was reached"},
		{"off", nil, true, "not fetched: fetching is off (LOREMASON_ISSUES_FETCH=off); shown from the copy fetched 3h ago"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorkspace(t, waitingFiles(t, "blocked", "task_p1p1p1"))
			if c.off {
				t.Setenv("LOREMASON_ISSUES_FETCH", "off")
			} else {
				useTracker(t, c.fake)
			}
			cachetest.Issue(t, w, issueURL, "Cached title", "Cached body.", cachetest.CheckedAt(time.Now().Add(-3*time.Hour)), cachetest.State(tracker.Closed))
			_, out, _ := mason("where", "search")
			next := sectionOf(out, "next up")
			if !strings.Contains(next, "  task_w1w1w1  ") {
				t.Fatalf("not under next up:\n%s", out)
			}
			wantJudged(t, next, "released by", "task_p1p1p1", "(promoted, issue closed)", c.notice)
		})
	}
}

func TestWhereKeepsATaskBlockedOnAnIssueNotKnownClosed(t *testing.T) {
	const fromTitle = "; shown with the title it was promoted with"
	cases := []struct {
		name   string
		fake   *trackertest.Fake
		off    bool
		url    string
		suffix string
		notice string
	}{
		{"open", issueFake("Issue title", "Body."), false, "", "(promoted, issue open)", ""},
		{"not reached", unreachedFake(tracker.NotReached), false, "", "(promoted, its issue state isn't known)", "its content couldn't be fetched (GitHub couldn't be reached in time (5s))" + fromTitle},
		{"not logged in", unreachedFake(tracker.NotLoggedIn), false, "", "(promoted, its issue state isn't known)", "its content couldn't be fetched (gh isn't logged in)" + fromTitle},
		{"rate limited", unreachedFake(tracker.RateLimited), false, "", "(promoted, its issue state isn't known)", "its content couldn't be fetched (GitHub's rate limit was reached)" + fromTitle},
		{"off", nil, true, "", "(promoted, its issue state isn't known)", "not fetched: fetching is off (LOREMASON_ISSUES_FETCH=off)" + fromTitle},
		{"deleted", trackertest.New(), false, "", "(promoted, its issue couldn't be found)", "the issue couldn't be found or read (checked just now)"},
		{"not an issue address", trackertest.New(), false, "https://example.com/x", "(promoted, its issue state isn't known)", "its issue link isn't an issue address, so it wasn't fetched"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := waitingFiles(t, "todo", "task_p1p1p1")
			if c.url != "" {
				files["artifact/art_a1a1a1.md"] = strings.Replace(files["artifact/art_a1a1a1.md"], "url: "+issueURL, "url: "+c.url, 1)
			}
			newWorkspace(t, files)
			if c.off {
				t.Setenv("LOREMASON_ISSUES_FETCH", "off")
			} else {
				useTracker(t, c.fake)
			}
			_, out, _ := mason("where", "search")
			if strings.Contains(sectionOf(out, "next up"), "task_w1w1w1") {
				t.Errorf("under next up:\n%s", out)
			}
			blocked := sectionOf(out, "blocked")
			if !strings.Contains(blocked, "  task_w1w1w1  ") {
				t.Fatalf("not under blocked:\n%s", out)
			}
			wantJudged(t, blocked, "waiting on", "task_p1p1p1", c.suffix, c.notice)
		})
	}
}

func TestOtherViewsKeepTheRecordedProgress(t *testing.T) {
	w := newWorkspace(t, waitingFiles(t, "todo", "task_t1t1t1"))
	useTracker(t, issueFake("Issue title", "Body."))
	if code, out, _ := mason("sync"); code != 0 {
		t.Fatalf("sync: exit %d\n%s", code, out)
	}
	pageBytes, err := os.ReadFile(filepath.Join(w.Root, pagePath))
	if err != nil {
		t.Fatal(err)
	}
	page := string(pageBytes)
	line := ""
	for _, l := range strings.Split(page, "\n") {
		if strings.Contains(l, "task_w1w1w1") {
			line = l
		}
	}
	if line == "" || !strings.Contains(line, "todo") {
		t.Errorf("the page doesn't list the task as todo (%q):\n%s", line, page)
	}
	_, out, _ := mason("where", "search")
	if !strings.Contains(sectionOf(out, "blocked"), "  task_w1w1w1  ") {
		t.Errorf("not under blocked:\n%s", out)
	}
}

const url2 = "https://github.com/o/r/issues/2"

// elsewhereFiles is waitingFiles where task_w1w1w1 waits on task_q1q1q1, a
// promoted task that is part of another initiative.
func elsewhereFiles(t *testing.T) map[string]string {
	files := waitingFiles(t, "todo", "task_q1q1q1")
	files["initiative/ini_d4e5f6.md"] = rec("ini_d4e5f6", "Other", "slug: other", "status: active")
	files["artifact/art_a2a2a2.md"] = rec("art_a2a2a2", "Issue two", "kind: issue", "url: "+url2)
	files["task/task_q1q1q1.md"] = "---\nid: task_q1q1q1\ntitle: Promoted two\nstatus: accepted\npart_of: ini_d4e5f6\ntracked_in: [art_a2a2a2]\ncreated: 2026-11-22\n---\n\nSee the issue.\n"
	return files
}

func TestWhereJudgesABlockerElsewhereOnItsHeldCopy(t *testing.T) {
	const heldNotice = "shown from the copy fetched 3h ago"
	check := func(t *testing.T, out string) {
		t.Helper()
		next := sectionOf(out, "next up")
		if !strings.Contains(next, "  task_w1w1w1  ") {
			t.Fatalf("not under next up:\n%s", out)
		}
		wantJudged(t, next, "released by", "task_q1q1q1", "(promoted, issue closed)", heldNotice+"; not refreshed: it belongs to ini_d4e5f6 (other)")
	}
	t.Run("stand-in", func(t *testing.T) {
		newWorkspace(t, elsewhereFiles(t))
		old := newTracker
		newTracker = func() tracker.Tracker {
			t.Error("the tracker was asked")
			return trackertest.NewStrict(t)
		}
		t.Cleanup(func() { newTracker = old })
		f := observetest.New()
		f.Set(url2, "Held title", "Body.", "closed")
		f.SetHeldNotice(url2, heldNotice)
		useProvider(t, f)
		code, out, errOut := mason("where", "search")
		if code != 0 {
			t.Fatalf("where: %d %s", code, errOut)
		}
		check(t, out)
		for _, id := range f.Refreshed() {
			if id == "task_q1q1q1" {
				t.Errorf("Refreshed = %v", f.Refreshed())
			}
		}
	})
	t.Run("real provider", func(t *testing.T) {
		w := newWorkspace(t, elsewhereFiles(t))
		cachetest.Issue(t, w, url2, "Cached title", "Cached body.", cachetest.CheckedAt(time.Now().Add(-3*time.Hour)), cachetest.State(tracker.Closed))
		f := issueFake("Issue title", "Body.")
		useTracker(t, f)
		code, out, errOut := mason("where", "search", "--refresh")
		if code != 0 {
			t.Fatalf("where: %d %s", code, errOut)
		}
		check(t, out)
		for _, c := range f.Calls {
			for _, r := range c.Refs {
				if r == url2 {
					t.Errorf("the tracker was asked about %s: %+v", url2, c)
				}
			}
		}
	})
}

func TestWhereKeepsATaskBlockedOnAnUnknownBlockerElsewhere(t *testing.T) {
	newWorkspace(t, elsewhereFiles(t))
	f := observetest.New()
	useProvider(t, f)
	_, out, _ := mason("where", "search")
	if strings.Contains(sectionOf(out, "next up"), "task_w1w1w1") {
		t.Errorf("under next up:\n%s", out)
	}
	blocked := sectionOf(out, "blocked")
	if !strings.Contains(blocked, "  task_w1w1w1  ") {
		t.Fatalf("not under blocked:\n%s", out)
	}
	wantJudged(t, blocked, "waiting on", "task_q1q1q1", "(promoted, its issue state isn't known)", "not refreshed: it belongs to ini_d4e5f6 (other)")
	for _, id := range f.Refreshed() {
		if id == "task_q1q1q1" {
			t.Errorf("Refreshed = %v", f.Refreshed())
		}
	}
}

func TestWhereReleasesWithAStandInProvider(t *testing.T) {
	newWorkspace(t, waitingFiles(t, "blocked", "task_p1p1p1"))
	old := newTracker
	newTracker = func() tracker.Tracker {
		t.Error("the tracker was asked")
		return trackertest.NewStrict(t)
	}
	t.Cleanup(func() { newTracker = old })
	f := observetest.New()
	f.Set(issueURL, "Stand-in title", "Body.", "closed")
	useProvider(t, f)
	code, out, errOut := mason("where", "search")
	if code != 0 {
		t.Fatalf("where: %d %s", code, errOut)
	}
	next := sectionOf(out, "next up")
	if !strings.Contains(next, "    released by  task_p1p1p1  ") {
		t.Errorf("next up lacks the released-by line:\n%s", out)
	}
	if strings.Contains(sectionOf(out, "blocked"), "task_w1w1w1") {
		t.Errorf("under blocked:\n%s", out)
	}
}

func TestBlockerNote(t *testing.T) {
	ini := func(id, slug string) index.Initiative {
		return index.Initiative{Summary: index.Summary{ID: id}, Slug: slug}
	}
	other := []index.Initiative{ini("ini_d4e5f6", "other")}
	cases := []struct {
		name           string
		shown          *observe.Shown
		inis           []index.Initiative
		suffix, notice string
	}{
		{"nothing shown", nil, other, "(promoted, its issue state isn't known)", "not refreshed: it belongs to ini_d4e5f6 (other)"},
		{"empty shown", &observe.Shown{}, other, "(promoted, its issue state isn't known)", "not refreshed: it belongs to ini_d4e5f6 (other)"},
		{"state only", &observe.Shown{State: "open"}, other, "(promoted, issue open)", "not refreshed: it belongs to ini_d4e5f6 (other)"},
		{"state and notice", &observe.Shown{State: "closed", Notice: "n"}, other, "(promoted, issue closed)", "n; not refreshed: it belongs to ini_d4e5f6 (other)"},
		{"notice only", &observe.Shown{Notice: "n"}, other, "(promoted, its issue state isn't known)", "n; not refreshed: it belongs to ini_d4e5f6 (other)"},
		{"no initiatives", nil, nil, "(promoted, its issue state isn't known)", "not refreshed: it isn't part of this initiative"},
		{"no initiatives, state", &observe.Shown{State: "closed"}, nil, "(promoted, issue closed)", "not refreshed: it isn't part of this initiative"},
		{"no slug", nil, []index.Initiative{ini("ini_d4e5f6", "")}, "(promoted, its issue state isn't known)", "not refreshed: it belongs to ini_d4e5f6"},
		{"several", &observe.Shown{State: "open"}, []index.Initiative{ini("ini_d4e5f6", "other"), ini("ini_g7h8i9", "")}, "(promoted, issue open)", "not refreshed: it belongs to ini_d4e5f6 (other), ini_g7h8i9"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			j := index.Judgement{Blocker: index.Blocker{Work: graph.WorkTracked, Initiatives: c.inis}, Shown: c.shown}
			suffix, notice := blockerNote(j)
			if suffix != c.suffix || notice != c.notice {
				t.Errorf("blockerNote = %q, %q; want %q, %q", suffix, notice, c.suffix, c.notice)
			}
		})
	}
}

func TestTrackedSuffix(t *testing.T) {
	cases := []struct {
		name  string
		shown *observe.Shown
		want  string
	}{
		{"nil", nil, "(promoted, its issue state isn't known)"},
		{"empty", &observe.Shown{}, "(promoted, its issue state isn't known)"},
		{"notice only", &observe.Shown{Notice: "n"}, "(promoted, its issue state isn't known)"},
		{"open", &observe.Shown{State: "open"}, "(promoted, issue open)"},
		{"closed with a notice", &observe.Shown{State: "closed", Notice: "n"}, "(promoted, issue closed)"},
		{"not found", &observe.Shown{NotFound: true}, "(promoted, its issue couldn't be found)"},
		{"not found with a notice", &observe.Shown{NotFound: true, Notice: "n"}, "(promoted, its issue couldn't be found)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := trackedSuffix(c.shown); got != c.want {
				t.Errorf("trackedSuffix = %q, want %q", got, c.want)
			}
		})
	}
}

func TestWhereShowsAPendingIssueChange(t *testing.T) {
	const line = "    its issue changed since it was last acknowledged; acknowledge it with mason rehash art_a1a1a1\n"
	for _, c := range []struct {
		name  string
		acked tracker.Issue
		want  bool
	}{
		{"changed", tracker.Issue{Title: "Issue title", Body: "Before."}, true},
		{"unchanged", tracker.Issue{Title: "Issue title", Body: "Body."}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := promotedFiles(t)
			files["artifact/art_a1a1a1.md"] = rec("art_a1a1a1", "Issue one", "kind: issue", "url: "+issueURL, "acked_fp: \""+c.acked.Fingerprint().String()+"\"")
			newWorkspace(t, files)
			useTracker(t, issueFake("Issue title", "Body."))
			mason("sync")
			_, out, _ := mason("where", "search")
			if got := strings.Contains(out, line); got != c.want {
				t.Errorf("line shown = %v, want %v:\n%s", got, c.want, out)
			}
		})
	}
}

// specFiles is a workspace whose stage has every exit met.
func specFiles() map[string]string {
	return map[string]string{
		"initiative/" + ini + ".md": rec(ini, "Search", "slug: search", "status: active", "purpose: Find things."),
		"prd/prd_b2b2b2.md":         specPRD("prd_b2b2b2", "Search", "accepted"),
		"requirement/req_c3c3c3.md": rec("req_c3c3c3", "Results in a second", "statement: Results in a second", "status: accepted", "part_of: [prd_b2b2b2]"),
		"task/task_a1a1a1.md":       rec("task_a1a1a1", "Build the index", "status: accepted", "part_of: "+ini, "progress: done", "implements: [req_c3c3c3]"),
	}
}

func specReq(id, title, status, partOf string) string {
	return rec(id, title, "statement: "+title, "status: "+status, "part_of: ["+partOf+"]")
}

// specPRD is a PRD with its list of requirements as sync writes it, naming
// req_c3c3c3, the requirement specFiles puts under prd_b2b2b2.
func specPRD(id, title, status string) string {
	return rec(id, title, "status: "+status, "part_of: "+ini) + "\n" + testws.ListSection("prd", "- req_c3c3c3: Results in a second")
}

func specTask(id, title, progress, implements string) string {
	return rec(id, title, "status: accepted", "part_of: "+ini, "progress: "+progress, "implements: ["+implements+"]")
}

// specTracked adds a task that was promoted to the tracker, implementing req_c3c3c3.
func specTracked(files map[string]string) map[string]string {
	files["artifact/art_a1a1a1.md"] = rec("art_a1a1a1", "Issue one", "kind: issue", "url: "+issueURL)
	files["task/task_p1p1p1.md"] = "---\nid: task_p1p1p1\ntitle: Promoted one\nstatus: accepted\npart_of: " + ini + "\nimplements: [req_c3c3c3]\ntracked_in: [art_a1a1a1]\ncreated: 2026-11-22\n---\n\nSee the issue.\n"
	return files
}

// specWith returns specFiles with edit applied.
func specWith(edit func(f map[string]string)) func() map[string]string {
	return func() map[string]string {
		f := specFiles()
		edit(f)
		return f
	}
}

const (
	pathPRD  = "prd/prd_b2b2b2.md"
	pathPRD2 = "prd/prd_b3b3b3.md"
	pathReq  = "requirement/req_c3c3c3.md"
	pathReq2 = "requirement/req_c4c4c4.md"
	pathTask = "task/task_a1a1a1.md"
)

func specSection(t *testing.T, args ...string) string {
	t.Helper()
	code, out, errOut := mason(args...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	return sectionOf(out, "stage")
}

func TestWhereShowsTheSpecStage(t *testing.T) {
	const (
		prdLine = "prd_b2b2b2  prd  "
		c3      = "    missing  req_c3c3c3  requirement  accepted  Results in a second  (no task implements it)"
		d4      = "    missing  task_d4d4d4  task  accepted  Tidy the parser  (implements no requirement)"
	)
	cases := []struct {
		name  string
		files func() map[string]string
		want  string
	}{
		{"no PRD", func() map[string]string {
			return map[string]string{"initiative/" + ini + ".md": specFiles()["initiative/"+ini+".md"]}
		}, "  ideation\n    missing  no PRD"},
		{"proposed PRD with requirements", specWith(func(f map[string]string) {
			delete(f, pathTask)
			f[pathPRD] = specPRD("prd_b2b2b2", "Search", "proposed")
			f[pathReq] = specReq("req_c3c3c3", "Results in a second", "proposed", "prd_b2b2b2")
			f[pathReq2] = specReq("req_c4c4c4", "Ranks by date", "proposed", "prd_b2b2b2")
		}), "  PRD\n    missing  " + prdLine + "proposed  Search  (not yet accepted)"},
		{"accepted PRD, no requirements", specWith(func(f map[string]string) {
			delete(f, pathReq)
			delete(f, pathTask)
		}), "  PRD\n    missing  " + prdLine + "accepted  Search  (no requirements)"},
		{"proposed PRD, no requirements", specWith(func(f map[string]string) {
			delete(f, pathReq)
			delete(f, pathTask)
			f[pathPRD] = specPRD("prd_b2b2b2", "Search", "proposed")
		}), "  PRD\n    missing  " + prdLine + "proposed  Search  (not yet accepted)\n    missing  " + prdLine + "proposed  Search  (no requirements)"},
		{"accepted PRD, requirements, no tasks", specWith(func(f map[string]string) { delete(f, pathTask) }), "  tasks\n" + c3},
		{"requirement with no task", specWith(func(f map[string]string) {
			f[pathReq2] = specReq("req_c4c4c4", "Ranks by date", "accepted", "prd_b2b2b2")
		}), "  tasks\n    missing  req_c4c4c4  requirement  accepted  Ranks by date  (no task implements it)"},
		{"task implements nothing", specWith(func(f map[string]string) {
			f["task/task_d4d4d4.md"] = specTask("task_d4d4d4", "Tidy the parser", "todo", "")
		}), "  tasks\n" + d4},
		{"a done task that implements nothing", specWith(func(f map[string]string) {
			f["task/task_d4d4d4.md"] = specTask("task_d4d4d4", "Tidy the parser", "done", "")
		}), "  every stage met"},
		{"a task not done", specWith(func(f map[string]string) {
			f[pathTask] = specTask("task_a1a1a1", "Build the index", "in_progress", "req_c3c3c3")
		}), "  building\n    missing  1 task not done (1 in progress)\n    missing  task_a1a1a1  task  accepted  Build the index"},
		{"every exit met", specFiles, "  every stage met"},
		{"rejected and superseded requirements", specWith(func(f map[string]string) {
			f["requirement/req_c5c5c5.md"] = specReq("req_c5c5c5", "Rejected one", "rejected", "prd_b2b2b2")
			f["requirement/req_c6c6c6.md"] = specReq("req_c6c6c6", "Superseded one", "superseded", "prd_b2b2b2")
		}), "  every stage met"},
		{"only PRD superseded", specWith(func(f map[string]string) {
			f[pathPRD] = specPRD("prd_b2b2b2", "Search", "superseded")
		}), "  ideation\n    missing  no PRD"},
		{"requirement on the initiative", specWith(func(f map[string]string) {
			f[pathReq2] = specReq("req_c4c4c4", "Ranks by date", "proposed", ini)
		}), "  every stage met"},
		{"requirements, no PRD", specWith(func(f map[string]string) {
			delete(f, pathPRD)
			delete(f, pathTask)
			f[pathReq] = specReq("req_c3c3c3", "Results in a second", "accepted", ini)
		}), "  ideation\n    missing  no PRD"},
		{"accepted and proposed PRD", specWith(func(f map[string]string) {
			f[pathPRD2] = specPRD("prd_b3b3b3", "Filters", "proposed")
			f[pathReq2] = specReq("req_c4c4c4", "Ranks by date", "proposed", "prd_b3b3b3")
		}), "  PRD\n    missing  prd_b3b3b3  prd  proposed  Filters  (not yet accepted)"},
		{"two accepted PRDs, no tasks", specWith(func(f map[string]string) {
			delete(f, pathTask)
			f[pathPRD2] = specPRD("prd_b3b3b3", "Filters", "accepted")
			f[pathReq2] = specReq("req_c4c4c4", "Ranks by date", "accepted", "prd_b3b3b3")
		}), "  tasks\n" + c3 + "\n    missing  req_c4c4c4  requirement  accepted  Ranks by date  (no task implements it)"},
		{"superseded PRD with a requirement", specWith(func(f map[string]string) {
			f[pathPRD2] = specPRD("prd_b3b3b3", "Filters", "superseded")
			f[pathReq2] = specReq("req_c4c4c4", "Ranks by date", "proposed", "prd_b3b3b3")
		}), "  every stage met"},
		{"superseded-only link implements nothing", specWith(func(f map[string]string) {
			f["requirement/req_c6c6c6.md"] = specReq("req_c6c6c6", "Superseded one", "superseded", "prd_b2b2b2")
			f["task/task_d4d4d4.md"] = specTask("task_d4d4d4", "Tidy the parser", "todo", "req_c6c6c6")
		}), "  tasks\n" + d4},
		{"a link only to a requirement on the initiative implements nothing", specWith(func(f map[string]string) {
			f[pathReq2] = specReq("req_c4c4c4", "Ranks by date", "proposed", ini)
			f["task/task_d4d4d4.md"] = specTask("task_d4d4d4", "Tidy the parser", "todo", "req_c4c4c4")
		}), "  tasks\n" + d4},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			newWorkspace(t, c.files())
			if got := specSection(t, "where", "search"); got != c.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, c.want)
			}
		})
	}
}

// TestWhereNeverListsATechSpec runs where at each of the four stages, and at
// every stage met, with no tech spec or design doc in the workspace.
func TestWhereNeverListsATechSpec(t *testing.T) {
	for _, c := range []struct {
		stage string
		files func() map[string]string
	}{
		{"ideation", func() map[string]string {
			return map[string]string{"initiative/" + ini + ".md": specFiles()["initiative/"+ini+".md"]}
		}},
		{"PRD", specWith(func(f map[string]string) { f[pathPRD] = specPRD("prd_b2b2b2", "Search", "proposed") })},
		{"tasks", specWith(func(f map[string]string) { delete(f, pathTask) })},
		{"building", specWith(func(f map[string]string) {
			f[pathTask] = specTask("task_a1a1a1", "Build the index", "todo", "req_c3c3c3")
		})},
		{"every stage met", specFiles},
	} {
		t.Run(c.stage, func(t *testing.T) {
			newWorkspace(t, c.files())
			code, out, errOut := mason("where", "search")
			if code != 0 {
				t.Fatalf("exit %d: %s", code, errOut)
			}
			if got := sectionOf(out, "stage"); !strings.HasPrefix(got, "  "+c.stage+"\n") && got != "  "+c.stage {
				t.Errorf("stage section:\n%s\nwant the stage %s", got, c.stage)
			}
			low := strings.ToLower(out)
			for _, word := range []string{"tech spec", "design"} {
				if strings.Contains(low, word) {
					t.Errorf("output names %q:\n%s", word, out)
				}
			}
		})
	}
}

func TestWhereStagePrintsBeforeInProgress(t *testing.T) {
	newWorkspace(t, initiativeWorkspace(t))
	_, out, _ := mason("where", "search")
	want := "ini_a1b2c3  initiative  active  Search\n\nstage\n  ideation\n    missing  no PRD\n\nin progress\n"
	if !strings.HasPrefix(out, want) {
		t.Errorf("got:\n%s\nwant prefix:\n%s", out, want)
	}
}

// stageCase is a run of where over specTracked files.
type stageCase struct {
	name  string
	fake  *trackertest.Fake
	cache func(*testing.T, *testws.Workspace)
	want  string
}

func closedCopy3h(t *testing.T, w *testws.Workspace) {
	cachetest.Issue(t, w, issueURL, "Cached title", "Cached body.", cachetest.CheckedAt(time.Now().Add(-3*time.Hour)), cachetest.State(tracker.Closed))
}

func TestWhereStageReadsAPromotedTasksIssueState(t *testing.T) {
	const tail = "    missing  1 task not done\n    missing  task_p1p1p1  task  accepted  Promoted one  "
	const unknown = "(promoted, its issue state isn't known)\n      its content couldn't be fetched ("
	const from = "); shown with the title it was promoted with"
	cases := []stageCase{
		{"closed in the cached copy, not reached", unreachedFake(tracker.NotReached), closedCopy3h,
			"  every stage met\n    rests on  task_p1p1p1  task  accepted  Promoted one  (promoted, issue closed)\n      shown from the copy fetched 3h ago; GitHub couldn't be reached in time (5s)"},
		{"never fetched, not reached", unreachedFake(tracker.NotReached), nil,
			"  building\n" + tail + unknown + "GitHub couldn't be reached in time (5s)" + from},
		{"not logged in, nothing cached", unreachedFake(tracker.NotLoggedIn), nil,
			"  building\n" + tail + unknown + "gh isn't logged in" + from},
		{"deleted", trackertest.New(), nil,
			"  building\n" + tail + "(promoted, its issue couldn't be found)\n      the issue couldn't be found or read (checked just now)"},
		{"moved, closed there", nil, func(t *testing.T, w *testws.Workspace) {
			cachetest.Issue(t, w, issueURL, "Issue title", "Body.", cachetest.CurrentURL("https://github.com/o/r/issues/9"), cachetest.State(tracker.Closed))
		}, "  every stage met"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorkspace(t, specTracked(specFiles()))
			if c.fake != nil {
				useTracker(t, c.fake)
			}
			if c.cache != nil {
				c.cache(t, w)
			}
			if got := specSection(t, "where", "search"); got != c.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, c.want)
			}
		})
	}
}

func TestWhereStageWithAStandInProvider(t *testing.T) {
	newWorkspace(t, specTracked(specFiles()))
	old := newTracker
	newTracker = func() tracker.Tracker {
		t.Error("the tracker was asked")
		return trackertest.NewStrict(t)
	}
	t.Cleanup(func() { newTracker = old })
	f := observetest.New()
	f.Set(issueURL, "Issue title", "Body.", "closed")
	useProvider(t, f)
	if got, want := specSection(t, "where", "search"), "  every stage met"; got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestWhereStageForTheSessionsInitiative(t *testing.T) {
	files := specFiles()
	files[pathTask] = specTask("task_a1a1a1", "Build the index", "in_progress", "req_c3c3c3")
	newWorkspace(t, files)
	t.Setenv("LOREMASON_SESSION", "sess-1")
	if code, _, errOut := mason("session", "search"); code != 0 {
		t.Fatalf("session: %d %s", code, errOut)
	}
	want := "  building\n    missing  1 task not done (1 in progress)\n    missing  task_a1a1a1  task  accepted  Build the index"
	if got := specSection(t, "where"); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestWhereBuildingStageSummarisesTasksNotDone(t *testing.T) {
	cases := []struct {
		name     string
		progress []string
		want     string
	}{
		{"one, not started", []string{"todo"}, "1 task not done"},
		{"one, in progress", []string{"in_progress"}, "1 task not done (1 in progress)"},
		{"several, none in progress", []string{"todo", "blocked", "todo"}, "3 tasks not done"},
		{"three, one in progress", []string{"todo", "in_progress", "blocked"}, "3 tasks not done (1 in progress)"},
		{"several, some in progress", []string{"in_progress", "todo", "in_progress", "blocked"}, "4 tasks not done (2 in progress)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := specFiles()
			delete(files, pathTask)
			want := "  building\n    missing  " + c.want
			for i, p := range c.progress {
				id := fmt.Sprintf("task_b%d%d%d%d%d", i, i, i, i, i)
				files["task/"+id+".md"] = specTask(id, fmt.Sprintf("Task %d", i), p, "req_c3c3c3")
				want += fmt.Sprintf("\n    missing  %s  task  accepted  Task %d", id, i)
			}
			newWorkspace(t, files)
			if got := specSection(t, "where", "search"); got != want {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestWhereBuildingStageListsAPromotedTask(t *testing.T) {
	files := specTracked(specFiles())
	files[pathTask] = specTask("task_a1a1a1", "Build the index", "todo", "req_c3c3c3")
	newWorkspace(t, files)
	useTracker(t, issueFake("Issue title", "Body."))
	want := "  building\n    missing  2 tasks not done\n" +
		"    missing  task_a1a1a1  task  accepted  Build the index\n" +
		"    missing  task_p1p1p1  task  accepted  Promoted one  " + trackedSuffix(&observe.Shown{State: "open"})
	if got := specSection(t, "where", "search"); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// ---- loose ideas ----

const looseIdea = "idea/idea_c1c1c1.md"

// ideaRec is an idea in the search initiative.
func ideaRec(id, title, status string) string {
	return rec(id, title, "status: "+status, "part_of: ["+ini+"]")
}

func TestWherePrintsNoLooseIdeasSection(t *testing.T) {
	files := specFiles()
	files[looseIdea] = ideaRec("idea_c1c1c1", "Taken in", "open")
	files["idea/idea_c2c2c2.md"] = ideaRec("idea_c2c2c2", "Dropped", "dropped")
	files[pathPRD] = rec("prd_b2b2b2", "Search", "status: accepted", "part_of: "+ini, "draws_on: [idea_c1c1c1]") + "\n" + testws.ListSection("prd", "- req_c3c3c3: Results in a second")
	newWorkspace(t, files)
	code, out, errOut := mason("where", "search")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if strings.Contains(out, "loose ideas") || strings.Contains(out, "idea_c") {
		t.Errorf("stdout lists loose ideas:\n%s", out)
	}
}

func TestWherePrintsLooseIdeasAtIdeation(t *testing.T) {
	newWorkspace(t, map[string]string{
		"initiative/" + ini + ".md": specFiles()["initiative/"+ini+".md"],
		looseIdea:                   ideaRec("idea_c1c1c1", "A thought", "open"),
	})
	code, out, errOut := mason("where", "search")
	want := "ini_a1b2c3  initiative  active  Search\n" +
		"\nstage\n  ideation\n    missing  no PRD\n" +
		"\nloose ideas\n  idea_c1c1c1  idea  open  A thought\n" +
		"\nin progress\n  none\n"
	if code != 0 || errOut != "" || !strings.HasPrefix(out, want) {
		t.Errorf("exit %d, stderr %q, stdout:\n%s\nwant it to start:\n%s", code, errOut, out, want)
	}
}

func TestWhereFromSessionListsLooseIdeas(t *testing.T) {
	files := initiativeWorkspace(t)
	files[looseIdea] = ideaRec("idea_c1c1c1", "A thought", "open")
	newWorkspace(t, files)
	t.Setenv("LOREMASON_SESSION", "sess-1")
	if code, _, errOut := mason("session", "search"); code != 0 {
		t.Fatalf("session: %d %s", code, errOut)
	}
	code, out, errOut := mason("where")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if got, want := sectionOf(out, "loose ideas"), "  idea_c1c1c1  idea  open  A thought"; got != want {
		t.Errorf("loose ideas section = %q, want %q:\n%s", got, want, out)
	}
}
