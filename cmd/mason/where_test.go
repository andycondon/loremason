package main

import (
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/foreman/tracker"
	"github.com/andycondon/loremason/packs/foreman/tracker/trackertest"
)

// These tests cover how where words a promoted task and a blocker it has
// judged. What the view holds is proved in package index.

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
