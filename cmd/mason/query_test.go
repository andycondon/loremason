package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/foreman/issuecache"
	"github.com/andycondon/loremason/packs/foreman/tracker"
	"github.com/andycondon/loremason/packs/foreman/tracker/trackertest"
)

// task is a task that relies on the belief testws.Belief.
const task = "---\nid: task_9w4hzd\ntitle: Do it\nstatus: accepted\nrelies_on: [bel_7k3m9q]\ncreated: 2026-11-22\n---\n\nThe task.\n" + taskSections

func beliefAndTask(t *testing.T) *testws.Workspace {
	t.Helper()
	return newWorkspace(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief, "task/task_9w4hzd.md": task})
}

func TestFind(t *testing.T) {
	beliefAndTask(t)
	code, out, errOut := mason("find", "utf-8 failures")
	if code != 0 || errOut != "" || out != "bel_7k3m9q  belief  held  validate and encodings\n" {
		t.Errorf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
	if code, out, errOut := mason("find", "nothingmatches"); code != 0 || errOut != "" || out != "" {
		t.Errorf("no match: exit %d, stderr %q, stdout %q", code, errOut, out)
	}
}

func TestFindTakesSeveralWords(t *testing.T) {
	beliefAndTask(t)
	want := "bel_7k3m9q  belief  held  validate and encodings\n"
	for _, args := range [][]string{{"find", "utf-8", "failures"}, {"find", "utf-8 failures"}} {
		if code, out, errOut := mason(args...); code != 0 || errOut != "" || out != want {
			t.Errorf("%v: exit %d, stderr %q, stdout %q", args, code, errOut, out)
		}
	}
}

func TestFindWithNothingToSearchFor(t *testing.T) {
	beliefAndTask(t)
	code, out, errOut := mason("find", "-")
	if code != 0 || out != "" || !strings.Contains(errOut, "no words to search for") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestShowMarksLinksOfSubRecords(t *testing.T) {
	newWorkspace(t, map[string]string{
		"belief/bel_7k3m9q.md": testws.Belief,
		"question/q_3fz8km.md": "---\nid: q_3fz8km\ntitle: Which?\nquestion: Which?\noptions:\n  - {id: o1, title: One, for: [bel_7k3m9q]}\ncreated: 2026-11-22\n---\n",
	})
	code, out, errOut := mason("show", "q_3fz8km")
	want := "q_3fz8km  question  -  Which?\n" +
		"\noptions:\n" +
		"  o1  -  One\n" +
		"    for  bel_7k3m9q  belief  held  validate and encodings\n"
	if code != 0 || errOut != "" || out != want {
		t.Errorf("exit %d, stderr %q, stdout:\n%s\nwant:\n%s", code, errOut, out, want)
	}
}

func TestShowOnABomLineListsQuantityAndCandidates(t *testing.T) {
	newWorkspace(t, map[string]string{
		"bom-line/bom_a1a1a1.md": "---\nid: bom_a1a1a1\ntitle: Level shifter\nstatus: need\nquantity: 4\npart_of: []\nserves: []\ncandidates:\n" +
			"  - {id: c1, title: Fits and in stock, part: part_a1a1a1, status: selected}\n" +
			"  - {id: c2, title: Quad version, part: part_b1b1b1, status: candidate, quantity: 1}\n" +
			"created: 2026-11-22\n---\n\nThis board's margins.\n",
		"part/part_a1a1a1.md": "---\nid: part_a1a1a1\ntitle: Buffer\nlifecycle: active\ncreated: 2026-11-22\n---\n",
		"part/part_b1b1b1.md": "---\nid: part_b1b1b1\ntitle: Quad buffer\nlifecycle: obsolete\ncreated: 2026-11-22\n---\n",
	})
	code, out, errOut := mason("show", "bom_a1a1a1")
	want := "bom_a1a1a1  bom_line  need  Level shifter\n" +
		"quantity  4\n" +
		"\nThis board's margins.\n" +
		"\ncandidates:\n" +
		"  c1  selected  Fits and in stock\n" +
		"    part  part_a1a1a1  part  active  Buffer\n" +
		"  c2  candidate  Quad version  quantity 1\n" +
		"    part  part_b1b1b1  part  obsolete  Quad buffer\n"
	if code != 0 || errOut != "" || out != want {
		t.Errorf("exit %d, stderr %q, stdout:\n%s\nwant:\n%s", code, errOut, out, want)
	}
}

func TestShow(t *testing.T) {
	beliefAndTask(t)
	mason("sync")
	code, out, errOut := mason("show", "bel_7k3m9q")
	want := "bel_7k3m9q  belief  held  validate and encodings\n" +
		"\nBoth failures are on files that aren't UTF-8.\n" +
		"\nlinks in:\n" +
		"  relies_on  task_9w4hzd  task  accepted  Do it  pinned r1 " + testws.BeliefFP + "\n"
	if code != 0 || errOut != "" || out != want {
		t.Errorf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	code, out, _ = mason("show", "task_9w4hzd")
	if code != 0 || !strings.Contains(out, "links out:\n  relies_on  bel_7k3m9q  belief  held  validate and encodings  pinned r1 ") {
		t.Errorf("exit %d, stdout:\n%s", code, out)
	}
}

func TestShowListsTheTrackedArtifact(t *testing.T) {
	newWorkspace(t, map[string]string{
		"artifact/art_5g0wxe.md": "---\nid: art_5g0wxe\ntitle: validate\nkind: issue\nurl: https://example.com/validate\ncreated: 2026-11-22\n---\n",
		"task/task_9w4hzd.md":    "---\nid: task_9w4hzd\ntitle: Do it\nstatus: accepted\ntracked_in: [art_5g0wxe]\ncreated: 2026-11-22\n---\n\nPromoted to [validate](https://example.com/validate).\n",
	})
	t.Setenv("LOREMASON_ISSUES_FETCH", "off")
	mason("sync")
	code, out, errOut := mason("show", "task_9w4hzd")
	if code != 0 || errOut != "" || !strings.HasSuffix(out, "links out:\n  tracked_in  art_5g0wxe  artifact  -  validate\n") {
		t.Errorf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
}

func TestDependents(t *testing.T) {
	beliefAndTask(t)
	code, out, errOut := mason("dependents", "bel_7k3m9q")
	if code != 0 || errOut != "" || out != "1  task_9w4hzd  task  accepted  Do it  via relies_on of bel_7k3m9q\n" {
		t.Errorf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
}

func TestStale(t *testing.T) {
	w := beliefAndTask(t)
	mason("sync")
	if code, out, _ := mason("stale"); code != 0 || out != "" {
		t.Errorf("nothing changed: exit %d, stdout %q", code, out)
	}
	w.Edit("belief/bel_7k3m9q.md", "validate doesn't handle", "validate mishandles")
	code, out, errOut := mason("stale")
	want := "bel_7k3m9q  belief  held  validate and encodings  r1\n" +
		"  relies_on  task_9w4hzd  task  accepted  Do it  pinned r1 " + testws.BeliefFP + "  (stale)\n"
	// The check counts a stale pin as an error, so the warning is expected.
	if code != 0 || errOut != "mason: warning: the graph has 1 error; run mason validate\n" || out != want {
		t.Errorf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
}

func TestReopened(t *testing.T) {
	newWorkspace(t, map[string]string{
		"belief/bel_7k3m9q.md": strings.Replace(testws.Belief, "status: held", "status: incorrect", 1),
		"task/task_9w4hzd.md":  task,
		// the same task, turned down: it isn't listed
		"task/task_2b4cdf.md": strings.NewReplacer("task_9w4hzd", "task_2b4cdf", "status: accepted", "status: rejected").Replace(task),
	})
	code, out, errOut := mason("reopened")
	if code != 0 || errOut != "" || out != "task_9w4hzd  task  accepted  Do it  rests on  bel_7k3m9q  validate and encodings  (incorrect)\n" {
		t.Errorf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
}

func TestQueryUnknownID(t *testing.T) {
	beliefAndTask(t)
	for _, cmd := range []string{"show", "dependents"} {
		code, out, errOut := mason(cmd, "bel_7k3m9r")
		if code != 1 || out != "" || errOut != "mason: no record is called `bel_7k3m9r`; did you mean `bel_7k3m9q`?\n" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", cmd, code, out, errOut)
		}
	}
}

func TestQueryUsageMistakes(t *testing.T) {
	beliefAndTask(t)
	for _, args := range [][]string{
		{"find"}, {"show"}, {"show", "a", "b"},
		{"dependents"}, {"dependents", "a", "b"}, {"stale", "x"}, {"reopened", "x"},
	} {
		if code, out, _ := mason(args...); code != 2 || out != "" {
			t.Errorf("%v: exit %d, stdout %q", args, code, out)
		}
	}
}

func TestQueryAnswersWhenTheGraphHasErrors(t *testing.T) {
	newWorkspace(t, map[string]string{
		"belief/bel_7k3m9q.md": testws.Belief,
		"task/task_9w4hzd.md":  strings.Replace(task, "status: accepted", "status: acepted", 1),
	})
	code, out, errOut := mason("find", "utf-8")
	if code != 0 || out != "bel_7k3m9q  belief  held  validate and encodings\n" || errOut != "mason: warning: the graph has 1 error; run mason validate\n" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

// promotedShowFiles is a hollowed task tracked in the issue at issueURL, in an initiative, and a local task.
func promotedShowFiles(t *testing.T) map[string]string {
	files := initiativeWorkspace(t)
	files["artifact/art_a1a1a1.md"] = rec("art_a1a1a1", "Issue one", "kind: issue", "url: "+issueURL)
	files["task/task_p1p1p1.md"] = "---\nid: task_p1p1p1\ntitle: Promoted one\nstatus: accepted\npart_of: " + ini + "\ntracked_in: [art_a1a1a1]\ncreated: 2026-11-22\n---\n\nPromoted to [Issue one](" + issueURL + ").\n"
	return files
}

func TestShowPrintsAPromotedTaskFromItsIssue(t *testing.T) {
	newWorkspace(t, promotedShowFiles(t))
	f := issueFake("Issue title", "What the issue says.")
	useTracker(t, f)
	code, out, errOut := mason("show", "task_p1p1p1")
	if code != 0 || errOut != ackLine(f) {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if !strings.HasPrefix(out, "task_p1p1p1  task  accepted  Issue title\nstate  open\n\nWhat the issue says.\n") {
		t.Errorf("stdout:\n%s", out)
	}
	if !strings.Contains(out, "\nlinks out:\n") || !strings.Contains(out, "  tracked_in  art_a1a1a1  artifact  -  Issue one\n") {
		t.Errorf("links missing:\n%s", out)
	}
	if strings.Contains(out, "Promoted to") {
		t.Errorf("hollow line printed:\n%s", out)
	}
}

func TestShowPrintsAClosedIssueAsClosed(t *testing.T) {
	newWorkspace(t, promotedShowFiles(t))
	f := issueFake("Issue title", "Done.")
	iss := f.Issues[issueURL]
	iss.State = tracker.Closed
	f.Issues[issueURL] = iss
	useTracker(t, f)
	code, out, _ := mason("show", "task_p1p1p1")
	if code != 0 || !strings.Contains(out, "\nstate  closed\n") {
		t.Errorf("exit %d, stdout:\n%s", code, out)
	}
}

func TestShowRefreshFillsTheCache(t *testing.T) {
	w := newWorkspace(t, promotedShowFiles(t))
	f := issueFake("Issue title", "Body.")
	useTracker(t, f)
	code, _, errOut := mason("show", "task_p1p1p1", "--refresh")
	if code != 0 || errOut != ackLine(f) {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	snap, err := issuecache.Read(w.Root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := snap.Entry(issueURL); !ok {
		t.Errorf("no cache entry for %s", issueURL)
	}
	if got := w.Read("artifact/art_a1a1a1.md"); !strings.Contains(got, `acked_fp: "fp1:`) {
		t.Errorf("no acked_fp in:\n%s", got)
	}
	if got := w.Read("task/task_p1p1p1.md"); strings.Contains(got, "issue_fp") {
		t.Errorf("issue_fp on the task:\n%s", got)
	}
	strict := trackertest.NewStrict(t)
	useTracker(t, strict)
	if code, _, e := mason("where", "search"); code != 0 {
		t.Errorf("where: exit %d, stderr %q", code, e)
	}
	if len(strict.Calls) != 0 {
		t.Errorf("where called the tracker: %v", strict.Calls)
	}
}

func TestShowReviewWithRefreshPrintsOnlyTheCommand(t *testing.T) {
	w := newWorkspace(t, promotedShowFiles(t))
	cfg := filepath.Join(w.Root, ".loremason", "config.yaml")
	data, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, append(data, []byte("review: bin/review\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	f := issueFake("Issue title", "Body.")
	useTracker(t, f)
	code, out, _ := mason("show", "task_p1p1p1", "--review", "--refresh")
	if want := "cd " + w.Root + " && bin/review task_p1p1p1\n"; code != 0 || out != want {
		t.Errorf("exit %d, stdout %q, want %q", code, out, want)
	}
	if len(f.Calls) == 0 {
		t.Error("the refresh made no call")
	}
}

func TestShowOfALocalTaskMakesNoCall(t *testing.T) {
	newWorkspace(t, promotedShowFiles(t)) // strict fake
	code, out, errOut := mason("show", "task_a1a1a1")
	if code != 0 || errOut != "" || !strings.HasPrefix(out, "task_a1a1a1  task  accepted  Build the index\n") {
		t.Errorf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
}

func TestShowWhenTheIssueCannotBeFetched(t *testing.T) {
	newWorkspace(t, promotedShowFiles(t))
	f := trackertest.New()
	f.Errs["Get"] = &tracker.Error{Kind: tracker.Unreachable}
	f.Errs["Updated"] = &tracker.Error{Kind: tracker.Unreachable}
	useTracker(t, f)
	code, out, errOut := mason("show", "task_p1p1p1")
	if code != 0 || !strings.Contains(errOut, "couldn't be reached") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, "its content couldn't be fetched") || !strings.Contains(out, "Promoted to") || strings.Contains(out, "state  ") {
		t.Errorf("stdout:\n%s", out)
	}
}

func TestFindSearchesTheIssueText(t *testing.T) {
	newWorkspace(t, promotedShowFiles(t))
	useTracker(t, issueFake("Issue title", "It hits rate limits often."))
	code, out, _ := mason("find", "rate", "limits")
	if code != 0 || out != "task_p1p1p1  task  accepted  Issue title\n" {
		t.Errorf("exit %d, stdout %q", code, out)
	}
	if code, out, _ := mason("find", "nonsense"); code != 0 || out != "" {
		t.Errorf("no match: exit %d, stdout %q", code, out)
	}
}

func TestShowHelpListsRefresh(t *testing.T) {
	if _, out, _ := mason("show", "--help"); !strings.Contains(out, "--refresh") {
		t.Errorf("help:\n%s", out)
	}
}

func TestStaleWordsAReacknowledgedSource(t *testing.T) {
	a := tracker.Issue{Title: "Issue title", Body: "one\n"}.Fingerprint().String()
	b := tracker.Issue{Title: "Issue title", Body: "two\n"}.Fingerprint().String()
	sessionWorkspaceWith(t, map[string]string{
		"artifact/art_a1a1a1.md": rec("art_a1a1a1", "Issue one", "kind: issue", "url: "+issueURL, "acked_fp: \""+b+"\""),
		"task/task_p1p1p1.md": "---\nid: task_p1p1p1\ntitle: Promoted one\nstatus: accepted\npart_of: " + sessionIni +
			"\ntracked_in: [art_a1a1a1]\ncreated: 2026-11-22\n---\n\nSee the issue.\n",
		"plan/plan_p1p1p1.md": rec("plan_p1p1p1", "Plan", "status: accepted", "derived_from: [{to: task_p1p1p1, rev: 1, fp: \"fp1:000000000000\", acked: \""+a+"\"}]"),
	})
	out := mustMason(t, "stale")
	if want := "task_p1p1p1's source changed and was acknowledged since this link was checked"; !strings.Contains(out, want) || !strings.Contains(out, "plan_p1p1p1") {
		t.Errorf("stale:\n%s", out)
	}
}

func TestStaleOfAnArtifactPrintsNoRevision(t *testing.T) {
	sum := testws.SumHex([]byte("sheet"))
	w := newWorkspace(t, map[string]string{
		"artifact/art_aaaaaa.md": fileArtifact("art_aaaaaa", "datasheets/a.pdf", sum),
		"part/part_a1b2c3.md":    strings.Replace(heldPart, "datasheets: [%s]", "datasheets: [{to: art_aaaaaa, acked: \"fp1:000000000000\"}]", 1),
	})
	if err := os.MkdirAll(filepath.Join(w.Root, "datasheets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.Root, "datasheets", "a.pdf"), []byte("sheet"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustMason(t, "sync")
	out := mustMason(t, "stale")
	if !strings.Contains(out, "art_aaaaaa") || strings.Contains(out, " r0") {
		t.Errorf("stale:\n%s", out)
	}
}

func TestShowListsAPartsDatasheetsAndWhatMentionsIt(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/" + sessionIni + ".md": "---\nid: " + sessionIni + "\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
		"activity/actv_a1b2c3.md":          "---\nid: actv_a1b2c3\ntitle: Reading sheets\nsession: s\nstarted_at: 2026-11-22\npart_of: " + sessionIni + "\ncreated: 2026-11-22\n---\n",
		"finding/fnd_a1b2c3.md":            "---\nid: fnd_a1b2c3\ntitle: Buck needs a diode\ngenerated_by: actv_a1b2c3\nmentions: [part_a1b2c3]\ncreated: 2026-11-22\n---\n\nBody.\n",
		"part/part_a1b2c3.md":              strings.Replace(heldPart, "%s", "art_aaaaaa", 1),
		"artifact/art_aaaaaa.md":           fileArtifact("art_aaaaaa", "datasheets/a.pdf", testws.SumHex([]byte("sheet"))),
	})
	if err := os.MkdirAll(filepath.Join(w.Root, "datasheets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.Root, "datasheets", "a.pdf"), []byte("sheet"), 0o644); err != nil {
		t.Fatal(err)
	}
	mason("sync")
	code, out, errOut := mason("show", "part_a1b2c3")
	// The finding's mention is a link in to the part.
	for _, want := range []string{"links out:\n  datasheets  art_aaaaaa  artifact  -  Sheet art_aaaaaa\n", "links in:\n  mentions  fnd_a1b2c3  finding  -  Buck needs a diode\n"} {
		if code != 0 || errOut != "" || !strings.Contains(out, want) {
			t.Errorf("missing %q: exit %d, stderr %q, stdout:\n%s", want, code, errOut, out)
		}
	}
	if strings.Contains(w.Read("part/part_a1b2c3.md"), "part_of") {
		t.Error("the part has part_of")
	}
	code, out, _ = mason("validate")
	if code != 0 || strings.Contains(out, "part_a1b2c3") || strings.Contains(out, "art_aaaaaa") {
		t.Errorf("validate: exit %d\n%s", code, out)
	}
}

func TestShowSetByLine(t *testing.T) {
	for _, c := range []struct{ name, line, want string }{
		{"session and actor", "status_set: {status: accepted, session: k1, actor: who_a1a1a1}", "set by  mason status, session k1, actor who_a1a1a1\n"},
		{"no actor", "status_set: {status: accepted, session: k1}", "set by  mason status, session k1; no actor recorded\n"},
		{"no session", "status_set: {status: accepted, actor: who_a1a1a1}", "set by  mason status, actor who_a1a1a1; no session recorded\n"},
		{"neither", "status_set: {status: accepted}", "set by  mason status; no session or actor recorded\n"},
		{"hand-edited status", "status_set: {status: proposed, session: k1}", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			newWorkspace(t, map[string]string{"task/task_9w4hzd.md": rec("task_9w4hzd", "Do it", "status: accepted", c.line)})
			mason("sync")
			code, out, errOut := mason("show", "task_9w4hzd")
			if code != 0 || errOut != "" {
				t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
			}
			if got := strings.Contains(out, "set by  "); got != (c.want != "") || !strings.Contains(out, c.want) {
				t.Errorf("stdout:\n%s\nwant it to hold %q", out, c.want)
			}
		})
	}
}

// A breaking revision of a covered finding lists the covering task in
// mason stale, for a re-check.
func TestStaleListsATaskCoveringAFindingAfterABreakingRevision(t *testing.T) {
	newWorkspace(t, map[string]string{
		"finding/fnd_k3m9qx.md": "---\nid: fnd_k3m9qx\ntitle: A finding\nrevisions:\n  - {rev: 1, date: 2026-11-22, fp: \"fp1:000000000001\"}\n  - {rev: 2, date: 2026-11-23, fp: \"fp1:000000000002\", change: breaking}\ncreated: 2026-11-22\n---\n\nSome words.\n",
		"task/task_9w4hzd.md":   "---\nid: task_9w4hzd\ntitle: Take it up\nstatus: accepted\ncovers:\n  - {to: fnd_k3m9qx, rev: 1, fp: \"fp1:000000000001\"}\ncreated: 2026-11-22\n---\n" + taskSections,
	})
	mason("sync")
	out := mustMason(t, "stale")
	if !strings.HasPrefix(out, "fnd_k3m9qx  finding  -  A finding  r2\n") || !strings.Contains(out, "\n  covers  task_9w4hzd  task  accepted  Take it up  pinned r1") || !strings.Contains(out, "(stale)") {
		t.Errorf("stale:\n%s", out)
	}
}

// foreman's group-findings skill reads a record's links from the end of
// mason show's output: a blank line, a "links out:" or "links in:" heading,
// then one line per link, two spaces in, field first and the record's ID,
// type and status after it. A record body that quotes that shape comes
// before them.
func TestShowEndsWithTheLinkLists(t *testing.T) {
	newWorkspace(t, map[string]string{
		"finding/fnd_k3m9qx.md": "---\nid: fnd_k3m9qx\ntitle: A finding\ncreated: 2026-11-22\n---\n\n```\nlinks in:\n  covers  task_q0q0q0  task  -  Quoted\n```\n",
		"task/task_9w4hzd.md":   "---\nid: task_9w4hzd\ntitle: Take it up\nstatus: accepted\ncovers: [fnd_k3m9qx]\ncreated: 2026-11-22\n---\n" + taskSections,
	})
	out := mustMason(t, "show", "fnd_k3m9qx")
	if want := "```\n\nlinks in:\n  covers  task_9w4hzd  task  accepted  Take it up\n"; !strings.HasSuffix(out, want) {
		t.Errorf("show should end with\n%s\ngot:\n%s", want, out)
	}
	out = mustMason(t, "show", "task_9w4hzd")
	if want := "\nlinks out:\n  covers  fnd_k3m9qx  finding  -  A finding\n"; !strings.HasSuffix(out, want) {
		t.Errorf("show should end with\n%s\ngot:\n%s", want, out)
	}
}
