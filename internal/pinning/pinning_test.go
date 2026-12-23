package pinning

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/testws/coretypes"
)

func load(t *testing.T, records map[string]string) *graph.Graph {
	t.Helper()
	return testws.New(t, records).Load()
}

// A requirement with three revisions; revision 2 is breaking or not.
func requirement(r2 string) string {
	return `---
id: req_5txk3a
title: Unreadable files
statement: validate reports unreadable files clearly
status: accepted
revisions:
  - {rev: 1, date: 2026-11-22, fp: "fp1:000000000001", statement: a}
  - {rev: 2, date: 2026-11-23, fp: "fp1:000000000002", change: ` + r2 + `, statement: b}
  - {rev: 3, date: 2026-11-24, fp: "fp1:000000000003", change: non_breaking}
created: 2026-11-22
---
`
}

const task = `---
id: task_9w4hzd
title: Report them
status: accepted
implements:
  - {to: req_5txk3a, rev: 1, fp: "fp1:000000000001"}
relies_on: [req_5txk3a@r1]
created: 2026-11-22
---

## Intent

## Value

## Scope

## Acceptance criteria
`

func actions(p *Plan) string {
	var out []string
	for _, a := range p.Actions {
		out = append(out, a.String())
	}
	return strings.Join(out, "\n")
}

func TestWarnPassesEachWarningOnce(t *testing.T) {
	p := &Plan{Warnings: []Action{{"graph/task/task_9w4hzd.md", "drop a 50% sign"}, {"graph/task/task_k3m9qx.md", "second"}}}
	var got []string
	p.Warn(func(format string, args ...any) { got = append(got, fmt.Sprintf(format, args...)) })
	want := []string{"graph/task/task_9w4hzd.md: drop a 50% sign", "graph/task/task_k3m9qx.md: second"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRepinOnlyAcrossNonBreakingRevisions(t *testing.T) {
	quiet := actions(Sync(load(t, map[string]string{"requirement/req_5txk3a.md": requirement("non_breaking"), "task/task_9w4hzd.md": task}), nil, today))
	if !strings.Contains(quiet, "re-pin `implements[0]` to req_5txk3a@r3") {
		t.Errorf("revisions 2 and 3 are non-breaking, so the pin should move:\n%s", quiet)
	}
	held := actions(Sync(load(t, map[string]string{"requirement/req_5txk3a.md": requirement("breaking"), "task/task_9w4hzd.md": task}), nil, today))
	if strings.Contains(held, "re-pin") {
		t.Errorf("revision 2 is breaking, so the link needs a re-check, not a quiet re-pin:\n%s", held)
	}
}

func TestBareLinkPinsTheRevisionItNames(t *testing.T) {
	p := Sync(load(t, map[string]string{"requirement/req_5txk3a.md": requirement("breaking"), "task/task_9w4hzd.md": task}), nil, today)
	// Revision 2 is breaking, so the link stays on the revision it names.
	if got := actions(p); !strings.Contains(got, "pin `relies_on[0]` to req_5txk3a@r1") || strings.Contains(got, "since every revision") {
		t.Errorf("got:\n%s", actions(p))
	}
}

func TestBrokenFilesAndLinksToThemAreSkipped(t *testing.T) {
	g := load(t, map[string]string{"requirement/req_5txk3a.md": requirement("non_breaking"), "task/task_9w4hzd.md": task})
	p := Sync(g, map[string]bool{"graph/requirement/req_5txk3a.md": true}, today)
	// The task itself is fine, so it still gets its revision 1; only its
	// links to the broken requirement are left alone.
	if actions(p) != "graph/task/task_9w4hzd.md: write revision 1" || len(p.Skipped) != 1 {
		t.Errorf("actions:\n%s\nskipped: %v", actions(p), p.Skipped)
	}
}

func TestApplyRefusesAFileThatChangedAndWritesNothing(t *testing.T) {
	files := map[string]string{"requirement/req_5txk3a.md": requirement("non_breaking"), "task/task_9w4hzd.md": task}
	w := testws.New(t, files)
	p := Sync(w.Load(), nil, today) // writes to both files
	w.Write("task/task_9w4hzd.md", task+"\nEdited meanwhile.\n")
	var changed *ChangedError
	if err := Apply(w.Root, p); !errors.As(err, &changed) || len(changed.Paths) != 1 {
		t.Fatalf("got %v", err)
	}
	if w.Read("requirement/req_5txk3a.md") != files["requirement/req_5txk3a.md"] {
		t.Error("another file was written before the refusal")
	}
}

// A file changed between Prepare and Commit makes Commit write nothing, and a
// following sync finishes cleanly.
func TestCommitWritesNothingWhenAFileChangedAfterPrepare(t *testing.T) {
	files := map[string]string{"belief/bel_7k3m9q.md": testws.Belief, "task/task_9w4hzd.md": testws.Task}
	w := testws.New(t, files)
	p := Sync(w.Load(), nil, today) // revision for the belief, a pin in the task
	pr, err := Prepare(w.Root, p)
	if err != nil {
		t.Fatal(err)
	}
	edited := testws.Task + "\nEdited meanwhile.\n"
	w.Write("task/task_9w4hzd.md", edited)
	err = pr.Commit()
	var changed *ChangedError
	if !errors.As(err, &changed) || len(changed.Paths) != 1 || changed.Paths[0] != "graph/task/task_9w4hzd.md" {
		t.Fatalf("got %v", err)
	}
	if !strings.Contains(err.Error(), "changed while the command ran; nothing written, run it again") {
		t.Errorf("message: %v", err)
	}
	if got := w.Read("task/task_9w4hzd.md"); got != edited {
		t.Errorf("the edited file was overwritten:\n%s", got)
	}
	if got := w.Read("belief/bel_7k3m9q.md"); got != files["belief/bel_7k3m9q.md"] {
		t.Errorf("the other file was written:\n%s", got)
	}
	entries, _ := os.ReadDir(filepath.Dir(filepath.Join(w.Root, "task/task_9w4hzd.md")))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("stray temp file %s", e.Name())
		}
	}
	sync(t, w)
	if p := problems(t, w); p != "" {
		t.Errorf("validate after the second sync:\n%s", p)
	}
}

// Two links from one task to one belief go stale together, and one re-check
// re-pins both, with the same via.
func TestRecheckRepinsEveryLinkToTheBeliefTogether(t *testing.T) {
	rel := strings.Replace(testws.Task, "relies_on: [bel_7k3m9q]", "relies_on: [bel_7k3m9q, bel_7k3m9q]", 1)
	w := testws.New(t, map[string]string{
		"belief/bel_7k3m9q.md": testws.Belief,
		"task/task_9w4hzd.md":  rel,
	})
	sync(t, w)
	revise(t, w, "bel_7k3m9q", true)
	w.Edit("belief/bel_7k3m9q.md", "claim: validate doesn't handle non-UTF-8 input", "claim: validate doesn't handle Latin-1 input")
	sync(t, w)
	if stale := w.Stale(); len(stale) != 2 {
		t.Fatalf("both links should be stale, got %v", stale)
	}

	w.Write("evidence/ev_m3q8vb.md", "---\nid: ev_m3q8vb\ntitle: The task still holds\nobserved_at: 2026-11-29\nabout: task_9w4hzd\ncreated: 2026-11-29\n---\n\nStill holds: the outcome doesn't depend on which encodings fail.\n")
	edges, broken := recheckLinks(t, w, "task_9w4hzd", "bel_7k3m9q")
	re, err := NewRecheck(edges, broken, recheckAt, nil)
	if err != nil {
		t.Fatal(err)
	}
	plan := re.Plan(graph.Ref{Name: "ev_m3q8vb"})
	if n := strings.Count(actions(plan), "re-pin"); n != 2 {
		t.Errorf("one plan should re-pin both links, got %d:\n%s", n, actions(plan))
	}
	if err := Apply(w.Root, plan); err != nil {
		t.Fatal(err)
	}
	if stale := w.Stale(); len(stale) != 0 {
		t.Errorf("still stale after the re-check: %v", stale)
	}
	if n := strings.Count(w.Read("task/task_9w4hzd.md"), "via: ev_m3q8vb}"); n != 2 {
		t.Errorf("both pins should name the evidence, got %d:\n%s", n, w.Read("task/task_9w4hzd.md"))
	}
}

// A plan derived from a task that has been superseded can't be re-checked
// against it: nothing is planned, and the error says what to do instead.
func TestRecheckRefusesATargetThatIsNoLongerInForce(t *testing.T) {
	w := testws.New(t, map[string]string{
		"belief/bel_7k3m9q.md": testws.Belief,
		"task/task_9w4hzd.md":  strings.Replace(testws.Task, "status: accepted", "status: superseded", 1),
		"plan/plan_k2x8wd.md":  beliefChangePlan,
	})
	edges, broken := recheckLinks(t, w, "plan_k2x8wd", "task_9w4hzd")
	re, err := NewRecheck(edges, broken, recheckAt, nil)
	var closed *ClosedTargetError
	if !errors.As(err, &closed) {
		t.Fatalf("want a *ClosedTargetError, got %v", err)
	}
	if re != nil {
		t.Error("no re-check should be made")
	}
	if want := "task_9w4hzd is superseded, so it can't still hold; drop the link, or point it at what replaced it"; err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
}

// A link with no concern needs no re-check.
func TestRecheckNeedsAConcern(t *testing.T) {
	w := beliefChangeBefore(t)
	edges, broken := recheckLinks(t, w, "task_9w4hzd", "bel_7k3m9q")
	re, err := NewRecheck(edges, broken, recheckAt, nil)
	if !errors.Is(err, ErrNoConcern) {
		t.Errorf("want ErrNoConcern, got %v", err)
	}
	if re != nil {
		t.Error("no re-check should be made")
	}
}

// ---- a record still holding its template ----

const barePart = "---\nid: part_h4n7kq\ntitle: AC100\nmanufacturer: \"\"\npart_number: \"\"\nlifecycle: unknown\ndatasheets: []\ncreated: 2026-11-22\n---\n\n"

// partWithTemplate is a part whose body is the template `mason new` writes.
func partWithTemplate() string { return barePart + coretypes.Registry().ByPrefix("part").Body }

func TestSyncLeavesARecordWithTheTemplateBodyAlone(t *testing.T) {
	w := testws.New(t, map[string]string{"part/part_h4n7kq.md": partWithTemplate()})
	before := w.Read("part/part_h4n7kq.md")
	p := sync(t, w)
	if got := actions(p); strings.Contains(got, "revision") || strings.Contains(got, "fingerprint") {
		t.Errorf("sync planned for a template record:\n%s", got)
	}
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0].String(), "part_h4n7kq is still the template `mason new` wrote; write it, then run mason sync") {
		t.Errorf("warnings: %v", p.Warnings)
	}
	if w.Read("part/part_h4n7kq.md") != before {
		t.Error("sync changed the file")
	}
}

func TestSyncWritesRevisionOneOnceTheBodyIsWritten(t *testing.T) {
	w := testws.New(t, map[string]string{"part/part_h4n7kq.md": partWithTemplate()})
	sync(t, w)
	w.Edit("part/part_h4n7kq.md", "## Summary\n", "## Summary\n\nA buck regulator.\n")
	p := sync(t, w)
	if got := actions(p); !strings.Contains(got, "write revision 1") || len(p.Warnings) != 0 {
		t.Errorf("actions:\n%s\nwarnings: %v", got, p.Warnings)
	}
	if got := w.Read("part/part_h4n7kq.md"); !strings.Contains(got, "rev: 1") {
		t.Errorf("no revision 1:\n%s", got)
	}
}

// A note written by hand in an activity's body, such as a fix made without a
// task and its commit, is kept by sync and draws nothing from validate.
func TestSyncKeepsANoteInAnActivitysBody(t *testing.T) {
	const note = "- Fixed a broken link in the README, commit 3f2a9c1.\n"
	w := testws.New(t, map[string]string{
		"activity/actv_3h7npc.md": activityRecord("actv_3h7npc", "a") + "\n" + note,
	})
	sync(t, w)
	sync(t, w)
	if got := w.Read("activity/actv_3h7npc.md"); !strings.HasSuffix(got, "---\n\n"+note) {
		t.Errorf("the note didn't survive sync:\n%s", got)
	}
	if got := problems(t, w); got != "" {
		t.Errorf("validate reports the activity:\n%s", got)
	}
}

// A task still holding its template is the target of a propagating link.
func TestLinkToATemplateRecordStaysBare(t *testing.T) {
	task := "---\nid: task_9w4hzd\ntitle: Report them\nstatus: proposed\nprogress: todo\npart_of: []\nimplements: []\ncreated: 2026-11-22\n---\n\n" + coretypes.Registry().ByPrefix("task").Body
	plan := "---\nid: plan_k2x8wd\ntitle: Plan\nstatus: proposed\npart_of: []\nderived_from: [task_9w4hzd]\ncreated: 2026-11-22\n---\n\nChange the read call.\n"
	w := testws.New(t, map[string]string{"task/task_9w4hzd.md": task, "plan/plan_k2x8wd.md": plan})
	p := sync(t, w)
	if got := actions(p); strings.Contains(got, "pin `derived_from") {
		t.Errorf("a link to a template record was pinned:\n%s", got)
	}
	if got := w.Read("task/task_9w4hzd.md"); got != task {
		t.Errorf("the task changed:\n%s", got)
	}
	if strings.Contains(w.Read("plan/plan_k2x8wd.md"), "to: task_9w4hzd") {
		t.Errorf("the plan's link was pinned:\n%s", w.Read("plan/plan_k2x8wd.md"))
	}
	// Once the task is written, the link is pinned.
	w.Edit("task/task_9w4hzd.md", "## Intent\n", "## Intent\n\nReport unreadable files.\n")
	if got := actions(sync(t, w)); !strings.Contains(got, "pin `derived_from[0]` to task_9w4hzd@r1") {
		t.Errorf("after writing the task:\n%s", got)
	}
}

// A file that is still the bare template is left alone whole: its own links
// aren't pinned either, even to a written record.
func TestSyncLeavesATemplateTaskAloneWhoseLinkNamesAWrittenRecord(t *testing.T) {
	reg := coretypes.Registry()
	req := "---\nid: req_k2x8wd\ntitle: Req\nstatus: proposed\ncreated: 2026-11-22\n---\n\nThe tool shall report unreadable files.\n"
	task := "---\nid: task_9w4hzd\ntitle: Report them\nstatus: proposed\nprogress: todo\npart_of: []\nimplements: [req_k2x8wd]\ncreated: 2026-11-22\n---\n\n" + reg.ByPrefix("task").Body
	w := testws.New(t, map[string]string{"requirement/req_k2x8wd.md": req, "task/task_9w4hzd.md": task})
	p := sync(t, w)
	if w.Read("task/task_9w4hzd.md") != task {
		t.Errorf("the template task changed:\n%s", w.Read("task/task_9w4hzd.md"))
	}
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0].String(), "task_9w4hzd is still the template") {
		t.Errorf("warnings: %v", p.Warnings)
	}
}

// The same holds for a template step under a plan.
func TestSyncLeavesATemplateStepAlone(t *testing.T) {
	plan := "---\nid: plan_k2x8wd\ntitle: Plan\nstatus: proposed\npart_of: []\nderived_from: []\ncreated: 2026-11-22\n---\n\nChange the read call.\n"
	step := "---\nid: step_2c7rq1\ntitle: Step\npart_of: plan_k2x8wd\ncreated: 2026-11-22\n---\n\n" + coretypes.Registry().ByPrefix("step").Body
	w := testws.New(t, map[string]string{"plan/plan_k2x8wd.md": plan, "step/step_2c7rq1.md": step})
	p := sync(t, w)
	if w.Read("step/step_2c7rq1.md") != step {
		t.Errorf("the template step changed:\n%s", w.Read("step/step_2c7rq1.md"))
	}
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0].String(), "step_2c7rq1 is still the template") {
		t.Errorf("warnings: %v", p.Warnings)
	}
}

func TestRefreshUnsealed(t *testing.T) {
	proposed := strings.Replace(acceptedDecision, "accepted", "proposed", 1)
	w := testws.New(t, map[string]string{"decision/dec_9w4hzd.md": proposed})
	sync(t, w)
	g := w.Load()
	f := g.Node("dec_9w4hzd").File
	if p := (&Plan{}); p.refreshUnsealed(f) {
		t.Error("an unedited record was refreshed")
	}
	w.Edit("decision/dec_9w4hzd.md", "Body.", "Another body.")
	g = w.Load()
	n := g.Node("dec_9w4hzd")
	p := &Plan{edits: map[*graph.File]*fileEdit{}}
	if !p.refreshUnsealed(n.File) {
		t.Fatal("an edited, unsealed record wasn't refreshed")
	}
	rs := p.edit(n.File).revisions
	if rs[len(rs)-1].FP != n.Fingerprint() {
		t.Errorf("fingerprint %v, want %v", rs[len(rs)-1].FP, n.Fingerprint())
	}

	w = testws.New(t, map[string]string{"decision/dec_9w4hzd.md": acceptedDecision})
	sync(t, w)
	w.Edit("decision/dec_9w4hzd.md", "Body.", "Another body.")
	n = w.Load().Node("dec_9w4hzd")
	if (&Plan{edits: map[*graph.File]*fileEdit{}}).refreshUnsealed(n.File) {
		t.Error("a sealed revision was refreshed")
	}
}

func TestPreparedOverlay(t *testing.T) {
	w := testws.New(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief, "task/task_9w4hzd.md": testws.Task})
	pr, err := Prepare(w.Root, Sync(w.Load(), nil, today))
	if err != nil {
		t.Fatal(err)
	}
	got := pr.Overlay()["graph/task/task_9w4hzd.md"]
	if len(got) == 0 {
		t.Fatalf("no entry: %v", pr.Overlay())
	}
	if err := pr.Commit(); err != nil {
		t.Fatal(err)
	}
	if want := w.Read("task/task_9w4hzd.md"); string(got) != want {
		t.Errorf("overlay differs from the written file:\n%s\nvs\n%s", got, want)
	}
}

func TestSyncKeepsACommentAboveAPinnedLinkOnce(t *testing.T) {
	commented := strings.Replace(testws.Task, "relies_on:", "# keep this note\nrelies_on:", 1)
	w := testws.New(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief, "task/task_9w4hzd.md": commented})
	sync(t, w)
	got := w.Read("task/task_9w4hzd.md")
	if !strings.Contains(got, "{to: bel_7k3m9q, rev: 1") {
		t.Fatalf("the link wasn't pinned:\n%s", got)
	}
	if n := strings.Count(got, "# keep this note\n"); n != 1 {
		t.Errorf("the comment appears %d times:\n%s", n, got)
	}
}

func TestSyncKeepsACommentBelowAPinnedBlockListLinkOnce(t *testing.T) {
	commented := strings.Replace(testws.Task, "relies_on: [bel_7k3m9q]   # the one belief this rests on\n", "relies_on:\n  - bel_7k3m9q\n# keep this note\n\n", 1)
	if commented == testws.Task {
		t.Fatal("the task has no relies_on line to replace")
	}
	w := testws.New(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief, "task/task_9w4hzd.md": commented})
	sync(t, w)
	got := w.Read("task/task_9w4hzd.md")
	if !strings.Contains(got, "{to: bel_7k3m9q, rev: 1") {
		t.Fatalf("the link wasn't pinned:\n%s", got)
	}
	if n := strings.Count(got, "# keep this note\n"); n != 1 {
		t.Errorf("the comment appears %d times:\n%s", n, got)
	}
}

// A task's covers link to a finding is pinned like implements: a
// non-breaking revision moves the pin, a breaking one holds it for a re-check.
func TestCoversRepinsOnlyAcrossNonBreakingRevisions(t *testing.T) {
	finding := func(change string) string {
		return "---\nid: fnd_k3m9qx\ntitle: A finding\nrevisions:\n  - {rev: 1, date: 2026-11-22, fp: \"fp1:000000000001\"}\n  - {rev: 2, date: 2026-11-23, fp: \"fp1:000000000002\", change: " + change + "}\ncreated: 2026-11-22\n---\n\nSome words.\n"
	}
	covering := "---\nid: task_9w4hzd\ntitle: Take it up\nstatus: accepted\ncovers:\n  - {to: fnd_k3m9qx, rev: 1, fp: \"fp1:000000000001\"}\ncreated: 2026-11-22\n---\n\n## Intent\n\n## Value\n\n## Scope\n\n## Acceptance criteria\n"
	quiet := actions(Sync(load(t, map[string]string{"finding/fnd_k3m9qx.md": finding("non_breaking"), "task/task_9w4hzd.md": covering}), nil, today))
	if !strings.Contains(quiet, "re-pin `covers[0]` to fnd_k3m9qx@r2") {
		t.Errorf("revision 2 is non-breaking, so the pin should move:\n%s", quiet)
	}
	w := testws.New(t, map[string]string{"finding/fnd_k3m9qx.md": finding("breaking"), "task/task_9w4hzd.md": covering})
	held := actions(Sync(w.Load(), nil, today))
	if strings.Contains(held, "re-pin") {
		t.Errorf("revision 2 is breaking, so the link needs a re-check, not a quiet re-pin:\n%s", held)
	}
	sync(t, w)
	if stale := w.Stale(); !slices.Equal(stale, []string{"task_9w4hzd covers -> fnd_k3m9qx"}) {
		t.Errorf("after the sync the covers link should be the one stale link, got %v", stale)
	}
}

// A record that is a symlink stays one: the file it points at gets the edit.
func TestSyncWritesThroughASymlink(t *testing.T) {
	w := testws.New(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	path, shared := w.Path("belief/bel_7k3m9q.md"), filepath.Join(w.Root, "shared.md")
	if err := os.Rename(path, shared); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../shared.md", path); err != nil {
		t.Fatal(err)
	}
	sync(t, w)
	if link, err := os.Readlink(path); err != nil || link != "../../shared.md" {
		t.Errorf("the record isn't the same link: %q, %v", link, err)
	}
	if got, err := os.ReadFile(shared); err != nil || !strings.Contains(string(got), "revisions:") {
		t.Errorf("the linked file didn't get the edit: %v\n%s", err, got)
	}
}
