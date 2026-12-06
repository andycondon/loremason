package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/tracker"
	"github.com/andycondon/loremason/internal/tracker/trackertest"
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

func ackLine(f *trackertest.Fake) string {
	return "mason: recorded task_p1p1p1's issue as acknowledged (" + f.Issues[issueURL].Fingerprint().String() + ")\n"
}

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

func TestWhereAcknowledgesTheFirstFetchOnce(t *testing.T) {
	files := promotedFiles(t)
	files["plan/plan_k2x8wd.md"] = "---\nid: plan_k2x8wd\ntitle: The plan\nstatus: accepted\nderived_from: task_p1p1p1\npart_of: " + ini + "\ncreated: 2026-11-22\n---\n\nBody.\n"
	w := newWorkspace(t, files)
	f := issueFake("Issue title", "Body.")
	useTracker(t, f)
	if code, _, e := mason("sync"); code != 0 {
		t.Fatalf("sync: %d %s", code, e)
	}
	code, _, errOut := mason("where", "search")
	if code != 0 || errOut != ackLine(f) {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if got := w.Read("task/task_p1p1p1.md"); !strings.Contains(got, `issue_fp: "fp1:`) {
		t.Errorf("no issue_fp in:\n%s", got)
	}
	if code, out, e := mason("stale"); code != 0 || out != "" {
		t.Errorf("stale: exit %d, %q %q", code, out, e)
	}
	if code, _, e := mason("where", "search"); code != 0 || e != "" {
		t.Errorf("second where: exit %d, stderr %q", code, e)
	}
	iss := f.Issues[issueURL]
	iss.Body = "Changed."
	iss.Updated = issueTime.Add(time.Hour)
	f.Issues[issueURL] = iss
	if code, _, e := mason("where", "search", "--refresh"); code != 0 {
		t.Fatalf("refresh: exit %d, %s", code, e)
	}
	if code, out, _ := mason("stale"); code != 0 || !strings.Contains(out, "plan_k2x8wd") {
		t.Errorf("stale: exit %d, %q", code, out)
	}
}

func TestWhereRefreshIgnoresTheExpiry(t *testing.T) {
	newWorkspace(t, promotedFiles(t))
	f := issueFake("Issue title", "Body.")
	useTracker(t, f)
	mason("where", "search")
	iss := f.Issues[issueURL]
	iss.Title, iss.Updated = "New title", issueTime.Add(time.Hour)
	f.Issues[issueURL] = iss
	if _, out, _ := mason("where", "search"); !strings.Contains(out, "Issue title") {
		t.Errorf("fresh copy not used:\n%s", out)
	}
	if _, out, _ := mason("where", "search", "--refresh"); !strings.Contains(out, "  task_p1p1p1  task  accepted  New title\n") {
		t.Errorf("refresh not shown:\n%s", out)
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

func TestWhereKeepsATaskBlockedByAClosedPromotedTask(t *testing.T) {
	files := promotedFiles(t)
	files["task/task_b4b4b4.md"] = rec("task_b4b4b4", "Waits", "status: accepted", "part_of: "+ini, "progress: blocked", "blocked_by: [task_p1p1p1]")
	newWorkspace(t, files)
	f := issueFake("Issue title", "Body.")
	iss := f.Issues[issueURL]
	iss.State = tracker.Closed
	f.Issues[issueURL] = iss
	useTracker(t, f)
	_, out, _ := mason("where", "search")
	_, rest, _ := strings.Cut(out, "\nblocked\n")
	blocked, _, _ := strings.Cut(rest, "\n\n")
	if !strings.Contains(blocked, "task_b4b4b4") {
		t.Errorf("not blocked:\n%s", out)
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
