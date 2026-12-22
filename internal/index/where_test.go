package index

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/observe/observetest"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/testws/coretypes"
)

// ---- records ----

const (
	iniA = "ini_a1b2c3"
	iniB = "ini_d4e5f6"
)

// initiative is an initiative record with a slug, an alias, and the lines
// given.
func initiative(id, slug string, lines ...string) string {
	return record(id, "Initiative "+slug, append([]string{"slug: " + slug, "status: active", "aliases: [" + slug + "-alias]"}, lines...)...)
}

// question is a question that is part of an initiative.
func question(id, ini string, lines ...string) string {
	return record(id, "Question "+id, append([]string{"question: What about " + id + "?", "part_of: " + ini}, lines...)...)
}

// decision is a decision answering a question.
func decision(id, ini, status, answers string) string {
	return record(id, "Decision "+id, "status: "+status, "part_of: "+ini, "answers: ["+answers+"]")
}

// task is a task that is part of an initiative.
func task(id, title, ini string, lines ...string) string {
	return record(id, title, append([]string{"status: accepted", "part_of: " + ini}, lines...)...)
}

// first is the wording of a belief's first revision.
func first(id string) string { return "the first claim of " + id }

// firstFP is the fingerprint of a belief's first revision.
func firstFP(id string) string {
	return fingerprint.Of(map[string]any{"claim": first(id)}, "", false).String()
}

// belief is a belief with a second revision, so a link pinned to the first
// is stale.
func belief(id, status string) string {
	return `---
id: ` + id + `
title: Belief ` + id + `
claim: the second claim of ` + id + `
status: ` + status + `
asserted_by: agent
revisions:
  - {rev: 1, date: 2026-11-22, fp: "` + firstFP(id) + `", claim: ` + first(id) + `}
  - {rev: 2, date: 2026-11-23, fp: "fp1:000000000002", change: breaking, claim: the second claim of ` + id + `}
created: 2026-11-22
---
`
}

// pinned is a relies_on line pinned to the first revision of a belief.
func pinned(belief string) string {
	return `relies_on: [{to: ` + belief + `, rev: 1, fp: "` + firstFP(belief) + `"}]`
}

// where returns the view of an initiative.
func where(t *testing.T, x *Index, name string) *View {
	t.Helper()
	v, err := x.Where(name)
	if err != nil {
		t.Fatalf("Where(%s): %v", name, err)
	}
	return v
}

// ---- Where: progress ----

func TestWhereFollowsAnEditWithoutSync(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "First", iniA, "progress: todo"),
	})
	x := open(t, w)
	if got := where(t, x, "alpha").InProgress; len(got) != 0 {
		t.Fatalf("nothing is in progress yet: %+v", got)
	}
	x.Close()

	edit(t, w, "task/task_t1t1t1.md", "progress: todo", "progress: in_progress")
	x = open(t, w)
	if !x.Rebuilt() {
		t.Error("the edit should make the open rebuild")
	}
	if got := ids(where(t, x, "alpha").InProgress); got != "task_t1t1t1" {
		t.Errorf("in progress = %q, want task_t1t1t1", got)
	}
}

func TestWhereListsInProgressAndBlockedWithBlockers(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"initiative/" + iniB + ".md": initiative(iniB, "beta"),
		"question/q_c1c1c1.md":       question("q_c1c1c1", iniA),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "No progress field", iniA),
		"task/task_t2t2t2.md":        task("task_t2t2t2", "Working", iniA, "progress: in_progress"),
		"task/task_t3t3t3.md":        task("task_t3t3t3", "Stuck", iniA, "progress: blocked", "blocked_by: [task_t5t5t5, q_c1c1c1]"),
		"task/task_t4t4t4.md":        task("task_t4t4t4", "Done", iniA, "progress: done"),
		"task/task_t5t5t5.md":        task("task_t5t5t5", "Stuck without a reason", iniA, "progress: blocked"),
		"task/task_t6t6t6.md":        task("task_t6t6t6", "Another initiative's", iniB, "progress: in_progress"),
	})
	valid(t, w)
	v := where(t, open(t, w), "alpha")
	if got := ids(v.InProgress); got != "task_t2t2t2" {
		t.Errorf("in progress = %q, want task_t2t2t2", got)
	}
	rel := v.Settle(Known{})
	if len(rel.Blocked) != 2 {
		t.Fatalf("blocked = %+v, want two", rel.Blocked)
	}
	b := rel.Blocked[0]
	if b.Task.ID != "task_t3t3t3" || judgedIDs(b.By) != "q_c1c1c1 task_t5t5t5" {
		t.Errorf("first blocked = %+v, want task_t3t3t3 by q_c1c1c1 and task_t5t5t5", b)
	}
	if b := rel.Blocked[1]; b.Task.ID != "task_t5t5t5" || len(b.By) != 0 {
		t.Errorf("second blocked = %+v, want task_t5t5t5 with no blockers", b)
	}
	if v.Slug != "alpha" || v.Initiative.ID != iniA || v.Initiative.Type != "initiative" {
		t.Errorf("initiative = %+v, slug %q", v.Initiative, v.Slug)
	}
}

func TestWhereLeavesOutTasksNotInForce(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "Working", iniA, "progress: in_progress"),
		"task/task_t2t2t2.md":        record("task_t2t2t2", "Rejected", "status: rejected", "part_of: "+iniA, "progress: in_progress"),
		"task/task_t3t3t3.md":        record("task_t3t3t3", "Superseded", "status: superseded", "part_of: "+iniA, "progress: blocked"),
		"task/task_t4t4t4.md":        task("task_t4t4t4", "Stuck", iniA, "progress: blocked"),
	})
	valid(t, w)
	v := where(t, open(t, w), "alpha")
	if got := ids(v.InProgress); got != "task_t1t1t1" {
		t.Errorf("in progress = %q, want task_t1t1t1", got)
	}
	if rel := v.Settle(Known{}); len(rel.Blocked) != 1 || rel.Blocked[0].Task.ID != "task_t4t4t4" {
		t.Errorf("blocked = %+v, want only task_t4t4t4", rel.Blocked)
	}
}

func TestWhereListsNextUp(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"initiative/" + iniB + ".md": initiative(iniB, "beta"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "Todo", iniA, "progress: todo"),
		"task/task_t2t2t2.md":        task("task_t2t2t2", "Default", iniA),
		"task/task_t3t3t3.md":        record("task_t3t3t3", "Proposed", "status: proposed", "part_of: "+iniA),
		"task/task_t4t4t4.md":        record("task_t4t4t4", "Rejected", "status: rejected", "part_of: "+iniA, "progress: todo"),
		"task/task_t5t5t5.md":        task("task_t5t5t5", "Going", iniA, "progress: in_progress"),
		"task/task_t6t6t6.md":        task("task_t6t6t6", "Elsewhere", iniB, "progress: todo"),
	})
	valid(t, w)
	v := where(t, open(t, w), "alpha")
	if got := nextIDs(v.Settle(Known{}).Next); got != "task_t1t1t1 task_t2t2t2 task_t3t3t3" {
		t.Errorf("next = %q", got)
	}
}

// promotedTask is a task promoted to an issue, written as raw text: one body
// line, no progress, and a tracked_in link.
func promotedTask(id, title, ini, art string, lines ...string) string {
	h := "---\nid: " + id + "\ntitle: " + title + "\nstatus: accepted\npart_of: " + ini + "\ntracked_in: [" + art + "]\n"
	for _, l := range lines {
		h += l + "\n"
	}
	return h + "created: 2026-11-22\n---\n\nSee the issue.\n"
}

// issue is an artifact of kind issue.
func issue(id, url string) string {
	return record(id, "Issue "+id, "kind: issue", "url: "+url)
}

func TestWhereListsPromotedTasksInTheirOwnSection(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"artifact/art_a1a1a1.md":     issue("art_a1a1a1", "https://github.com/o/r/issues/1"),
		"task/task_p1p1p1.md":        promotedTask("task_p1p1p1", "Promoted", iniA, "art_a1a1a1"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "Local", iniA, "progress: todo"),
	})
	valid(t, w)
	v := where(t, open(t, w), "alpha")
	if got := nextIDs(v.Settle(Known{}).Next); got != "task_t1t1t1" {
		t.Errorf("next = %q, want only the local task", got)
	}
	if rel := v.Settle(Known{}); len(v.InProgress) != 0 || len(rel.Blocked) != 0 {
		t.Errorf("in progress %+v, blocked %+v, want none", v.InProgress, rel.Blocked)
	}
	want := []Tracked{{Task: Summary{ID: "task_p1p1p1", Type: "task", Title: "Promoted", Status: "accepted", Path: "graph/task/task_p1p1p1.md"}, URL: "https://github.com/o/r/issues/1", Artifact: "art_a1a1a1"}}
	if !reflect.DeepEqual(v.Tracked, want) {
		t.Errorf("promoted = %+v, want %+v", v.Tracked, want)
	}
}

func TestWhereListsAPromotedTaskWhoseProgressWasAddedBack(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"artifact/art_a1a1a1.md":     issue("art_a1a1a1", "https://github.com/o/r/issues/1"),
		"task/task_p1p1p1.md":        promotedTask("task_p1p1p1", "Promoted", iniA, "art_a1a1a1", "progress: in_progress"),
	})
	v := where(t, open(t, w), "alpha")
	if rel := v.Settle(Known{}); len(v.InProgress) != 0 || len(rel.Next) != 0 || len(rel.Blocked) != 0 {
		t.Errorf("in progress %+v, next %+v, blocked %+v, want none", v.InProgress, rel.Next, rel.Blocked)
	}
	if got := promotedIDs(v.Tracked); got != "task_p1p1p1" {
		t.Errorf("promoted = %q", got)
	}
}

func promotedIDs(ps []Tracked) string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Task.ID)
	}
	return strings.Join(out, " ")
}

func TestWhereHoldsTheNotes(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"initiative/" + iniB + ".md": "---\nid: " + iniB + "\ntitle: Beta\nslug: beta\nstatus: active\ncreated: 2026-11-22\n---\n",
	})
	x := open(t, w)
	if got, want := where(t, x, "alpha").Notes, "Body of "+iniA+"."; got != want {
		t.Errorf("notes = %q, want %q", got, want)
	}
	if got := where(t, x, "beta").Notes; got != "" {
		t.Errorf("notes = %q, want none", got)
	}
}

func TestWhereNextUpTakesOnlyTasks(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "Todo", iniA, "progress: todo"),
		"question/q_c1c1c1.md":       question("q_c1c1c1", iniA, "progress: todo"),
	})
	v := where(t, open(t, w), "alpha")
	if got := nextIDs(v.Settle(Known{}).Next); got != "task_t1t1t1" {
		t.Errorf("next = %q", got)
	}
}

func TestWhereNotesHaveLFAndAreTrimmed(t *testing.T) {
	body := "\r\n\r\nFirst.\r\n\r\nSecond.\r\n\r\n"
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": "---\nid: " + iniA + "\ntitle: A\nslug: alpha\nstatus: active\ncreated: 2026-11-22\n---\n" + body,
	})
	x := open(t, w)
	want := "First.\n\nSecond."
	if got := where(t, x, "alpha").Notes; got != want {
		t.Errorf("notes = %q, want %q", got, want)
	}
}

// ---- Where: type sections ----

// sectionLine is a bill-of-materials line that is part of an initiative.
func sectionLine(id, title, ini, status string) string {
	return record(id, title, "status: "+status, "quantity: 1", "part_of: ["+ini+"]", "serves: []")
}

func TestWhereListsBomLinesUnderTheirHeading(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"initiative/" + iniB + ".md": initiative(iniB, "beta"),
		"bom-line/bom_c3c3c3.md":     sectionLine("bom_c3c3c3", "Regulator", iniA, "decide"),
		"bom-line/bom_a1a1a1.md":     sectionLine("bom_a1a1a1", "Level shifter", iniA, "have"),
		"bom-line/bom_b2b2b2.md":     sectionLine("bom_b2b2b2", "Capacitor", iniA, "need"),
		"bom-line/bom_d4d4d4.md":     sectionLine("bom_d4d4d4", "Elsewhere", iniB, "need"),
	})
	valid(t, w)
	x := open(t, w)
	v := where(t, x, "alpha")
	if len(v.ByType) != 1 || v.ByType[0].Heading != "bill of materials" {
		t.Fatalf("sections = %+v", v.ByType)
	}
	var got []string
	for _, r := range v.ByType[0].Records {
		got = append(got, r.ID+":"+r.Status)
	}
	if want := []string{"bom_a1a1a1:have", "bom_b2b2b2:need", "bom_c3c3c3:decide"}; !reflect.DeepEqual(got, want) {
		t.Errorf("records = %v, want %v", got, want)
	}
}

func TestWhereHasNoSectionForAnInitiativeWithNoLines(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "A task", iniA),
	})
	if v := where(t, open(t, w), "alpha"); len(v.ByType) != 0 {
		t.Errorf("sections = %+v, want none", v.ByType)
	}
}

func TestWhereOnARenamedRegistryReadsTheHeadingFromIt(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"shopping-row/bom_a1a1a1.md": record("bom_a1a1a1", "Level shifter", "status: need", "count: 1", "part_of: ["+iniA+"]", "serves: []"),
	})
	x, err := Open(w.Root, testws.RenamedRegistry(t), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { x.Close() })
	v := where(t, x, "alpha")
	if len(v.ByType) != 1 || v.ByType[0].Heading != "shopping" || ids(v.ByType[0].Records) != "bom_a1a1a1" {
		t.Errorf("sections = %+v, want one headed shopping", v.ByType)
	}
}

// ---- Where: spec ----

func TestWhereReadsTheSpec(t *testing.T) {
	rec := func(id, title, status, to string, lines ...string) string {
		return record(id, title, append([]string{"status: " + status, "part_of: [" + to + "]"}, lines...)...)
	}
	req := func(id, status, to string) string {
		return rec(id, "Req "+id, status, to, "statement: s "+id)
	}
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"initiative/" + iniB + ".md": initiative(iniB, "beta"),
		"prd/prd_b2b2b2.md":          rec("prd_b2b2b2", "PRD B", "accepted", iniA),
		"prd/prd_c3c3c3.md":          rec("prd_c3c3c3", "PRD C", "superseded", iniA),
		"requirement/req_r1r1r1.md":  req("req_r1r1r1", "accepted", "prd_b2b2b2"),
		"requirement/req_r2r2r2.md":  req("req_r2r2r2", "accepted", "prd_c3c3c3"),
		"requirement/req_r3r3r3.md":  rec("req_r3r3r3", "Req req_r3r3r3", "proposed", iniA, "statement: s req_r3r3r3", "mentions: [prd_b2b2b2]"),
		"requirement/req_r4r4r4.md":  req("req_r4r4r4", "accepted", "prd_b2b2b2"),
		"requirement/req_r5r5r5.md":  req("req_r5r5r5", "accepted", "prd_b2b2b2"),
		"requirement/req_r6r6r6.md":  req("req_r6r6r6", "superseded", "prd_b2b2b2"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "T1", iniA, "progress: todo", "implements: [req_r1r1r1]"),
		"task/task_t2t2t2.md":        record("task_t2t2t2", "T2", "status: rejected", "progress: todo", "part_of: "+iniA, "implements: [req_r4r4r4]"),
		"task/task_t3t3t3.md":        task("task_t3t3t3", "T3", iniB, "progress: done", "implements: [req_r5r5r5]"),
		"task/task_t4t4t4.md":        task("task_t4t4t4", "T4", iniA, "progress: todo", "implements: [req_r6r6r6]"),
		"task/task_t5t5t5.md":        task("task_t5t5t5", "T5", iniA, "progress: done"),
		"task/task_t6t6t6.md":        task("task_t6t6t6", "T6", iniA, "progress: todo", "implements: [req_r2r2r2, req_r3r3r3]"),
		"task/task_p1p1p1.md":        promotedTask("task_p1p1p1", "P1", iniA, "art_a1a1a1", "implements: [req_r1r1r1]"),
		"artifact/art_a1a1a1.md":     issue("art_a1a1a1", "https://github.com/o/r/issues/1"),
		"requirement/req_r7r7r7.md":  rec("req_r7r7r7", "Req r7", "accepted", iniB, "statement: s r7", "mentions: [prd_b2b2b2]"),
	})
	s := func(typ, id, title, status string) Summary {
		return Summary{ID: id, Type: typ, Title: title, Status: status, Path: "graph/" + typ + "/" + id + ".md"}
	}
	r := func(id, status string, accepted bool, on []string, implemented bool) SpecRequirement {
		return SpecRequirement{Summary: s("requirement", id, "Req "+id, status), Accepted: accepted, On: on, Implemented: implemented}
	}
	b := []string{"prd_b2b2b2"}
	wk := func(id, title string, work graph.Work, any bool) SpecWork {
		return SpecWork{Summary: s("task", id, title, "accepted"), Work: work, ImplementsAny: any}
	}
	want := &Spec{
		PRDs: []SpecPRD{{Summary: s("prd", "prd_b2b2b2", "PRD B", "accepted"), Accepted: true}},
		Requirements: []SpecRequirement{
			r("req_r1r1r1", "accepted", true, b, true),
			r("req_r3r3r3", "proposed", false, nil, true),
			r("req_r4r4r4", "accepted", true, b, false),
			r("req_r5r5r5", "accepted", true, b, true),
		},
		Works: []SpecWork{
			wk("task_p1p1p1", "P1", graph.WorkTracked, true),
			wk("task_t1t1t1", "T1", graph.WorkUnfinished, true),
			wk("task_t4t4t4", "T4", graph.WorkUnfinished, false),
			wk("task_t5t5t5", "T5", graph.WorkFinished, false),
			wk("task_t6t6t6", "T6", graph.WorkUnfinished, false),
		},
	}
	v := where(t, open(t, w), "alpha")
	if !reflect.DeepEqual(v.Spec, want) {
		t.Errorf("Spec = %+v\nwant %+v", v.Spec, want)
	}

	t.Run("no spec in the registry", func(t *testing.T) {
		reg := parseSchema(t, testws.SchemaWith(t, testws.Edits{Replace: map[string][]testws.Edit{"types.yaml": {{
			Old: "spec: {work: task}\n", New: ""}}}}))
		x, err := Open(w.Root, reg, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { x.Close() })
		if sp := where(t, x, "alpha").Spec; sp != nil {
			t.Errorf("Spec = %+v, want nil", sp)
		}
	})

	t.Run("only the spec's types count", func(t *testing.T) {
		reg := parseSchema(t, testws.SchemaWith(t, testws.Edits{Replace: map[string][]testws.Edit{"types.yaml": {{
			Old: "      amends: {to: [decision], propagates: false}\n",
			New: "      amends: {to: [decision], propagates: false}\n      implements: {to: [requirement], propagates: true}\n",
		}}}}))
		w := newWS(t, map[string]string{
			"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
			"prd/prd_b2b2b2.md":          rec("prd_b2b2b2", "PRD B", "accepted", iniA),
			"requirement/req_r1r1r1.md":  req("req_r1r1r1", "accepted", "prd_b2b2b2"),
			"decision/dec_x1x1x1.md":     rec("dec_x1x1x1", "X1", "accepted", iniA, "implements: [req_r1r1r1]"),
		})
		x, err := Open(w.Root, reg, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { x.Close() })
		sp := where(t, x, "alpha").Spec
		if len(sp.Requirements) != 1 || sp.Requirements[0].Implemented {
			t.Errorf("Spec = %+v, want a decision's implements not counted", sp)
		}
	})

	t.Run("the work type has another name", func(t *testing.T) {
		reg := parseSchema(t, testws.SchemaWith(t, testws.Edits{Moves: map[string]string{"task.json": "chore.json"}, Replace: map[string][]testws.Edit{"types.yaml": {
			{Old: "  task:\n    prefix: task", New: "  chore:\n    prefix: task"},
			{Old: "derived_from: {to: [task],", New: "derived_from: {to: [chore],"},
			{Old: "spec: {work: task}", New: "spec: {work: chore}"},
		}}}))
		put(t, w, "chore/task_c1c1c1.md", task("task_c1c1c1", "C1", iniA, "progress: todo", "implements: [req_r1r1r1]"))
		x, err := Open(w.Root, reg, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { x.Close() })
		sp := where(t, x, "alpha").Spec
		if sp == nil || len(sp.Works) != 1 || sp.Works[0].ID != "task_c1c1c1" {
			t.Errorf("Spec = %+v, want works read from the renamed work type", sp)
		}
	})
}

// ---- Where: loose ideas ----

// idea is an idea with a status, part of an initiative.
func idea(id, title, ini, status string) string {
	return record(id, title, "status: "+status, "part_of: ["+ini+"]")
}

// prdDrawingOn is a PRD with a status, part of an initiative, drawing on
// ideas.
func prdDrawingOn(id, ini, status string, ideas ...string) string {
	return withList(record(id, "PRD "+id, "status: "+status, "part_of: "+ini, "draws_on: ["+strings.Join(ideas, ", ")+"]"))
}

func TestWhereListsLooseIdeas(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"idea/idea_c2c2c2.md":        idea("idea_c2c2c2", "Second thought", iniA, "open"),
		"idea/idea_c1c1c1.md":        idea("idea_c1c1c1", "First thought", iniA, "open"),
	})
	valid(t, w)
	got := where(t, open(t, w), "alpha").Loose
	var titles []string
	for _, s := range got {
		titles = append(titles, s.ID+" "+s.Title)
	}
	if want := []string{"idea_c1c1c1 First thought", "idea_c2c2c2 Second thought"}; !reflect.DeepEqual(titles, want) {
		t.Errorf("loose = %v, want %v", titles, want)
	}
}

func TestWhereLeavesOutAnIdeaAPRDInForceLinks(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"initiative/" + iniB + ".md": initiative(iniB, "beta"),
		"idea/idea_c1c1c1.md":        idea("idea_c1c1c1", "Taken in", iniA, "open"),
		"idea/idea_c2c2c2.md":        idea("idea_c2c2c2", "Taken in elsewhere", iniA, "open"),
		"idea/idea_c3c3c3.md":        idea("idea_c3c3c3", "Loose", iniA, "open"),
		"prd/prd_p1p1p1.md":          prdDrawingOn("prd_p1p1p1", iniA, "proposed", "idea_c1c1c1"),
		"prd/prd_p2p2p2.md":          prdDrawingOn("prd_p2p2p2", iniB, "accepted", "idea_c2c2c2"),
	})
	valid(t, w)
	if got := ids(where(t, open(t, w), "alpha").Loose); got != "idea_c3c3c3" {
		t.Errorf("loose = %q, want only idea_c3c3c3", got)
	}
}

func TestWhereCountsAnIdeaLinkedOnlyByAPRDOutOfForceAsLoose(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"idea/idea_c1c1c1.md":        idea("idea_c1c1c1", "Freed", iniA, "open"),
		"idea/idea_c2c2c2.md":        idea("idea_c2c2c2", "Also freed", iniA, "open"),
		"prd/prd_p1p1p1.md":          prdDrawingOn("prd_p1p1p1", iniA, "superseded", "idea_c1c1c1"),
		"prd/prd_p2p2p2.md":          prdDrawingOn("prd_p2p2p2", iniA, "rejected", "idea_c2c2c2"),
	})
	valid(t, w)
	if got := ids(where(t, open(t, w), "alpha").Loose); got != "idea_c1c1c1 idea_c2c2c2" {
		t.Errorf("loose = %q, want both ideas", got)
	}
}

// Only the taking type's own edge takes an idea in: a PRD in force that only
// mentions the idea, and a task and question in force that mention it, leave
// it loose.
func TestWhereCountsAnIdeaLinkedByAnotherEdgeAsLoose(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"idea/idea_c1c1c1.md":        idea("idea_c1c1c1", "Mentioned by a PRD", iniA, "open"),
		"idea/idea_c2c2c2.md":        idea("idea_c2c2c2", "Mentioned by a task", iniA, "open"),
		"idea/idea_c3c3c3.md":        idea("idea_c3c3c3", "Mentioned by a question", iniA, "open"),
		"prd/prd_p1p1p1.md":          withList(record("prd_p1p1p1", "PRD", "status: accepted", "part_of: "+iniA, "mentions: [idea_c1c1c1]")),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "T1", iniA, "progress: todo", "mentions: [idea_c2c2c2]"),
		"question/q_q1q1q1.md":       question("q_q1q1q1", iniA, "mentions: [idea_c3c3c3]"),
	})
	valid(t, w)
	if got := ids(where(t, open(t, w), "alpha").Loose); got != "idea_c1c1c1 idea_c2c2c2 idea_c3c3c3" {
		t.Errorf("loose = %q, want all three ideas", got)
	}
}

// Only the taking type's records take an idea in: a task in force linking to
// the idea by an edge named like the PRD's leaves it loose.
func TestWhereCountsAnIdeaLinkedByAnotherTypeAsLoose(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"idea/idea_c1c1c1.md":        idea("idea_c1c1c1", "Drawn on by a task", iniA, "open"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "T1", iniA, "progress: todo", "draws_on: [idea_c1c1c1]"),
	})
	reg := parseSchema(t, testws.SchemaWith(t, testws.Edits{Replace: map[string][]testws.Edit{"types.yaml": {{
		Old: "      tracked_in: {to: [artifact], propagates: false}\n",
		New: "      tracked_in: {to: [artifact], propagates: false}\n      draws_on: {to: [idea], propagates: false}\n"}}}}))
	x, err := Open(w.Root, reg, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { x.Close() })
	if got := ids(where(t, x, "alpha").Loose); got != "idea_c1c1c1" {
		t.Errorf("loose = %q, want idea_c1c1c1", got)
	}
}

func TestWhereLeavesOutADroppedIdea(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"idea/idea_c1c1c1.md":        idea("idea_c1c1c1", "Dropped", iniA, "dropped"),
	})
	valid(t, w)
	if got := where(t, open(t, w), "alpha").Loose; len(got) != 0 {
		t.Errorf("loose = %+v, want none", got)
	}
}

func TestWhereLeavesOutAnotherInitiativesIdea(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"initiative/" + iniB + ".md": initiative(iniB, "beta"),
		"idea/idea_c1c1c1.md":        idea("idea_c1c1c1", "Beta's", iniB, "open"),
	})
	valid(t, w)
	x := open(t, w)
	if got := where(t, x, "alpha").Loose; len(got) != 0 {
		t.Errorf("alpha's loose = %+v, want none", got)
	}
	if got := ids(where(t, x, "beta").Loose); got != "idea_c1c1c1" {
		t.Errorf("beta's loose = %q, want idea_c1c1c1", got)
	}
}

// With no type declaring taken_in_by, where lists no loose ideas.
func TestWhereListsNoLooseIdeasWithoutTakenInBy(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"idea/idea_c1c1c1.md":        idea("idea_c1c1c1", "A thought", iniA, "open"),
	})
	reg := parseSchema(t, testws.SchemaWith(t, testws.Edits{Replace: map[string][]testws.Edit{"types.yaml": {{
		Old: "    taken_in_by: {type: prd, edge: draws_on}\n", New: ""}}}}))
	x, err := Open(w.Root, reg, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { x.Close() })
	if got := where(t, x, "alpha").Loose; got != nil {
		t.Errorf("loose = %+v, want nil", got)
	}
}

// ---- Where: open questions ----

// questionsWS has the five cases of open questions, in initiative alpha:
// q1 has nothing, q2 an accepted decision, q3 a held belief, q4 a leaning
// decision, q5 is dropped. A proposed decision also waits on q1, and a
// rejected one on q4.
func questionsWS() map[string]string {
	return map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"question/q_c1c1c1.md":       question("q_c1c1c1", iniA),
		"question/q_c2c2c2.md":       question("q_c2c2c2", iniA),
		"question/q_c3c3c3.md":       question("q_c3c3c3", iniA),
		"question/q_c4c4c4.md":       question("q_c4c4c4", iniA),
		"question/q_c5c5c5.md":       question("q_c5c5c5", iniA, "dropped: no longer matters"),
		"decision/dec_d2d2d2.md":     decision("dec_d2d2d2", iniA, "accepted", "q_c2c2c2"),
		"decision/dec_d4d4d4.md":     decision("dec_d4d4d4", iniA, "leaning", "q_c4c4c4"),
		"decision/dec_d5d5d5.md":     decision("dec_d5d5d5", iniA, "proposed", "q_c1c1c1"),
		"decision/dec_d6d6d6.md":     decision("dec_d6d6d6", iniA, "rejected", "q_c4c4c4"),
		"decision/dec_d8d8d8.md":     decision("dec_d8d8d8", iniA, "proposed", "q_c5c5c5"),
		"belief/bel_b3b3b3.md":       strings.NewReplacer("bel_7k3m9q", "bel_b3b3b3", "status: held", "status: held\nanswers: [q_c3c3c3]").Replace(testws.Belief),
	}
}

func TestWhereListsTheOpenQuestions(t *testing.T) {
	w := newWS(t, questionsWS())
	valid(t, w)
	v := where(t, open(t, w), "alpha")

	var got []string
	for _, q := range v.Open {
		got = append(got, q.ID+"<"+ids(q.Pending)+">")
	}
	want := []string{"q_c1c1c1<dec_d5d5d5>", "q_c4c4c4<dec_d4d4d4>"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("open = %v, want %v (q2, q3 and q5 are settled or dropped; a rejected decision isn't shown)", got, want)
	}
	if len(v.Open) == 2 && v.Open[1].Pending[0].Status != "leaning" {
		t.Errorf("q4's pending answer = %+v, want the leaning decision", v.Open[1].Pending[0])
	}
}

func TestSupersedingTheDecisionReopensTheQuestion(t *testing.T) {
	records := questionsWS()
	records["decision/dec_d7d7d7.md"] = record("dec_d7d7d7", "Replacement", "status: accepted", "part_of: "+iniA, "supersedes: [dec_d2d2d2]")
	w := newWS(t, records)
	view := func() *View { return where(t, open(t, w), "alpha") }
	for _, q := range view().Open {
		if q.ID == "q_c2c2c2" {
			t.Fatal("q2 is answered by an accepted decision, so it should not be open")
		}
	}
	edit(t, w, "decision/dec_d2d2d2.md", "status: accepted", "status: superseded")
	var found bool
	for _, q := range view().Open {
		found = found || q.ID == "q_c2c2c2"
	}
	if !found {
		t.Error("q2 should be open again once its decision is superseded by one that doesn't answer it")
	}
}

// ---- Where: membership and re-checks ----

func TestWhereFollowsPartOfThroughPRDAndPlan(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"belief/bel_b1b1b1.md":       belief("bel_b1b1b1", "held"),
		"prd/prd_p1p1p1.md":          withList(record("prd_p1p1p1", "A PRD", "status: accepted", "part_of: "+iniA), "- req_r1r1r1: do the thing"),
		"requirement/req_r1r1r1.md": `---
id: req_r1r1r1
title: A requirement
statement: do the thing
status: accepted
part_of: prd_p1p1p1
` + pinned("bel_b1b1b1") + `
created: 2026-11-22
---
`,
		"plan/plan_p2p2p2.md": record("plan_p2p2p2", "A plan", "status: accepted", "part_of: "+iniA),
		"step/step_s2s2s2.md": record("step_s2s2s2", "The second step", "part_of: plan_p2p2p2"),
		"step/step_s1s1s1.md": record("step_s1s1s1", "The first step", `part_of: {to: plan_p2p2p2, rev: 1, fp: "fp1:0000000000a1"}`),
		"task/task_t9t9t9.md": record("task_t9t9t9", "Outside", "status: accepted", pinned("bel_b1b1b1")),
	})
	valid(t, w)
	v := where(t, open(t, w), "alpha")
	var got []string
	for _, c := range v.Recheck {
		for _, l := range c.Links {
			got = append(got, c.Target.ID+" <- "+l.Other.ID+"."+l.Field)
		}
	}
	want := []string{"bel_b1b1b1 <- req_r1r1r1.relies_on", "plan_p2p2p2 <- step_s1s1s1.part_of"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("recheck = %v, want %v (a task that is part of no initiative isn't listed)", got, want)
	}
}

func TestRechecksAreScopedToEachInitiativesOwnRecords(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"initiative/" + iniB + ".md": initiative(iniB, "beta"),
		"belief/bel_b1b1b1.md":       belief("bel_b1b1b1", "held"),
		"belief/bel_b2b2b2.md":       belief("bel_b2b2b2", "held"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "Alpha's", iniA, pinned("bel_b1b1b1")),
		"task/task_t2t2t2.md":        task("task_t2t2t2", "Beta's", iniB, pinned("bel_b1b1b1")),
	})
	valid(t, w)
	x := open(t, w)
	for _, c := range []struct{ ini, task string }{{"alpha", "task_t1t1t1"}, {"beta", "task_t2t2t2"}} {
		v := where(t, x, c.ini)
		if len(v.Recheck) != 1 {
			t.Fatalf("%s: recheck = %+v, want one change", c.ini, v.Recheck)
		}
		ch := v.Recheck[0]
		if ch.Target.ID != "bel_b1b1b1" || ch.Revision != 2 || len(ch.Links) != 1 {
			t.Fatalf("%s: change = %+v", c.ini, ch)
		}
		l := ch.Links[0]
		if l.Other.ID != c.task || l.Field != "relies_on" || !l.Concerns.Has(graph.Stale) || l.Concerns.Has(graph.Reopens) || l.Pin == nil || l.Pin.Rev != 1 {
			t.Errorf("%s: link = %+v", c.ini, l)
		}
		for _, other := range v.Recheck {
			if other.Target.ID == "bel_b2b2b2" {
				t.Errorf("%s lists a belief nothing relies on", c.ini)
			}
		}
	}
}

func TestRecheckShowsALinkThatReopens(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"belief/bel_b1b1b1.md":       belief("bel_b1b1b1", "incorrect"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "Relies", iniA, "relies_on: [bel_b1b1b1]"),
	})
	valid(t, w)
	v := where(t, open(t, w), "alpha")
	if len(v.Recheck) != 1 || len(v.Recheck[0].Links) != 1 {
		t.Fatalf("recheck = %+v", v.Recheck)
	}
	if l := v.Recheck[0].Links[0]; !l.Concerns.Has(graph.Reopens) || l.Concerns.Has(graph.Stale) {
		t.Errorf("link = %+v, want reopens and not stale", l)
	}
}

func TestEveryListInTheViewIsSortedByID(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"belief/bel_b1b1b1.md":       belief("bel_b1b1b1", "held"),
		"belief/bel_b2b2b2.md":       belief("bel_b2b2b2", "held"),
		"task/task_t3t3t3.md":        task("task_t3t3t3", "Z", iniA, "progress: in_progress", pinned("bel_b2b2b2")),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "Y", iniA, "progress: in_progress", pinned("bel_b2b2b2")),
		"task/task_t2t2t2.md":        task("task_t2t2t2", "X", iniA, "progress: in_progress", pinned("bel_b1b1b1")),
		"task/task_w3w3w3.md":        task("task_w3w3w3", "W3", iniA, "progress: todo", "blocked_by: [task_t2t2t2, task_t1t1t1]"),
		"task/task_w1w1w1.md":        task("task_w1w1w1", "W1", iniA, "progress: blocked", "blocked_by: [task_t2t2t2, task_t1t1t1]"),
		"task/task_w2w2w2.md":        task("task_w2w2w2", "W2", iniA, "progress: todo", "blocked_by: [task_t2t2t2, task_t1t1t1]"),
	})
	v := where(t, open(t, w), "alpha")
	if got := ids(v.InProgress); got != "task_t1t1t1 task_t2t2t2 task_t3t3t3" {
		t.Errorf("in progress = %q", got)
	}
	if len(v.Waiting) != 3 {
		t.Fatalf("waiting = %+v, want three", v.Waiting)
	}
	for i, w := range v.Waiting {
		if got, want := w.Task.ID, []string{"task_w1w1w1", "task_w2w2w2", "task_w3w3w3"}[i]; got != want {
			t.Errorf("waiting[%d] = %s, want %s", i, got, want)
		}
		if got := blockerIDs(w.By); got != "task_t1t1t1 task_t2t2t2" {
			t.Errorf("%s waits on %q, want sorted by ID", w.Task.ID, got)
		}
	}
	rel := v.Settle(Known{})
	if got := blockedIDs(rel.Blocked); got != "task_w1w1w1 task_w2w2w2 task_w3w3w3" {
		t.Errorf("blocked = %q", got)
	}
	for _, b := range rel.Blocked {
		if got := judgedIDs(b.By); got != "task_t1t1t1 task_t2t2t2" {
			t.Errorf("%s by = %q", b.Task.ID, got)
		}
	}
	if len(rel.Next) != 0 {
		t.Errorf("next = %+v, want none", rel.Next)
	}
	if len(v.Recheck) != 2 || v.Recheck[0].Target.ID != "bel_b1b1b1" || v.Recheck[1].Target.ID != "bel_b2b2b2" {
		t.Fatalf("recheck = %+v", v.Recheck)
	}
	if l := v.Recheck[1].Links; len(l) != 2 || l[0].Other.ID != "task_t1t1t1" || l[1].Other.ID != "task_t3t3t3" {
		t.Errorf("links = %+v, want sorted by source", l)
	}
}

// ---- lookup ----

func TestWhereTakesASlugAnIDOrAnAlias(t *testing.T) {
	w := newWS(t, map[string]string{"initiative/" + iniA + ".md": initiative(iniA, "alpha")})
	x := open(t, w)
	for _, name := range []string{"alpha", iniA, "alpha-alias"} {
		if v := where(t, x, name); v.Initiative.ID != iniA || v.Slug != "alpha" {
			t.Errorf("Where(%s) = %+v", name, v)
		}
	}
}

func TestWhereSuggestsTheNearestSlugOrID(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "robust-validate"),
		"initiative/" + iniB + ".md": initiative(iniB, "generated-pages"),
	})
	x := open(t, w)
	for name, want := range map[string]string{"robust-validat": "robust-validate", "ini_a1b2c4": iniA} {
		_, err := x.Where(name)
		var nf *NotFoundError
		if !errors.Is(err, ErrNotFound) || !errors.As(err, &nf) {
			t.Fatalf("Where(%s) = %v, want a not found error", name, err)
		}
		if len(nf.Close) == 0 || nf.Close[0] != want {
			t.Errorf("Where(%s) suggests %v, want %s first", name, nf.Close, want)
		}
		if !strings.Contains(err.Error(), want) {
			t.Errorf("message %q doesn't name %s", err, want)
		}
	}
}

func TestWhereRefusesARecordThatIsNotAnInitiative(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "A task", iniA),
		"decision/dec_d2d2d2.md":     decision("dec_d2d2d2", iniA, "accepted", ""),
	})
	x := open(t, w)
	for id, want := range map[string]string{
		"task_t1t1t1": "task_t1t1t1 is a task, not an initiative",
		"dec_d2d2d2":  "dec_d2d2d2 is a decision, not an initiative",
	} {
		_, err := x.Where(id)
		var ni *NotInitiativeError
		if !errors.As(err, &ni) || err.Error() != want {
			t.Errorf("Where(%s) = %v, want %q", id, err, want)
		}
	}
}

func TestASharedSlugIsAnErrorNamingBoth(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "same"),
		"initiative/" + iniB + ".md": initiative(iniB, "same"),
	})
	x := open(t, w)
	for name, call := range map[string]func() error{
		"Where":    func() error { _, err := x.Where("same"); return err },
		"Overview": func() error { _, err := x.Overview("same"); return err },
	} {
		err := call()
		var d *DuplicateSlugError
		if !errors.As(err, &d) || !strings.Contains(err.Error(), iniA) || !strings.Contains(err.Error(), iniB) {
			t.Errorf("%s = %v, want a DuplicateSlugError naming %s and %s", name, err, iniA, iniB)
		}
	}
	if v := where(t, x, iniB); v.Initiative.ID != iniB {
		t.Errorf("the ID still names one: %+v", v)
	}
}

func TestInitiativesAreListedByID(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniB + ".md": initiative(iniB, "beta"),
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "A task", iniA),
	})
	got, err := open(t, w).Initiatives()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != iniA || got[1].ID != iniB || got[0].Type != "initiative" || got[0].Title != "Initiative alpha" {
		t.Fatalf("Initiatives = %+v", got)
	}
	if got[0].Slug != "alpha" || got[1].Slug != "beta" {
		t.Errorf("slugs = %q, %q", got[0].Slug, got[1].Slug)
	}
}

func TestAnInitiativeWithNoSlugIsNotFoundByAnEmptyName(t *testing.T) {
	w := newWS(t, map[string]string{"initiative/" + iniA + ".md": record(iniA, "No slug", "status: active")})
	x := open(t, w)
	for name, call := range map[string]func() error{
		"Where":    func() error { _, err := x.Where(""); return err },
		"Overview": func() error { _, err := x.Overview(""); return err },
	} {
		if err := call(); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s(\"\") = %v, want a not-found error", name, err)
		}
	}
	got, err := x.Initiatives()
	if err != nil || len(got) != 1 || got[0].Slug != "" {
		t.Errorf("Initiatives = %+v, %v", got, err)
	}
}

// ---- Overview ----

func TestOverviewSortsEntriesByTitleIgnoringCaseThenID(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "banana", iniA),
		"task/task_t2t2t2.md":        task("task_t2t2t2", "Apple", iniA),
		"task/task_t3t3t3.md":        task("task_t3t3t3", "cherry", iniA),
		"task/task_t4t4t4.md":        task("task_t4t4t4", "Banana", iniA),
	})
	o, err := open(t, w).Overview("alpha")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range o.Tasks {
		got = append(got, e.ID)
	}
	if want := "task_t2t2t2 task_t1t1t1 task_t4t4t4 task_t3t3t3"; strings.Join(got, " ") != want {
		t.Errorf("tasks = %v, want %s", got, want)
	}
}

func TestOverviewSortsTitlesIgnoringCaseBeyondASCII(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "éclair", iniA),
		"task/task_t2t2t2.md":        task("task_t2t2t2", "Éclair", iniA),
		"task/task_t3t3t3.md":        task("task_t3t3t3", "eagle", iniA),
		"task/task_t4t4t4.md":        task("task_t4t4t4", "Echo", iniA),
	})
	o, err := open(t, w).Overview("alpha")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range o.Tasks {
		got = append(got, e.ID)
	}
	if want := "task_t3t3t3 task_t4t4t4 task_t1t1t1 task_t2t2t2"; strings.Join(got, " ") != want {
		t.Errorf("tasks = %v, want %s", got, want)
	}
}

func TestOverviewHoldsWhatTheREADMEShows(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": record(iniA, "Make it robust",
			"slug: alpha", "status: active", "purpose: it should cope",
			"goals:", "  - First goal", "  - Second goal"),
		"prd/prd_p1p1p1.md":          withList(record("prd_p1p1p1", "The PRD", "status: leaning", "part_of: "+iniA)),
		"task/task_t3t3t3.md":        task("task_t3t3t3", "Same title", iniA, "progress: done"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "Same title", iniA, "progress: in_progress"),
		"task/task_t2t2t2.md":        task("task_t2t2t2", "Another", iniA),
		"task/task_t4t4t4.md":        task("task_t4t4t4", "Elsewhere", iniB),
		"initiative/" + iniB + ".md": initiative(iniB, "beta"),
	})
	valid(t, w)
	o, err := open(t, w).Overview("alpha")
	if err != nil {
		t.Fatal(err)
	}
	if o.Initiative.ID != iniA || o.Initiative.Title != "Make it robust" || o.Slug != "alpha" || o.Purpose != "it should cope" {
		t.Errorf("header = %+v", o)
	}
	if o.Initiative.Path != "graph/initiative/"+iniA+".md" {
		t.Errorf("path %q", o.Initiative.Path)
	}
	if !reflect.DeepEqual(o.Goals, []string{"First goal", "Second goal"}) {
		t.Errorf("goals = %v", o.Goals)
	}
	if len(o.PRDs) != 1 || o.PRDs[0].Path != "graph/prd/prd_p1p1p1.md" || o.PRDs[0].Status != "leaning" || o.PRDs[0].Progress != "" {
		t.Errorf("prds = %+v", o.PRDs)
	}
	var tasks []string
	for _, e := range o.Tasks {
		tasks = append(tasks, e.ID+":"+e.Progress)
	}
	want := []string{"task_t2t2t2:todo", "task_t1t1t1:in_progress", "task_t3t3t3:done"}
	if !reflect.DeepEqual(tasks, want) {
		t.Errorf("tasks = %v, want %v (by title, then ID; another initiative's task left out)", tasks, want)
	}
}

func TestOverviewListsPromotedTasksAmongTheTasks(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"artifact/art_a1a1a1.md":     issue("art_a1a1a1", "https://github.com/o/r/issues/1"),
		"artifact/art_a2a2a2.md":     issue("art_a2a2a2", "https://github.com/o/r/issues/2"),
		"task/task_p1p1p1.md":        promotedTask("task_p1p1p1", "Zeta", iniA, "art_a1a1a1"),
		"task/task_p2p2p2.md":        promotedTask("task_p2p2p2", "Alpha", iniA, "art_a2a2a2"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "Local", iniA, "progress: todo"),
	})
	o, err := open(t, w).Overview("alpha")
	require.NoError(t, err)
	want := []Tracked{
		{Task: Summary{ID: "task_p2p2p2", Type: "task", Title: "Alpha", Status: "accepted", Path: "graph/task/task_p2p2p2.md"}, URL: "https://github.com/o/r/issues/2", Artifact: "art_a2a2a2"},
		{Task: Summary{ID: "task_p1p1p1", Type: "task", Title: "Zeta", Status: "accepted", Path: "graph/task/task_p1p1p1.md"}, URL: "https://github.com/o/r/issues/1", Artifact: "art_a1a1a1"},
	}
	require.Equal(t, []string{"task_p2p2p2", "task_t1t1t1", "task_p1p1p1"}, entryIDs(o.Tasks))
	assert.Equal(t, want[0], *o.Tasks[0].Tracked)
	assert.Nil(t, o.Tasks[1].Tracked)
	assert.Equal(t, want[1], *o.Tasks[2].Tracked)
}

func TestOverviewSaysWhichListedTaskWaitsOnWhich(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"initiative/" + iniB + ".md": initiative(iniB, "beta"),
		"question/q_c1c1c1.md":       record("q_c1c1c1", "Which engine", "status: open", "part_of: "+iniA),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "Zeta", iniA, "aliases: [T-1]", "blocked_by: [task_t1t1t1, q_c1c1c1]", "mentions: [task_t2t2t2]"),
		"task/task_t2t2t2.md":        task("task_t2t2t2", "Yoke", iniA, "blocked_by: [task_t1t1t1, T-1]"),
		"task/task_t3t3t3.md":        task("task_t3t3t3", "Alpha", iniA, "progress: done", "blocked_by: [task_t2t2t2, task_t1t1t1]"),
		"task/task_r1r1r1.md":        record("task_r1r1r1", "Rejected", "status: rejected", "part_of: "+iniA, "blocked_by: [task_t1t1t1]"),
		"task/task_u1u1u1.md":        task("task_u1u1u1", "Elsewhere", iniB, "blocked_by: [task_t1t1t1]"),
	})
	o, err := open(t, w).Overview("alpha")
	require.NoError(t, err)
	assert.Equal(t, []TaskOrder{
		{Task: "task_t2t2t2", After: "task_t1t1t1"},
		{Task: "task_t3t3t3", After: "task_t1t1t1"},
		{Task: "task_t3t3t3", After: "task_t2t2t2"},
	}, o.Order)
}

func TestOverviewListsTheInitiativesIdeas(t *testing.T) {
	idea := func(id, title, ini string) string {
		return record(id, title, "status: open", "part_of: "+ini)
	}
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"initiative/" + iniB + ".md": initiative(iniB, "beta"),
		"idea/idea_d1d1d1.md":        idea("idea_d1d1d1", "banana", iniA),
		"idea/idea_d2d2d2.md":        idea("idea_d2d2d2", "Apple", iniA),
		"idea/idea_d3d3d3.md":        idea("idea_d3d3d3", "Elsewhere", iniB),
	})
	o, err := open(t, w).Overview("alpha")
	require.NoError(t, err)
	assert.Equal(t, []string{"idea_d2d2d2", "idea_d1d1d1"}, entryIDs(o.Ideas))
}

func TestOverviewLeavesOutRecordsNotInForce(t *testing.T) {
	part := "part_of: " + iniA
	rejected := strings.Replace(promotedTask("task_p1p1p1", "Promoted", iniA, "art_a1a1a1"), "status: accepted", "status: rejected", 1)
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"idea/idea_d1d1d1.md":        record("idea_d1d1d1", "Dropped", "status: dropped", part),
		"prd/prd_p1p1p1.md":          record("prd_p1p1p1", "Old", "status: superseded", part),
		"prd/prd_p2p2p2.md":          record("prd_p2p2p2", "New", "status: proposed", part),
		"task/task_t1t1t1.md":        record("task_t1t1t1", "Rejected", "status: rejected", part),
		"task/task_t2t2t2.md":        record("task_t2t2t2", "Deprecated", "status: deprecated", part),
		"task/task_t3t3t3.md":        task("task_t3t3t3", "Live", iniA),
		"artifact/art_a1a1a1.md":     issue("art_a1a1a1", "https://github.com/o/r/issues/1"),
		"task/task_p1p1p1.md":        rejected,
	})
	o, err := open(t, w).Overview("alpha")
	require.NoError(t, err)
	assert.Empty(t, o.Ideas)
	assert.Equal(t, []string{"prd_p2p2p2"}, entryIDs(o.PRDs))
	assert.Equal(t, []string{"task_t3t3t3"}, entryIDs(o.Tasks))
}

func TestOverviewListsTheBOMLinesStillToDecideFirst(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"initiative/" + iniB + ".md": initiative(iniB, "beta"),
		"bom-line/bom_a1a1a1.md":     sectionLine("bom_a1a1a1", "banana", iniA, "have"),
		"bom-line/bom_b2b2b2.md":     sectionLine("bom_b2b2b2", "Apple", iniA, "need"),
		"bom-line/bom_c3c3c3.md":     sectionLine("bom_c3c3c3", "Zener", iniA, "decide"),
		"bom-line/bom_d4d4d4.md":     sectionLine("bom_d4d4d4", "Yoke", iniA, "decide"),
		"bom-line/bom_e5e5e5.md":     sectionLine("bom_e5e5e5", "Elsewhere", iniB, "decide"),
	})
	o, err := open(t, w).Overview("alpha")
	require.NoError(t, err)
	var ids []string
	for _, l := range o.BOM {
		ids = append(ids, l.ID)
	}
	assert.Equal(t, []string{"bom_d4d4d4", "bom_c3c3c3", "bom_b2b2b2", "bom_a1a1a1"}, ids)
}

func TestOverviewNamesTheFirstOfABOMLinesSelectedParts(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"part/part_a1a1a1.md":        record("part_a1a1a1", "Buffer", "lifecycle: active"),
		"part/part_b1b1b1.md":        record("part_b1b1b1", "Quad buffer", "lifecycle: active"),
		"part/part_c1c1c1.md":        record("part_c1c1c1", "Slow buffer", "lifecycle: active"),
		"bom-line/bom_a1a1a1.md": record("bom_a1a1a1", "Level shifter", "status: need", "quantity: 2", "part_of: "+iniA,
			`candidates:
  - {id: c3, title: Too slow, part: part_c1c1c1, status: set_aside}
  - {id: c2, title: Quad version, part: part_b1b1b1, status: selected}
  - {id: c1, title: Fits and in stock, part: part_a1a1a1, status: selected}`),
		"bom-line/bom_b2b2b2.md": record("bom_b2b2b2", "Search box", "status: decide", "quantity: 1", "part_of: "+iniA,
			`candidates:
  - {id: c1, title: Not chosen yet, part: part_a1a1a1, status: candidate}`),
	})
	o, err := open(t, w).Overview("alpha")
	require.NoError(t, err)
	require.Len(t, o.BOM, 2)
	assert.Equal(t, "bom_b2b2b2", o.BOM[0].ID)
	assert.Nil(t, o.BOM[0].Part, "no candidate is selected")
	assert.Equal(t, "2", o.BOM[1].Quantity)
	assert.Equal(t, &Summary{ID: "part_b1b1b1", Type: "part", Title: "Quad buffer", Status: "active", Path: "graph/part/part_b1b1b1.md"}, o.BOM[1].Part)
}

// entryIDs returns the IDs of the entries, in order.
func entryIDs(es []PageEntry) []string {
	var ids []string
	for _, e := range es {
		ids = append(ids, e.ID)
	}
	return ids
}

func TestOverviewListsFindingsFromTheInitiativesSessionsOrThatMentionIt(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"initiative/" + iniB + ".md": initiative(iniB, "beta"),
		"activity/actv_a1a1a1.md":    record("actv_a1a1a1", "Session one", "started_at: 2026-11-22", "part_of: "+iniA),
		"activity/actv_b2b2b2.md":    record("actv_b2b2b2", "Session two", "started_at: 2026-11-22", "part_of: "+iniB),
		"finding/fnd_f1f1f1.md":      record("fnd_f1f1f1", "banana", "generated_by: [actv_a1a1a1]"),
		"finding/fnd_f2f2f2.md":      record("fnd_f2f2f2", "Apple", "generated_by: [actv_a1a1a1]", "mentions: ["+iniA+", alpha-alias]"),
		"finding/fnd_f3f3f3.md":      record("fnd_f3f3f3", "Elsewhere", "generated_by: [actv_b2b2b2]", "mentions: ["+iniB+"]"),
		"finding/fnd_f4f4f4.md":      record("fnd_f4f4f4", "Loose"),
		"finding/fnd_f5f5f5.md":      record("fnd_f5f5f5", "Cherry", "generated_by: [actv_b2b2b2]", "mentions: ["+iniA+"]"),
		"evidence/ev_e1e1e1.md":      record("ev_e1e1e1", "Seen", "observed_at: 2026-11-22", "from: [who_k1m2n3]", "generated_by: [actv_a1a1a1]", "mentions: ["+iniA+"]"),
		"actor/who_k1m2n3.md":        record("who_k1m2n3", "Zed", "kind: person"),
	})
	x := open(t, w)
	o, err := x.Overview("alpha")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range o.Findings {
		got = append(got, e.ID+":"+e.Status+":"+e.Path)
	}
	want := []string{"fnd_f2f2f2::graph/finding/fnd_f2f2f2.md", "fnd_f1f1f1::graph/finding/fnd_f1f1f1.md", "fnd_f5f5f5::graph/finding/fnd_f5f5f5.md"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("findings = %v, want %v (by title, each once, no status; evidence, another initiative's finding that doesn't mention this one and an unattached finding left out)", got, want)
	}
	var rows int
	if err := x.db.QueryRow(`SELECT count(*) FROM produced WHERE initiative = ?`, iniA).Scan(&rows); err != nil || rows != 3 {
		t.Errorf("produced rows for %s = %d, %v; want 3 (two findings and the evidence)", iniA, rows, err)
	}
}

func TestOverviewOfAnUnknownSlug(t *testing.T) {
	w := newWS(t, map[string]string{"initiative/" + iniA + ".md": initiative(iniA, "alpha")})
	_, err := open(t, w).Overview("alpa")
	var nf *NotFoundError
	if !errors.As(err, &nf) || len(nf.Close) == 0 || nf.Close[0] != "alpha" {
		t.Errorf("Overview(alpa) = %v", err)
	}
}

func TestOverviewWithNoGoalsHasAnEmptyList(t *testing.T) {
	w := newWS(t, map[string]string{"initiative/" + iniA + ".md": initiative(iniA, "alpha")})
	o, err := open(t, w).Overview("alpha")
	if err != nil || o.Goals == nil || len(o.Goals) != 0 {
		t.Errorf("Overview = %+v, %v", o, err)
	}
}

// ---- stable ----

func TestWhereAndOverviewAreEqualAcrossTwoBuilds(t *testing.T) {
	records := questionsWS()
	records["task/task_t1t1t1.md"] = task("task_t1t1t1", "Working", iniA, "progress: blocked", "blocked_by: [q_c1c1c1]")
	records["belief/bel_b1b1b1.md"] = belief("bel_b1b1b1", "held")
	records["task/task_t2t2t2.md"] = task("task_t2t2t2", "Relies", iniA, pinned("bel_b1b1b1"))
	w := newWS(t, records)

	read := func() (*View, *Overview) {
		x := open(t, w)
		o, err := x.Overview("alpha")
		if err != nil {
			t.Fatal(err)
		}
		return where(t, x, "alpha"), o
	}
	v1, o1 := read()
	removeAll(t, w.Root)
	v2, o2 := read()
	if !reflect.DeepEqual(v1, v2) || !reflect.DeepEqual(o1, o2) {
		t.Errorf("two builds differ:\n%+v\n%+v\n%+v\n%+v", v1, v2, o1, o2)
	}
	if len(v1.Open) == 0 || len(v1.Waiting) == 0 || len(v1.Recheck) == 0 {
		t.Errorf("the scenario should fill every section: %+v", v1)
	}
}

// valid fails the test when the workspace's records have errors, so a
// test can't pass by reading records the schema rejects.
func valid(t *testing.T, w *testws.Workspace) {
	t.Helper()
	res, err := check.Run(w.Root, coretypes.Registry(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if errs, _ := res.Diagnostics.Count(); errs != 0 {
		t.Fatalf("the records have errors: %v", res.Diagnostics)
	}
}

// ---- Where: orphaned and doubted links, pending answers ----

// recheckOf lists the re-check entries of an initiative as
// "target <- source.field (flags)".
func recheckOf(v *View) []string {
	var got []string
	for _, c := range v.Recheck {
		for _, l := range c.Links {
			var flags []string
			for flag, on := range map[string]bool{"stale": l.Concerns.Has(graph.Stale), "reopens": l.Concerns.Has(graph.Reopens), "orphaned": l.Concerns.Has(graph.Orphaned), "doubted": l.Concerns.Has(graph.Doubted)} {
				if on {
					flags = append(flags, flag)
				}
			}
			slices.Sort(flags)
			got = append(got, c.Target.ID+" <- "+l.Other.ID+"."+l.Field+" ("+strings.Join(flags, ",")+")")
		}
	}
	return got
}

func TestAcceptedTaskOnAWithdrawnBeliefNeedsARecheck(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"belief/bel_b1b1b1.md":       belief("bel_b1b1b1", "withdrawn"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "Relies", iniA, "relies_on: [bel_b1b1b1]"),
		"task/task_t2t2t2.md":        record("task_t2t2t2", "Rejected", "status: rejected", "part_of: "+iniA, "relies_on: [bel_b1b1b1]"),
	})
	valid(t, w)
	x := open(t, w)
	got, want := recheckOf(where(t, x, "alpha")), []string{"bel_b1b1b1 <- task_t1t1t1.relies_on (orphaned)"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("recheck = %v, want %v (a rejected task is no longer in force)", got, want)
	}
	if r, err := x.Reopened(); err != nil || len(r) != 0 {
		t.Errorf("Reopened = %+v, %v; a withdrawn belief reopens nothing", r, err)
	}
	stale, err := x.Stale()
	if err != nil || len(stale) != 1 || len(stale[0].Links) != 1 || stale[0].Links[0].Other.ID != "task_t1t1t1" || !stale[0].Links[0].Concerns.Has(graph.Orphaned) {
		t.Errorf("Stale = %+v, %v", stale, err)
	}
}

func TestPlanDerivedFromASupersededTaskNeedsARecheck(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"task/task_t1t1t1.md":        record("task_t1t1t1", "Old", "status: superseded", "part_of: "+iniA),
		"plan/plan_p1p1p1.md":        record("plan_p1p1p1", "Live", "status: accepted", "part_of: "+iniA, "derived_from: [task_t1t1t1]"),
		"plan/plan_p2p2p2.md":        record("plan_p2p2p2", "Dead", "status: rejected", "part_of: "+iniA, "derived_from: [task_t1t1t1]"),
	})
	got, want := recheckOf(where(t, open(t, w), "alpha")), []string{"task_t1t1t1 <- plan_p1p1p1.derived_from (orphaned)"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("recheck = %v, want %v", got, want)
	}
}

// doubtWS has an accepted decision of the initiative relying on a held
// belief with one support link, and evidence that can doubt it.
func doubtWS(extra map[string]string) map[string]string {
	records := map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"belief/bel_b1b1b1.md": record("bel_b1b1b1", "Belief", "claim: it is so", "status: held", "asserted_by: agent",
			"support: [{id: s1, evidence: ev_e1e1e1, direction: supports}]"),
		"evidence/ev_e1e1e1.md":  record("ev_e1e1e1", "Old", "observed_at: 2026-11-22T10:00:00Z", "from: []"),
		"decision/dec_d1d1d1.md": record("dec_d1d1d1", "Dec", "status: accepted", "part_of: "+iniA, "relies_on: [bel_b1b1b1]"),
	}
	for k, v := range extra {
		records[k] = v
	}
	return records
}

func TestBeliefWithDoubtedSupportNeedsARecheck(t *testing.T) {
	want := []string{"bel_b1b1b1 <- dec_d1d1d1.relies_on (doubted)"}
	cases := map[string]map[string]string{
		"undermined evidence": {"evidence/ev_e2e2e2.md": record("ev_e2e2e2", "New", "observed_at: 2026-11-23T10:00:00Z", "from: []", "undermines: [ev_e1e1e1]")},
		"undercut link":       {"evidence/ev_e2e2e2.md": record("ev_e2e2e2", "New", "observed_at: 2026-11-23T10:00:00Z", "from: []", "undercuts: [bel_b1b1b1/s1]")},
	}
	for name, extra := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWS(t, doubtWS(extra))
			if got := recheckOf(where(t, open(t, w), "alpha")); !reflect.DeepEqual(got, want) {
				t.Errorf("recheck = %v, want %v", got, want)
			}
			edit(t, w, "belief/bel_b1b1b1.md", "support: [{id: s1, evidence: ev_e1e1e1, direction: supports}]", "support: []")
			if got := recheckOf(where(t, open(t, w), "alpha")); len(got) != 0 {
				t.Errorf("after removing the link, recheck = %v", got)
			}
		})
	}
	t.Run("status change", func(t *testing.T) {
		w := newWS(t, doubtWS(map[string]string{"evidence/ev_e2e2e2.md": record("ev_e2e2e2", "New", "observed_at: 2026-11-23T10:00:00Z", "from: []", "undermines: [ev_e1e1e1]")}))
		edit(t, w, "belief/bel_b1b1b1.md", "status: held", "status: insufficient")
		for _, s := range recheckOf(where(t, open(t, w), "alpha")) {
			if strings.Contains(s, "doubted") {
				t.Errorf("a fallen belief is settled, not doubted: %v", s)
			}
		}
	})
}

func TestQuestionWithAHeldBeliefAndAPendingAnswerStaysOpen(t *testing.T) {
	records := questionsWS()
	records["decision/dec_d3d3d3.md"] = decision("dec_d3d3d3", iniA, "proposed", "q_c3c3c3")
	w := newWS(t, records)
	var got string
	for _, q := range where(t, open(t, w), "alpha").Open {
		if q.ID == "q_c3c3c3" {
			got = ids(q.Pending)
		}
	}
	if got != "dec_d3d3d3" {
		t.Errorf("q3's pending answers = %q, want dec_d3d3d3 (the held belief settles it, but the decision still waits)", got)
	}
}

// A task whose tracked_in link leads nowhere is still promoted, as the graph
// says (Node.Tracked); where and the overview must agree with it.
func TestPromotedAgreesWithTheGraphWhenTheLinkLeadsNowhere(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"task/task_p1p1p1.md":        promotedTask("task_p1p1p1", "Lost", iniA, "art_zzzzzz"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "Local", iniA, "progress: todo"),
	})
	x := open(t, w)
	v := where(t, x, "alpha")
	if got := promotedIDs(v.Tracked); got != "task_p1p1p1" {
		t.Errorf("where: promoted = %q, want task_p1p1p1", got)
	}
	o, err := x.Overview("alpha")
	require.NoError(t, err)
	require.Equal(t, []string{"task_t1t1t1", "task_p1p1p1"}, entryIDs(o.Tasks))
	assert.Nil(t, o.Tasks[0].Tracked)
	assert.NotNil(t, o.Tasks[1].Tracked)
}

// withTrackedBy makes the named types track by the edges given, for the
// test's length. The registry is shared, so the types are restored after.
func withTrackedBy(t *testing.T, edges map[string]string) {
	t.Helper()
	for name, edge := range edges {
		ty, err := coretypes.Registry().Find(name)
		if err != nil {
			t.Fatal(err)
		}
		old := ty.TrackedBy
		ty.TrackedBy = edge
		t.Cleanup(func() { ty.TrackedBy = old })
	}
}

// TestPromotedUrlComesFromTheTypesOwnTrackingEdge makes another type track by
// blocked_by, which a task's links list before tracked_in. A task with a
// blocked_by link to one issue and a tracked_in link to another gets the url
// of the tracked_in one, since blocked_by tracks nothing for a task.
func TestPromotedUrlComesFromTheTypesOwnTrackingEdge(t *testing.T) {
	withTrackedBy(t, map[string]string{"finding": "blocked_by"})
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"artifact/art_a1a1a1.md":     issue("art_a1a1a1", "https://github.com/o/r/issues/1"),
		"artifact/art_b2b2b2.md":     issue("art_b2b2b2", "https://github.com/o/r/issues/2"),
		"task/task_p1p1p1.md": "---\nid: task_p1p1p1\ntitle: Promoted\nstatus: accepted\npart_of: " + iniA +
			"\nblocked_by: [art_a1a1a1]\ntracked_in: [art_b2b2b2]\ncreated: 2026-11-22\n---\n\nSee the issue.\n",
	})
	x := open(t, w)
	v := where(t, x, "alpha")
	if len(v.Tracked) != 1 || v.Tracked[0].URL != "https://github.com/o/r/issues/2" {
		t.Errorf("promoted = %+v, want the url of the tracked_in issue", v.Tracked)
	}
}

// With no type tracking anything, nothing is promoted and no url is looked up.
func TestPromotedWithNoTrackingTypeHasNoUrl(t *testing.T) {
	withTrackedBy(t, map[string]string{"task": ""})
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"artifact/art_a1a1a1.md":     issue("art_a1a1a1", "https://github.com/o/r/issues/1"),
		"task/task_p1p1p1.md":        promotedTask("task_p1p1p1", "Promoted", iniA, "art_a1a1a1", "progress: todo"),
	})
	v := where(t, open(t, w), "alpha")
	if len(v.Tracked) != 0 {
		t.Errorf("promoted = %+v, want none", v.Tracked)
	}
}

func TestTrackedGivesTheTaskItsUrlAndItsArtifactsAcknowledgedFingerprint(t *testing.T) {
	const url = "https://github.com/o/r/issues/1"
	const url2 = "https://github.com/o/r/issues/2"
	ack := observetest.FP("T", "A")
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"initiative/" + iniB + ".md": initiative(iniB, "beta"),
		"artifact/art_a1a1a1.md":     record("art_a1a1a1", "Issue", "kind: issue", "url: "+url, `acked_fp: "`+ack.String()+`"`),
		"artifact/art_b2b2b2.md":     record("art_b2b2b2", "Other issue", "kind: issue", "url: "+url2, `acked_fp: "`+ack.String()+`"`),
		"task/task_p1p1p1.md":        promotedTask("task_p1p1p1", "Promoted", iniA, "art_a1a1a1"),
		"task/task_p2p2p2.md":        promotedTask("task_p2p2p2", "Other", iniB, "art_a1a1a1"),
		"task/task_p3p3p3.md":        strings.Replace(promotedTask("task_p3p3p3", "Gone", iniA, "art_a1a1a1"), "status: accepted", "status: rejected", 1),
		"task/task_p4p4p4.md":        promotedTask("task_p4p4p4", "Changed", iniA, "art_b2b2b2"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "Local", iniA, "progress: todo"),
	})
	f := observetest.New()
	f.Set(url, "T", "A", "open")  // matches the acknowledgement
	f.Set(url2, "T", "B", "open") // differs from it: a change is pending
	x := openFake(t, w, f)
	all, err := x.Tracked("")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 || all[0].Task.ID != "task_p1p1p1" || all[1].Task.ID != "task_p2p2p2" || all[2].Task.ID != "task_p4p4p4" {
		t.Fatalf("Tracked(\"\") = %+v, want the three in force, by ID", all)
	}
	if all[0].URL != url || all[0].Acknowledged != ack || all[1].Acknowledged != ack {
		t.Errorf("url and acked = %+v", all)
	}
	if all[0].Artifact != "art_a1a1a1" || all[1].Artifact != "art_a1a1a1" || all[2].Artifact != "art_b2b2b2" {
		t.Errorf("artifacts = %q, %q, %q", all[0].Artifact, all[1].Artifact, all[2].Artifact)
	}
	if all[0].Changed || all[1].Changed || !all[2].Changed {
		t.Errorf("changed = %v, %v, %v; want false, false, true", all[0].Changed, all[1].Changed, all[2].Changed)
	}
	got, err := x.Tracked(iniA)
	if err != nil || len(got) != 2 || got[0].Task.ID != "task_p1p1p1" || got[1].Task.ID != "task_p4p4p4" {
		t.Errorf("Tracked(alpha) = %+v, %v", got, err)
	}
	gone, ok, err := x.TrackedTask("task_p3p3p3")
	if err != nil || !ok || gone.URL != url || gone.Artifact != "art_a1a1a1" || gone.Changed {
		t.Errorf("TrackedTask of a task not in force = %+v, %v, %v", gone, ok, err)
	}
	if _, ok, err := x.TrackedTask("task_t1t1t1"); err != nil || ok {
		t.Errorf("TrackedTask of a local task: ok = %v, err = %v", ok, err)
	}
}

func TestTrackedAllHoldsTasksOutOfForce(t *testing.T) {
	const url = "https://github.com/o/r/issues/1"
	const url2 = "https://github.com/o/r/issues/2"
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"initiative/" + iniB + ".md": initiative(iniB, "beta"),
		"artifact/art_a1a1a1.md":     issue("art_a1a1a1", url),
		"artifact/art_b2b2b2.md":     issue("art_b2b2b2", url2),
		"task/task_p1p1p1.md":        promotedTask("task_p1p1p1", "Accepted", iniA, "art_a1a1a1"),
		"task/task_p2p2p2.md":        promotedTask("task_p2p2p2", "Other initiative", iniB, "art_b2b2b2"),
		"task/task_p3p3p3.md":        strings.Replace(promotedTask("task_p3p3p3", "Rejected", iniA, "art_a1a1a1"), "status: accepted", "status: rejected", 1),
		"task/task_p4p4p4.md":        strings.Replace(promotedTask("task_p4p4p4", "Superseded", iniB, "art_b2b2b2"), "status: accepted", "status: superseded", 1),
		"task/task_p5p5p5.md":        strings.Replace(promotedTask("task_p5p5p5", "Proposed", iniA, "art_a1a1a1"), "status: accepted", "status: proposed", 1),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "Local", iniA, "progress: todo"),
	})
	x := open(t, w)
	all, err := x.TrackedAll()
	if err != nil {
		t.Fatal(err)
	}
	if got := promotedIDs(all); got != "task_p1p1p1 task_p2p2p2 task_p3p3p3 task_p4p4p4 task_p5p5p5" {
		t.Fatalf("TrackedAll = %q, want the five promoted tasks by ID", got)
	}
	var gone []bool
	for _, p := range all {
		gone = append(gone, p.Gone)
	}
	if want := []bool{false, false, true, true, false}; !reflect.DeepEqual(gone, want) {
		t.Errorf("Gone = %v, want %v", gone, want)
	}
	var urls, artifacts []string
	for _, p := range all {
		urls = append(urls, p.URL)
		artifacts = append(artifacts, p.Artifact)
	}
	if want := []string{url, url2, url, url2, url}; !reflect.DeepEqual(urls, want) {
		t.Errorf("URLs = %v, want %v", urls, want)
	}
	if want := []string{"art_a1a1a1", "art_b2b2b2", "art_a1a1a1", "art_b2b2b2", "art_a1a1a1"}; !reflect.DeepEqual(artifacts, want) {
		t.Errorf("artifacts = %v, want %v", artifacts, want)
	}
	var kept []Tracked
	for _, p := range all {
		if !p.Gone {
			kept = append(kept, p)
		}
	}
	inForce, err := x.Tracked("")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(kept, inForce) {
		t.Errorf("entries not Gone = %+v, Tracked(\"\") = %+v", kept, inForce)
	}
	for _, p := range all {
		if !p.Gone {
			continue
		}
		got, ok, err := x.TrackedTask(p.Task.ID)
		if err != nil || !ok || !reflect.DeepEqual(got, p) {
			t.Errorf("TrackedTask(%s) = %+v, %v, %v; want %+v", p.Task.ID, got, ok, err, p)
		}
	}
}

func TestOverviewKeepsTheFrozenTitlesWithAnIssueCached(t *testing.T) {
	const url = "https://github.com/o/r/issues/1"
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"artifact/art_a1a1a1.md":     issue("art_a1a1a1", url),
		"task/task_p1p1p1.md":        promotedTask("task_p1p1p1", "Promoted", iniA, "art_a1a1a1"),
	})
	f := observetest.New()
	f.Set(url, "Renamed on GitHub", "Body", "open")
	o, err := openFake(t, w, f).Overview("alpha")
	if err != nil {
		t.Fatal(err)
	}
	require.Len(t, o.Tasks, 1)
	assert.Equal(t, "Promoted", o.Tasks[0].Title)
	require.NotNil(t, o.Tasks[0].Tracked)
	assert.Equal(t, url, o.Tasks[0].Tracked.URL)
}

func TestTrackedTarget(t *testing.T) {
	ack, err := fingerprint.Parse("fp1:aaaaaaaaaaaa")
	if err != nil {
		t.Fatal(err)
	}
	tk := Tracked{Task: Summary{ID: "task_p1p1p1", Title: "Promoted"}, URL: "https://github.com/o/r/issues/1", Acknowledged: ack, Gone: true}
	want := observe.Target{ID: "task_p1p1p1", Title: "Promoted", URL: "https://github.com/o/r/issues/1", Acknowledged: ack, Gone: true}
	if got := tk.Target(); got != want {
		t.Errorf("Target = %+v, want %+v", got, want)
	}
}

// ---- Where: the blockers of waiting tasks ----

func TestWhereReadsEachBlocker(t *testing.T) {
	loose := strings.Replace(promotedTask("task_p3p3p3", "Loose", iniA, "art_a3a3a3"), "part_of: "+iniA+"\n", "", 1)
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"initiative/" + iniB + ".md": initiative(iniB, "beta"),
		"artifact/art_a1a1a1.md":     issue("art_a1a1a1", "https://github.com/o/r/issues/1"),
		"artifact/art_a2a2a2.md":     issue("art_a2a2a2", "https://github.com/o/r/issues/2"),
		"artifact/art_a3a3a3.md":     issue("art_a3a3a3", "https://github.com/o/r/issues/3"),
		"task/task_w1w1w1.md": task("task_w1w1w1", "Waits", iniA, "progress: todo",
			"blocked_by: [task_d1d1d1, task_d2d2d2, task_d3d3d3, dec_d4d4d4, task_p1p1p1, task_p2p2p2, task_p3p3p3]"),
		"task/task_d1d1d1.md":    task("task_d1d1d1", "Done", iniA, "progress: done"),
		"task/task_d2d2d2.md":    task("task_d2d2d2", "Todo", iniA, "progress: todo"),
		"task/task_d3d3d3.md":    record("task_d3d3d3", "Rejected", "status: rejected", "part_of: "+iniA, "progress: todo"),
		"decision/dec_d4d4d4.md": decision("dec_d4d4d4", iniA, "accepted", ""),
		"task/task_p1p1p1.md":    promotedTask("task_p1p1p1", "Member", iniA, "art_a1a1a1"),
		"task/task_p2p2p2.md":    promotedTask("task_p2p2p2", "Elsewhere", iniB, "art_a2a2a2"),
		"task/task_p3p3p3.md":    loose,
	})
	v := where(t, open(t, w), "alpha")
	if len(v.Waiting) != 2 { // task_w1w1w1 and task_d2d2d2
		t.Fatalf("waiting = %+v", v.Waiting)
	}
	by := v.Waiting[len(v.Waiting)-1].By
	if v.Waiting[len(v.Waiting)-1].Task.ID != "task_w1w1w1" {
		t.Fatalf("waiting = %+v", v.Waiting)
	}
	type want struct {
		work   graph.Work
		member bool
		url    string
		inis   string
	}
	for id, wnt := range map[string]want{
		"task_d1d1d1": {graph.WorkFinished, true, "", ""},
		"task_d2d2d2": {graph.WorkUnfinished, true, "", ""},
		"task_d3d3d3": {graph.WorkGone, true, "", ""},
		"dec_d4d4d4":  {graph.WorkNone, true, "", ""},
		"task_p1p1p1": {graph.WorkTracked, true, "https://github.com/o/r/issues/1", ""},
		"task_p2p2p2": {graph.WorkTracked, false, "https://github.com/o/r/issues/2", iniB + "/beta"},
		"task_p3p3p3": {graph.WorkTracked, false, "https://github.com/o/r/issues/3", ""},
	} {
		i := slices.IndexFunc(by, func(b Blocker) bool { return b.ID == id })
		if i < 0 {
			t.Errorf("%s isn't among the blockers %s", id, blockerIDs(by))
			continue
		}
		b := by[i]
		if b.Work != wnt.work || b.Member != wnt.member {
			t.Errorf("%s: work %v member %v, want %v %v", id, b.Work, b.Member, wnt.work, wnt.member)
		}
		if (b.Tracked != nil) != (wnt.work == graph.WorkTracked) {
			t.Errorf("%s: Tracked = %+v", id, b.Tracked)
		} else if b.Tracked != nil && (b.Tracked.URL != wnt.url || b.Tracked.Task.ID != id) {
			t.Errorf("%s: Tracked = %+v, want url %s", id, b.Tracked, wnt.url)
		}
		var inis []string
		for _, ini := range b.Initiatives {
			inis = append(inis, ini.ID+"/"+ini.Slug)
		}
		if got := strings.Join(inis, " "); got != wnt.inis {
			t.Errorf("%s: initiatives = %q, want %q", id, got, wnt.inis)
		}
	}
	if got := blockerIDs(by); got != "dec_d4d4d4 task_d1d1d1 task_d2d2d2 task_d3d3d3 task_p1p1p1 task_p2p2p2 task_p3p3p3" {
		t.Errorf("blockers = %q", got)
	}
}

func TestHeldTargetsAreTheTrackedBlockersOutsideTheInitiative(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"initiative/" + iniB + ".md": initiative(iniB, "beta"),
		"artifact/art_a1a1a1.md":     issue("art_a1a1a1", "https://github.com/o/r/issues/1"),
		"artifact/art_a2a2a2.md":     issue("art_a2a2a2", "https://github.com/o/r/issues/2"),
		"task/task_w1w1w1.md":        task("task_w1w1w1", "Waits", iniA, "progress: todo", "blocked_by: [task_p1p1p1, task_p2p2p2]"),
		"task/task_w2w2w2.md":        task("task_w2w2w2", "Waits too", iniA, "progress: blocked", "blocked_by: [task_p3p3p3, task_p2p2p2, task_p1p1p1]"),
		"task/task_p1p1p1.md":        promotedTask("task_p1p1p1", "Member", iniA, "art_a1a1a1"),
		"task/task_p2p2p2.md":        promotedTask("task_p2p2p2", "Elsewhere", iniB, "art_a2a2a2"),
		"task/task_p3p3p3.md":        promotedTask("task_p3p3p3", "Also elsewhere", iniB, "art_a1a1a1"),
	})
	v := where(t, open(t, w), "alpha")
	var got []string
	for _, h := range v.HeldTargets() {
		got = append(got, h.Task.ID+" "+h.URL)
	}
	want := []string{"task_p2p2p2 https://github.com/o/r/issues/2", "task_p3p3p3 https://github.com/o/r/issues/1"}
	if !slices.Equal(got, want) {
		t.Errorf("held targets = %q, want %q", got, want)
	}
}

func TestWhereRefusesAStoredWorkThatIsNotValid(t *testing.T) {
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"task/task_w1w1w1.md":        task("task_w1w1w1", "Waits", iniA, "progress: todo", "blocked_by: [task_d1d1d1]"),
		"task/task_d1d1d1.md":        task("task_d1d1d1", "Done", iniA, "progress: done"),
	})
	x := open(t, w)
	for _, work := range []int{0, 6} {
		if _, err := x.db.Exec(`UPDATE nodes SET work = ? WHERE id = 'task_d1d1d1'`, work); err != nil {
			t.Fatal(err)
		}
		_, err := x.Where("alpha")
		if err == nil || !strings.Contains(err.Error(), "task_d1d1d1 has work "+strconv.Itoa(work)) {
			t.Errorf("work %d: Where = %v, want an error naming task_d1d1d1", work, err)
		}
	}
}
