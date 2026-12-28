package index

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/observe/observetest"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/testws/coretypes"
)

// ---- the index is a cache ----

// answers is everything the queries say about a workspace.
type answers struct {
	Stale      []Change
	Reopened   []Reopening
	Dependents []Dependent
	Show       *Detail
	Found      []Summary
}

func ask(t *testing.T, x *Index, id string) answers {
	t.Helper()
	a, err := answersOf(x, id)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// answersOf runs every query, for tests that can't call t.Fatal.
func answersOf(x *Index, id string) (a answers, err error) {
	if a.Stale, err = x.Stale(); err != nil {
		return
	}
	if a.Reopened, err = x.Reopened(); err != nil {
		return
	}
	if a.Dependents, err = x.Dependents(id); err != nil {
		return
	}
	if a.Show, err = x.Show(id); err != nil {
		return
	}
	a.Found, err = x.Find("utf 8")
	return
}

func TestDeletingTheIndexChangesNoAnswer(t *testing.T) {
	w := workedExample(t)
	edit(t, w, "requirement/req_5txk3a.md", "created:", `revisions:
  - {rev: 1, date: 2026-11-22, fp: "fp1:000000000001", statement: a}
  - {rev: 2, date: 2026-11-23, fp: "fp1:000000000002", change: breaking, statement: b}
created:`)
	edit(t, w, "task/task_9w4hzd.md", "implements: [req_5txk3a]", `implements: [{to: req_5txk3a, rev: 1, fp: "fp1:000000000001"}]`)
	edit(t, w, "belief/bel_7k3m9q.md", "status: held", "status: incorrect")

	x := open(t, w)
	before := ask(t, x, "bel_7k3m9q")
	if len(before.Stale) != 2 || len(before.Reopened) < 2 || len(before.Dependents) == 0 || len(before.Show.In) == 0 || len(before.Found) == 0 {
		t.Fatalf("the scenario should have a stale pin, a fallen belief and dependents: %+v", before)
	}
	x.Close()

	if err := removeIndex(w); err != nil {
		t.Fatal(err)
	}
	x = open(t, w)
	if !x.Rebuilt() {
		t.Fatal("deleting the index should make the next open build it")
	}
	if after := ask(t, x, "bel_7k3m9q"); !reflect.DeepEqual(before, after) {
		t.Errorf("answers changed:\nbefore %+v\nafter  %+v", before, after)
	}
}

// ---- Find ----

func TestFindByPlainWords(t *testing.T) {
	w := newWS(t, map[string]string{"belief/bel_7k3m9q.md": strings.Replace(testws.Belief, "Both failures are on files that aren't UTF-8.", "Failures are on non-UTF-8 files.", 1)})
	x := open(t, w)
	for _, words := range []string{"utf-8 files", "UTF-8", "non-utf-8 FILES", "validate"} {
		got, err := x.Find(words)
		if err != nil {
			t.Fatalf("%q: %v", words, err)
		}
		want := []Summary{{ID: "bel_7k3m9q", Type: "belief", Title: "validate and encodings", Status: "held", Path: "graph/belief/bel_7k3m9q.md"}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Find(%q) = %+v, want %+v", words, got, want)
		}
	}
}

func TestFindSurvivesSyntaxInTheWords(t *testing.T) {
	x := open(t, newWS(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief}))
	for _, words := range []string{`"`, `utf"`, `files AND`, `NEAR(`, `a OR`, `*`, `'; DROP TABLE nodes; --`, `title:x`, `-`, `(`} {
		if _, err := x.Find(words); err != nil {
			t.Errorf("Find(%q): %v", words, err)
		}
	}
	for _, words := range []string{"", "  ", "-- !!"} {
		if got, err := x.Find(words); err != nil || got != nil {
			t.Errorf("Find(%q) = %v, %v; want nothing", words, got, err)
		}
	}
	if got, _ := x.Find("nothingmatchesthis"); len(got) != 0 {
		t.Errorf("found %v", got)
	}
}

func TestFindOrdersByID(t *testing.T) {
	x := open(t, newWS(t, map[string]string{
		"belief/bel_c9d4se.md": strings.Replace(testws.Belief, "bel_7k3m9q", "bel_c9d4se", 1),
		"belief/bel_7k3m9q.md": testws.Belief,
	}))
	got, err := x.Find("validate")
	if err != nil || ids(got) != "bel_7k3m9q bel_c9d4se" {
		t.Errorf("Find = %s, %v", ids(got), err)
	}
}

// ---- Show ----

func TestShowNamesLinksByTitle(t *testing.T) {
	x := open(t, workedExample(t))
	d, err := x.Show("task_9w4hzd")
	if err != nil {
		t.Fatal(err)
	}
	if d.Type != "task" || d.Title != "Report unreadable files clearly" || d.Status != "accepted" {
		t.Errorf("summary = %+v", d.Summary)
	}
	if !strings.Contains(d.Body, "validate names any file") || !strings.Contains(d.Header, `"relies_on":["bel_7k3m9q"]`) {
		t.Errorf("body or header missing: %q %q", d.Body, d.Header)
	}
	out := map[string]Link{}
	for _, l := range d.Out {
		out[l.Field+" "+l.Other.ID] = l
	}
	rel, ok := out["relies_on bel_7k3m9q"]
	if !ok || rel.Other.Title != "validate doesn't handle non-UTF-8 input" || rel.Other.Type != "belief" {
		t.Errorf("relies_on link = %+v (all: %+v)", rel, d.Out)
	}
	if part, ok := out["part_of ini_2m8vqe"]; !ok || part.Other.Title == "" {
		t.Errorf("part_of link = %+v", part)
	}

	b, err := x.Show("bel_7k3m9q")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, l := range b.In {
		if l.Other.ID == "task_9w4hzd" && l.Field == "relies_on" && l.Other.Title == "Report unreadable files clearly" {
			found = true
		}
	}
	if !found {
		t.Errorf("In of the belief lacks the task: %+v", b.In)
	}
}

func TestShowReportsPins(t *testing.T) {
	x := open(t, newWS(t, map[string]string{
		"requirement/req_5txk3a.md": requirement("req_5txk3a", "non_breaking"),
		"task/task_9w4hzd.md":       record("task_9w4hzd", "Task", "status: accepted", `implements: [{to: req_5txk3a, rev: 1, fp: "fp1:000000000001"}]`, "relies_on: []"),
	}))
	d, err := x.Show("task_9w4hzd")
	if err != nil {
		t.Fatal(err)
	}
	want := []Link{{Field: "implements", Pin: &Pin{Rev: 1, FP: "fp1:000000000001"}, Concerns: graph.Stale, Other: Summary{ID: "req_5txk3a", Type: "requirement", Title: "Unreadable files", Status: "proposed", Path: "graph/requirement/req_5txk3a.md"}}}
	if !reflect.DeepEqual(d.Out, want) {
		t.Errorf("Out = %+v, want %+v", d.Out, want)
	}
}

func TestShowLinksCarryConcerns(t *testing.T) {
	w := newWS(t, map[string]string{
		"requirement/req_5txk3a.md": requirement("req_5txk3a", "non_breaking"),
		"task/task_9w4hzd.md":       record("task_9w4hzd", "Stale", "status: accepted", `implements: [{to: req_5txk3a, rev: 1, fp: "fp1:000000000001"}]`),
	})
	current := fmt.Sprintf(`implements: [{to: req_5txk3a, rev: 2, fp: %q}]`, w.Node("req_5txk3a").Fingerprint().String())
	put(t, w, "task/task_c3d4e5.md", record("task_c3d4e5", "Current", "status: accepted", current))
	x := open(t, w)
	d, err := x.Show("req_5txk3a")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]graph.Concern{}
	for _, l := range d.In {
		got[l.Other.ID] = l.Concerns
	}
	if want := map[string]graph.Concern{"task_9w4hzd": graph.Stale, "task_c3d4e5": 0}; !reflect.DeepEqual(got, want) {
		t.Errorf("In concerns = %v, want %v", got, want)
	}
	d, err = x.Show("task_9w4hzd")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Out) != 1 || d.Out[0].Concerns != graph.Stale {
		t.Errorf("Out = %+v, want one stale link", d.Out)
	}
}

func TestShowResolvesAliases(t *testing.T) {
	x := open(t, newWS(t, map[string]string{
		"belief/bel_7k3m9q.md": strings.Replace(testws.Belief, "created:", "aliases: [encodings, enc/utf]\ncreated:", 1),
		"question/q_3fz8km.md": `---
id: q_3fz8km
question: Which?
aliases: [which]
options:
  - {id: o1, title: One, for: [encodings]}
created: 2026-11-22
---
`,
		"task/task_9w4hzd.md": record("task_9w4hzd", "Task", "status: accepted", "relies_on: [encodings]"),
	}))
	for name, want := range map[string]string{
		"bel_7k3m9q":  "bel_7k3m9q",
		"encodings":   "bel_7k3m9q",
		"enc/utf":     "bel_7k3m9q",
		"q_3fz8km/o1": "q_3fz8km/o1",
		"which/o1":    "q_3fz8km/o1",
	} {
		d, err := x.Show(name)
		if err != nil || d.ID != want {
			t.Errorf("Show(%s) = %+v, %v; want %s", name, d, err, want)
		}
	}
	got, err := x.Dependents("encodings")
	if err != nil || ids2(got) != "task_9w4hzd" {
		t.Errorf("Dependents(alias) = %+v, %v", got, err)
	}
	d, _ := x.Show("task_9w4hzd")
	if len(d.Out) != 1 || d.Out[0].Other.ID != "bel_7k3m9q" {
		t.Errorf("a link through an alias should end at the record: %+v", d.Out)
	}
}

func TestShowUnknownIDSaysWhatIsClose(t *testing.T) {
	x := open(t, workedExample(t))
	_, err := x.Show("bel_7k3m9r")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	var nf *NotFoundError
	if !errors.As(err, &nf) || nf.ID != "bel_7k3m9r" || len(nf.Close) == 0 || nf.Close[0] != "bel_7k3m9q" {
		t.Errorf("NotFoundError = %+v", nf)
	}
	if !strings.Contains(err.Error(), "did you mean `bel_7k3m9q") {
		t.Errorf("message = %q", err)
	}
	if _, err := x.Dependents("zzz"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Dependents of an unknown ID: %v", err)
	}
	_, err = x.Show("zzzzzzzzzzzzzzzzzzzz")
	if nf = nil; !errors.As(err, &nf) || len(nf.Close) != 0 || strings.Contains(err.Error(), "did you mean") {
		t.Errorf("nothing is close, but: %v", err)
	}
	_, err = x.Show("q_3fz8km/nope")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown local name: %v", err)
	}
}

// ---- Dependents ----

func TestDependentsGoFurtherDown(t *testing.T) {
	// A belief, a requirement relying on it, and a task implementing the
	// requirement. A finding that only mentions the belief isn't a dependent.
	x := open(t, newWS(t, map[string]string{
		"belief/bel_7k3m9q.md":      testws.Belief,
		"requirement/req_5txk3a.md": record("req_5txk3a", "Req", "status: proposed", "relies_on: [bel_7k3m9q]"),
		"task/task_9w4hzd.md":       record("task_9w4hzd", "Task", "status: accepted", "implements: [req_5txk3a]"),
		"finding/fnd_6r4czy.md":     record("fnd_6r4czy", "Finding", "mentions: [bel_7k3m9q]"),
	}))
	got, err := x.Dependents("bel_7k3m9q")
	if err != nil {
		t.Fatal(err)
	}
	want := []Dependent{
		{Summary: Summary{ID: "req_5txk3a", Type: "requirement", Title: "Req", Status: "proposed", Path: "graph/requirement/req_5txk3a.md"}, Depth: 1, Field: "relies_on",
			On: Summary{ID: "bel_7k3m9q", Type: "belief", Title: "validate and encodings", Status: "held", Path: "graph/belief/bel_7k3m9q.md"}},
		{Summary: Summary{ID: "task_9w4hzd", Type: "task", Title: "Task", Status: "accepted", Path: "graph/task/task_9w4hzd.md"}, Depth: 2, Field: "implements",
			On: Summary{ID: "req_5txk3a", Type: "requirement", Title: "Req", Status: "proposed", Path: "graph/requirement/req_5txk3a.md"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Dependents = %+v\nwant %+v", got, want)
	}
	if got, _ := x.Dependents("task_9w4hzd"); len(got) != 0 {
		t.Errorf("nothing relies on the task: %+v", got)
	}
}

func TestDependentsListEachOnceAtItsShortestDepth(t *testing.T) {
	// The task relies on the belief directly, and also reaches it through
	// the requirement: depth 1 wins. Containment doesn't propagate.
	x := open(t, newWS(t, map[string]string{
		"belief/bel_7k3m9q.md":      testws.Belief,
		"requirement/req_5txk3a.md": record("req_5txk3a", "Req", "status: proposed", "relies_on: [bel_7k3m9q]"),
		"task/task_9w4hzd.md":       record("task_9w4hzd", "Task", "status: accepted", "implements: [req_5txk3a]", "relies_on: [bel_7k3m9q]"),
		"question/q_3fz8km.md": `---
id: q_3fz8km
question: Which?
options:
  - {id: o1, title: One, for: [bel_7k3m9q]}
created: 2026-11-22
---
`,
	}))
	got, err := x.Dependents("bel_7k3m9q")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "req_5txk3a" || got[1].ID != "task_9w4hzd" || got[1].Depth != 1 {
		t.Errorf("Dependents = %+v", got)
	}
}

func TestDependentsStopAtACycle(t *testing.T) {
	// Two tasks implement each other. The index doesn't check types, so the
	// walk has to cope: the other task once, and not the start itself.
	x := open(t, newWS(t, map[string]string{
		"task/task_9w4hzd.md": record("task_9w4hzd", "A", "status: accepted", "implements: [task_c9d4se]"),
		"task/task_c9d4se.md": record("task_c9d4se", "B", "status: accepted", "implements: [task_9w4hzd]"),
	}))
	got, err := x.Dependents("task_9w4hzd")
	if err != nil || len(got) != 1 || got[0].ID != "task_c9d4se" || got[0].Depth != 1 {
		t.Errorf("Dependents = %+v, %v", got, err)
	}
}

// denseName names the i'th task of a dense graph.
func denseName(i int) string { return fmt.Sprintf("task_%06d", i) }

// denseFiles makes n tasks that each implement every other: the number of
// paths is astronomical, the number of records is not.
func denseFiles(n int) map[string]string {
	name := denseName
	files := map[string]string{}
	for i := 0; i < n; i++ {
		var links []string
		for j := 0; j < n; j++ {
			if j != i {
				links = append(links, name(j))
			}
		}
		files["task/"+name(i)+".md"] = record(name(i), name(i), "status: accepted", "implements: ["+strings.Join(links, ", ")+"]")
	}
	return files
}

// A hang here is caught by go test -timeout; BenchmarkDependentsOfADenseGraph
// tracks the cost.
func TestDependentsOfADenseGraph(t *testing.T) {
	const n = 60
	name := denseName
	x := open(t, newWS(t, denseFiles(n)))
	got, err := x.Dependents(name(0))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != n-1 {
		t.Fatalf("got %d dependents, want %d", len(got), n-1)
	}
	for i, d := range got {
		if d.Depth != 1 || d.On.ID != name(0) || d.ID != name(i+1) {
			t.Fatalf("dependent %d = %+v", i, d)
		}
	}
}

func BenchmarkDependentsOfADenseGraph(b *testing.B) {
	w := testws.New(b, denseFiles(60))
	x, err := Open(w.Root, coretypes.Registry(), nil, observetest.New())
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { x.Close() })
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := x.Dependents(denseName(0)); err != nil {
			b.Fatal(err)
		}
	}
}

func TestShowMovesSubRecordLinksIntoTheirItem(t *testing.T) {
	x := open(t, newWS(t, map[string]string{
		"belief/bel_7k3m9q.md": testws.Belief,
		"question/q_3fz8km.md": `---
id: q_3fz8km
question: Which?
options:
  - {id: o1, title: One, for: [bel_7k3m9q]}
created: 2026-11-22
---
`,
	}))
	d, err := x.Show("q_3fz8km")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Out) != 0 {
		t.Errorf("Out = %+v, want none: the option's link moves to its item", d.Out)
	}
	if len(d.Entries) != 1 || d.Entries[0].List != "options" || len(d.Entries[0].Entries) != 1 {
		t.Fatalf("Entries = %+v, want the one option", d.Entries)
	}
	o := d.Entries[0].Entries[0]
	if o.Local != "o1" || o.ID != "q_3fz8km/o1" || o.Title != "One" {
		t.Errorf("item = %+v", o.Summary)
	}
	if len(o.Links) != 1 || o.Links[0].Field != "for" || o.Links[0].Other.ID != "bel_7k3m9q" || o.Links[0].Local != "" {
		t.Errorf("item links = %+v, want for -> bel_7k3m9q without Local", o.Links)
	}
	b, err := x.Show("bel_7k3m9q")
	if err != nil {
		t.Fatal(err)
	}
	if len(b.In) != 1 || b.In[0].Other.ID != "q_3fz8km" || b.In[0].Local != "o1" || b.In[0].Field != "for" {
		t.Errorf("In = %+v, want the question with Local o1", b.In)
	}
}

func TestShowListsSupportEntriesWithoutATitleAndNamesTheBeliefInEvidence(t *testing.T) {
	x := open(t, newWS(t, map[string]string{
		"belief/bel_b1b1b1.md": record("bel_b1b1b1", "Belief", "claim: it is so", "status: held", "asserted_by: agent",
			"support: [{id: s1, evidence: ev_e1e1e1, direction: supports}]"),
		"evidence/ev_e1e1e1.md": record("ev_e1e1e1", "Old", "observed_at: 2026-11-22T10:00:00Z", "from: []"),
	}))
	b, err := x.Show("bel_b1b1b1")
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Entries) != 1 || b.Entries[0].List != "support" || len(b.Entries[0].Entries) != 1 {
		t.Fatalf("Entries = %+v", b.Entries)
	}
	s := b.Entries[0].Entries[0]
	if s.Title != "" || s.Local != "s1" || !reflect.DeepEqual(s.Shown, []graph.ShownField{{Name: "direction", Value: "supports"}}) {
		t.Errorf("support item = %+v", s)
	}
	if len(s.Links) != 1 || s.Links[0].Other.ID != "ev_e1e1e1" {
		t.Errorf("support links = %+v", s.Links)
	}
	if len(b.Out) != 0 {
		t.Errorf("belief Out = %+v, want none", b.Out)
	}
	e, err := x.Show("ev_e1e1e1")
	if err != nil {
		t.Fatal(err)
	}
	if len(e.In) != 1 || e.In[0].Other.ID != "bel_b1b1b1" || e.In[0].Local != "s1" || e.In[0].Field != "evidence" {
		t.Errorf("In = %+v, want the belief with Local s1", e.In)
	}
}

// bomLine is a level-shifter line of four with four candidates, one of each
// kind of status, written in the folders and names the registry gives.
func bomLine(id, title string, lines ...string) string {
	return record(id, title, append([]string{
		"status: need", "quantity: 4", "part_of: []", "serves: [req_r1r1r1]",
		`candidates:
  - {id: c1, title: Fits and in stock, part: part_a1a1a1, status: selected}
  - {id: c2, title: Quad version, part: part_b1b1b1, status: candidate, quantity: 1}
  - {id: c3, title: Too slow, part: part_c1c1c1, status: set_aside}
  - {id: c4, title: Wrong voltage, part: part_a1a1a1, status: set_aside}`,
	}, lines...)...)
}

func bomRecords() map[string]string {
	return map[string]string{
		"bom-line/bom_a1a1a1.md":    bomLine("bom_a1a1a1", "Level shifter"),
		"part/part_a1a1a1.md":       record("part_a1a1a1", "Buffer", "lifecycle: active"),
		"part/part_b1b1b1.md":       record("part_b1b1b1", "Quad buffer", "lifecycle: obsolete"),
		"part/part_c1c1c1.md":       record("part_c1c1c1", "Slow buffer", "lifecycle: active"),
		"requirement/req_r1r1r1.md": "---\nid: req_r1r1r1\ntitle: Shift levels\nstatement: shift 1.8 V to 3.3 V\nstatus: accepted\ncreated: 2026-11-22\n---\n",
	}
}

func TestShowOnABomLineHasItsShownFieldsAndItsCandidates(t *testing.T) {
	x := open(t, newWS(t, bomRecords()))
	d, err := x.Show("bom_a1a1a1")
	if err != nil {
		t.Fatal(err)
	}
	if want := []graph.ShownField{{Name: "quantity", Value: "4"}}; !reflect.DeepEqual(d.Shown, want) {
		t.Errorf("Shown = %+v, want %+v", d.Shown, want)
	}
	if strings.Contains(d.Header, "lifecycle") {
		t.Errorf("the line's header holds a lifecycle: %s", d.Header)
	}
	if d.Status != "need" {
		t.Errorf("Status = %q, want need: the line's supply, not a lifecycle", d.Status)
	}
	if len(d.Entries) != 1 || d.Entries[0].List != "candidates" {
		t.Fatalf("Entries = %+v", d.Entries)
	}
	type row struct{ local, status, title, shown, part, partStatus string }
	var got []row
	for _, it := range d.Entries[0].Entries {
		r := row{local: it.Local, status: it.Status, title: it.Title}
		for _, s := range it.Shown {
			r.shown += s.Name + " " + s.Value
		}
		if len(it.Links) != 1 || it.Links[0].Field != "part" {
			t.Fatalf("%s links = %+v", it.Local, it.Links)
		}
		r.part, r.partStatus = it.Links[0].Other.ID, it.Links[0].Other.Status
		got = append(got, r)
	}
	want := []row{
		{"c1", "selected", "Fits and in stock", "", "part_a1a1a1", "active"},
		{"c2", "candidate", "Quad version", "quantity 1", "part_b1b1b1", "obsolete"},
		{"c3", "set_aside", "Too slow", "", "part_c1c1c1", "active"},
		{"c4", "set_aside", "Wrong voltage", "", "part_a1a1a1", "active"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("candidates = %+v\nwant %+v", got, want)
	}
	if len(d.Out) != 1 || d.Out[0].Field != "serves" || d.Out[0].Other.ID != "req_r1r1r1" {
		t.Errorf("Out = %+v, want only serves -> req_r1r1r1", d.Out)
	}
}

func TestShowOnARequirementHasTheLinesThatServeIt(t *testing.T) {
	x := open(t, newWS(t, bomRecords()))
	d, err := x.Show("req_r1r1r1")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.In) != 1 || d.In[0].Field != "serves" || d.In[0].Other.ID != "bom_a1a1a1" || d.In[0].Local != "" {
		t.Errorf("In = %+v, want the line, serves", d.In)
	}
}

func TestShowOnAPartNamesTheLinesOfEachDesignAndKeepsTheirReasonsOff(t *testing.T) {
	records := bomRecords()
	records["bom-line/bom_a1a1a1.md"] = bomLine("bom_a1a1a1", "Level shifter", "part_of: ini_a1b2c3")
	const reasonB = "its 4.5 V minimum supply is above the rail of about 4.4 V left after the series drops"
	records["bom-line/bom_b1b1b1.md"] = record("bom_b1b1b1", "Bus driver", "status: have", "quantity: 2", "part_of: ini_d4e5f6", "serves: []",
		"candidates:\n  - {id: c1, title: \""+reasonB+"\", part: part_a1a1a1, status: set_aside}")
	records["initiative/ini_a1b2c3.md"] = initiative("ini_a1b2c3", "alpha")
	records["initiative/ini_d4e5f6.md"] = initiative("ini_d4e5f6", "beta")
	x := open(t, newWS(t, records))
	p, err := x.Show("part_a1a1a1")
	if err != nil {
		t.Fatal(err)
	}
	type in struct{ field, record, local string }
	var got []in
	for _, l := range p.In {
		got = append(got, in{l.Field, l.Other.ID, l.Local})
	}
	want := []in{{"part", "bom_a1a1a1", "c1"}, {"part", "bom_a1a1a1", "c4"}, {"part", "bom_b1b1b1", "c1"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("In = %+v, want %+v", got, want)
	}
	if p.In[0].Other.Type != "bom_line" || p.In[0].Other.Status != "need" || p.In[2].Other.Status != "have" {
		t.Errorf("In records = %+v, want the lines with their supply", p.In)
	}
	for _, reason := range []string{"Fits and in stock", reasonB, "4.4 V"} {
		if strings.Contains(p.Body, reason) || strings.Contains(p.Header, reason) {
			t.Errorf("the part holds %q", reason)
		}
	}
	for id, reason := range map[string]string{"bom_a1a1a1": "Fits and in stock", "bom_b1b1b1": reasonB} {
		d, err := x.Show(id)
		if err != nil {
			t.Fatal(err)
		}
		want := "selected"
		if id == "bom_b1b1b1" {
			want = "set_aside"
		}
		if got := d.Entries[0].Entries[0]; got.Title != reason || got.Status != want {
			t.Errorf("%s c1 = %+v, want %q %s", id, got.Summary, reason, want)
		}
	}
}

func TestShowOnARenamedRegistryReadsTheNamesFromIt(t *testing.T) {
	w := newWS(t, map[string]string{
		"shopping-row/bom_a1a1a1.md": record("bom_a1a1a1", "Level shifter", "status: need", "count: 4", "part_of: []", "serves: []",
			`options_list:
  - {id: c1, title: Fits, pick: part_a1a1a1, status: chosen}
  - {id: c2, title: Quad, pick: part_a1a1a1, status: candidate, count: 1}`),
		"widget/part_a1a1a1.md": record("part_a1a1a1", "Buffer", "supply: obsolete"),
	})
	x, err := Open(w.Root, testws.RenamedRegistry(t), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { x.Close() })
	d, err := x.Show("bom_a1a1a1")
	if err != nil {
		t.Fatal(err)
	}
	if want := []graph.ShownField{{Name: "count", Value: "4"}}; !reflect.DeepEqual(d.Shown, want) {
		t.Errorf("Shown = %+v, want %+v", d.Shown, want)
	}
	if len(d.Entries) != 1 || d.Entries[0].List != "options_list" || len(d.Entries[0].Entries) != 2 {
		t.Fatalf("Entries = %+v", d.Entries)
	}
	c2 := d.Entries[0].Entries[1]
	if c2.Status != "candidate" || !reflect.DeepEqual(c2.Shown, []graph.ShownField{{Name: "count", Value: "1"}}) {
		t.Errorf("c2 = %+v", c2)
	}
	if l := d.Entries[0].Entries[0].Links; len(l) != 1 || l[0].Field != "pick" || l[0].Other.Status != "obsolete" {
		t.Errorf("c1 links = %+v, want pick to a part with supply obsolete", l)
	}
}

func ids2(ds []Dependent) string {
	var s []Summary
	for _, d := range ds {
		s = append(s, d.Summary)
	}
	return ids(s)
}

// ---- Reopened ----

func TestFallenBeliefReopensCommitments(t *testing.T) {
	x := open(t, newWS(t, map[string]string{
		"belief/bel_7k3m9q.md":   strings.Replace(testws.Belief, "status: held", "status: incorrect", 1),
		"belief/bel_c9d4se.md":   strings.NewReplacer("bel_7k3m9q", "bel_c9d4se", "status: held", "status: withdrawn").Replace(testws.Belief),
		"decision/dec_6n1xtb.md": record("dec_6n1xtb", "Dec", "status: accepted", "relies_on: [bel_7k3m9q, bel_c9d4se]"),
		"task/task_9w4hzd.md":    record("task_9w4hzd", "Task", "status: accepted", "relies_on: [bel_7k3m9q]"),
	}))
	got, err := x.Reopened()
	if err != nil {
		t.Fatal(err)
	}
	belief := Summary{ID: "bel_7k3m9q", Type: "belief", Title: "validate and encodings", Status: "incorrect", Path: "graph/belief/bel_7k3m9q.md"}
	want := []Reopening{
		{Commitment: Summary{ID: "dec_6n1xtb", Type: "decision", Title: "Dec", Status: "accepted", Path: "graph/decision/dec_6n1xtb.md"}, Belief: belief, Field: "relies_on", Status: "incorrect"},
		{Commitment: Summary{ID: "task_9w4hzd", Type: "task", Title: "Task", Status: "accepted", Path: "graph/task/task_9w4hzd.md"}, Belief: belief, Field: "relies_on", Status: "incorrect"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Reopened = %+v\nwant %+v", got, want)
	}
}

func TestNothingReopenedWhenBeliefsHold(t *testing.T) {
	x := open(t, workedExample(t))
	if got, err := x.Reopened(); err != nil || len(got) != 0 {
		t.Errorf("Reopened = %+v, %v", got, err)
	}
}

// ---- Stale ----

func TestStaleIsGroupedByTheChangedRecord(t *testing.T) {
	pin := `implements: [{to: req_5txk3a, rev: 1, fp: "fp1:000000000001"}]`
	w := newWS(t, map[string]string{
		"requirement/req_5txk3a.md": requirement("req_5txk3a", "breaking"),
		"task/task_9w4hzd.md":       record("task_9w4hzd", "First", "status: accepted", pin),
		"task/task_b2c3d4.md":       record("task_b2c3d4", "Second", "status: accepted", pin),
	})
	// A task pinned to the current revision isn't stale.
	current := fmt.Sprintf(`implements: [{to: req_5txk3a, rev: 2, fp: %q}]`, w.Node("req_5txk3a").Fingerprint().String())
	put(t, w, "task/task_c3d4e5.md", record("task_c3d4e5", "Current", "status: accepted", current))
	x := open(t, w)
	got, err := x.Stale()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("Stale = %+v, want one group", got)
	}
	g := got[0]
	if g.Target.ID != "req_5txk3a" || g.Revision != 2 || len(g.Links) != 2 {
		t.Fatalf("group = %+v", g)
	}
	for i, id := range []string{"task_9w4hzd", "task_b2c3d4"} {
		l := g.Links[i]
		if l.Other.ID != id || l.Field != "implements" || l.Pin == nil || l.Pin.Rev != 1 || l.Pin.FP != "fp1:000000000001" {
			t.Errorf("link %d = %+v", i, l)
		}
	}
}

func TestStaleListsOnlyTheDoubtedBeliefInTheWorkedExample(t *testing.T) {
	x := open(t, workedExample(t))
	// The worked example has no stale pin; what it lists is the doubted belief.
	got, err := x.Stale()
	if err != nil || len(got) != 1 || got[0].Target.ID != "bel_7k3m9q" {
		t.Fatalf("Stale = %+v, %v", got, err)
	}
	for _, l := range got[0].Links {
		if l.Concerns != graph.Doubted {
			t.Errorf("link %+v: concerns = %v, want only a doubt", l, l.Concerns)
		}
	}
}

// Recording a filed sheet's conventions says nothing new about the sheet.
func TestStaleSaysNothingWhenASheetGainsItsConventions(t *testing.T) {
	const sheet, path = "art_a1a1a1", "artifact/art_a1a1a1.md"
	sum := testws.SumHex([]byte("a datasheet"))
	w := newWS(t, map[string]string{
		path: record(sheet, "Sheet", "kind: file", "path: datasheets/a.pdf", "sha256: "+sum),
	})
	o, ok := w.Node(sheet).Outside()
	require.True(t, ok)
	put(t, w, "part/part_a1a1a1.md", record("part_a1a1a1", "A part", "manufacturer: Acme", "part_number: AC100",
		"lifecycle: active", `datasheets: [{to: art_a1a1a1, acked: "`+o.Acked.String()+`"}]`))
	before := w.Node(sheet).Fingerprint()

	stale := func() []Change {
		t.Helper()
		got, err := open(t, w).Stale()
		require.NoError(t, err)
		return got
	}
	require.Empty(t, stale())

	edit(t, w, path, "kind: file\n", "kind: file\nconventions:\n  decimal_marker: comma\n")
	assert.Empty(t, stale())
	assert.Equal(t, before, w.Node(sheet).Fingerprint())

	// The control: a new checksum does list the part, so the link is followed.
	edit(t, w, path, sum, testws.SumHex([]byte("another datasheet")))
	got := stale()
	require.Len(t, got, 1)
	require.Len(t, got[0].Links, 1)
	assert.Equal(t, "part_a1a1a1", got[0].Links[0].Other.ID)
}

// ---- errors ----

func TestQueriesOnAClosedIndex(t *testing.T) {
	x := open(t, workedExample(t))
	x.Close()
	if _, err := x.Find("utf"); err == nil {
		t.Error("Find on a closed index succeeded")
	}
	if _, err := x.Show("bel_7k3m9q"); err == nil {
		t.Error("Show on a closed index succeeded")
	}
	if _, err := x.Dependents("bel_7k3m9q"); err == nil {
		t.Error("Dependents on a closed index succeeded")
	}
	if _, err := x.Stale(); err == nil {
		t.Error("Stale on a closed index succeeded")
	}
	if _, err := x.Reopened(); err == nil {
		t.Error("Reopened on a closed index succeeded")
	}
}

// ackWS is a plan derived from a promoted task whose issue's artifact
// acknowledges ack; the plan's link last saw the issue as seen.
func ackWS(t *testing.T, ack, seen fingerprint.FP) *testws.Workspace {
	t.Helper()
	return newWS(t, map[string]string{
		"artifact/art_a1a1a1.md": record("art_a1a1a1", "Issue", "kind: issue", "url: https://github.com/o/r/issues/1", `acked_fp: "`+ack.String()+`"`),
		"task/task_p1p1p1.md":    promotedTask("task_p1p1p1", "Promoted", iniA, "art_a1a1a1"),
		"plan/plan_k2x8wd.md":    record("plan_k2x8wd", "Plan", "status: proposed", `derived_from: [{to: task_p1p1p1, acked: "`+seen.String()+`"}]`),
	})
}

func TestStaleListsALinkToAnIssueWhoseChangeWasAcknowledged(t *testing.T) {
	const url = "https://github.com/o/r/issues/1"
	a := observetest.FP("T", "A")
	b := observetest.FP("T", "B")
	f := observetest.New()
	f.Set(url, "T", "B", "open")
	// The change is fetched but not acknowledged: nothing is flagged.
	if got, err := openFake(t, ackWS(t, a, a), f).Stale(); err != nil || len(got) != 0 {
		t.Fatalf("an unacknowledged change: Stale = %+v, %v", got, err)
	}
	// The artifact acknowledged it since the plan's link was checked.
	w := ackWS(t, b, a)
	got, err := openFake(t, w, f).Stale()
	if err != nil || len(got) != 1 || len(got[0].Links) != 1 {
		t.Fatalf("after the acknowledgement: Stale = %+v, %v", got, err)
	}
	if l := got[0].Links[0]; l.Other.ID != "plan_k2x8wd" || !l.Concerns.Has(graph.Reacknowledged) {
		t.Errorf("link = %+v, want the plan's, reacknowledged", l)
	}
	// A link that saw the acknowledged copy is current.
	if got, err := openFake(t, ackWS(t, b, b), f).Stale(); err != nil || len(got) != 0 {
		t.Errorf("a link that saw the acknowledged copy: Stale = %+v, %v", got, err)
	}
}

func TestShowReadsTheStatusSet(t *testing.T) {
	w := newWS(t, map[string]string{
		"task/task_a1a1a1.md": record("task_a1a1a1", "Matching", "status: accepted", "status_set: {status: accepted, session: k1, actor: who_a1a1a1}"),
		"task/task_b1b1b1.md": record("task_b1b1b1", "Hand edited", "status: rejected", "status_set: {status: accepted, session: k1}"),
		"task/task_c1c1c1.md": record("task_c1c1c1", "No trail", "status: accepted"),
	})
	x := open(t, w)
	d, err := x.Show("task_a1a1a1")
	if err != nil {
		t.Fatal(err)
	}
	if want := (graph.StatusSet{Status: "accepted", Session: "k1", Actor: "who_a1a1a1"}); d.StatusSet == nil || *d.StatusSet != want {
		t.Errorf("StatusSet = %+v, want %+v", d.StatusSet, want)
	}
	for _, id := range []string{"task_b1b1b1", "task_c1c1c1"} {
		d, err := x.Show(id)
		if err != nil {
			t.Fatal(err)
		}
		if d.StatusSet != nil {
			t.Errorf("%s: StatusSet = %+v, want nil", id, d.StatusSet)
		}
	}
}
