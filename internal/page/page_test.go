package page

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var update = flag.Bool("update", false, "rewrite the golden README with what is rendered")

// ---- Path ----

func TestPath(t *testing.T) {
	if got := Path("search-redesign"); got != "initiatives/search-redesign/README.md" {
		t.Errorf("Path = %q", got)
	}
}

// ---- README ----

// promoted is task_p1p1p1 of iniA, tracked in art_a1a1a1.
func promoted(title string) string {
	return "---\nid: task_p1p1p1\ntitle: " + title + "\nstatus: accepted\npart_of: " + iniA + "\ntracked_in: [art_a1a1a1]\ncreated: 2026-11-22\n---\n\nSee the issue.\n"
}

// bomLine is a bill of materials line of iniA with two candidates,
// part_a1a1a1 and part_b1b1b1, of the statuses given.
func bomLine(id, title, supply string, quantity int, first, second string) string {
	return record(id, title, "status: "+supply, fmt.Sprintf("quantity: %d", quantity), "part_of: "+iniA, "candidates:",
		"  - {id: c1, title: The first, part: part_a1a1a1, status: "+first+"}",
		"  - {id: c2, title: The second, part: part_b1b1b1, status: "+second+"}")
}

// readmeWorkspace is an initiative with purpose, goals, people, a body, and
// one of each kind of record the page lists.
func readmeWorkspace(t *testing.T) string {
	w := workspace(t, map[string]string{
		"actor/" + andy + ".md":      "---\nid: " + andy + "\ntitle: Andy\nkind: person\ncreated: 2026-11-22\n---\n",
		"actor/" + ci + ".md":        "---\nid: " + ci + "\ntitle: CI bot\nkind: software_agent\ncreated: 2026-11-22\n---\n",
		"initiative/" + iniA + ".md": "---\nid: " + iniA + "\ntitle: Search [redesign]\nslug: search-redesign\nstatus: active\npurpose: Make search fast and findable.\ngoals:\n  - Answer a query in under 100 ms\n  - Rank by what people open\ninvolves:\n  - {to: " + ci + ", role: interested}\n  - {to: " + andy + ", role: decides}\ncreated: 2026-11-22\n---\n\nSearch is slow today.\n",
		"idea/idea_d1d1d1.md":        record("idea_d1d1d1", "Search *by voice*", "status: open", "part_of: "+iniA),
		"idea/idea_d2d2d2.md":        record("idea_d2d2d2", "Other initiative's idea", "status: open", "part_of: "+iniB),
		"prd/prd_p1p1p1.md":          record("prd_p1p1p1", "Search PRD", "status: proposed", "part_of: "+iniA),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "Build the *index*", iniA, "progress: in_progress"),
		"task/task_t2t2t2.md":        task("task_t2t2t2", "Add the query box", iniA, "progress: done"),
		"task/task_t3t3t3.md":        task("task_t3t3t3", "Other initiative's task", iniB),
		"activity/actv_a1a1a1.md":    record("actv_a1a1a1", "Session one", "started_at: 2026-11-22", "part_of: "+iniA),
		"activity/actv_b2b2b2.md":    record("actv_b2b2b2", "Other session", "started_at: 2026-11-22", "part_of: "+iniB),
		"finding/fnd_f1f1f1.md":      record("fnd_f1f1f1", "Queries are mostly one word", "generated_by: [actv_a1a1a1]"),
		"finding/fnd_f2f2f2.md":      record("fnd_f2f2f2", "Caching helps *most*", "generated_by: [actv_a1a1a1]"),
		"finding/fnd_f3f3f3.md":      record("fnd_f3f3f3", "Other initiative's finding", "generated_by: [actv_b2b2b2]"),
		"initiative/" + iniB + ".md": initiative(iniB, "other"),
		"artifact/art_a1a1a1.md":     record("art_a1a1a1", "Issue", "kind: issue", "url: https://github.com/o/r/issues/1"),
		"task/task_p1p1p1.md":        promoted("Connect the crawler"),
		"part/part_a1a1a1.md":        record("part_a1a1a1", "SN74LV4T125", "lifecycle: active"),
		"part/part_b1b1b1.md":        record("part_b1b1b1", "TXS0108E", "lifecycle: active"),
		"bom-line/bom_a1a1a1.md":     bomLine("bom_a1a1a1", "Level *shifter*", "need", 2, "selected", "set_aside"),
		"bom-line/bom_b2b2b2.md":     bomLine("bom_b2b2b2", "Search box", "decide", 1, "candidate", "set_aside"),
	})
	return readmeWith(t, overview(t, w, "search-redesign"), map[string]observe.Shown{"task_p1p1p1": {State: "closed", Closed: true}})
}

func TestREADMEGolden(t *testing.T) {
	got := readmeWorkspace(t)
	// Not named .md: it is expected output whose links only work inside a
	// workspace, and the docs check would read it as a page.
	const golden = "testdata/search-redesign.golden"
	if *update {
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestREADMEHasNoDatesAndEndsWithANewline(t *testing.T) {
	got := readmeWorkspace(t)
	if !strings.HasSuffix(got, "\n") || strings.HasSuffix(got, "\n\n") {
		t.Errorf("should end with exactly one newline: %q", got[len(got)-10:])
	}
	if strings.Contains(got, "2026") {
		t.Error("the page shows a date")
	}
}

func TestREADMEIsStable(t *testing.T) {
	w := workspace(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "First", iniA),
	})
	first := readme(t, overview(t, w, "alpha"))
	if second := readme(t, overview(t, w, "alpha")); first != second {
		t.Errorf("two renders differ:\n%s\n%s", first, second)
	}
}

func TestREADMEOmitsEmptySections(t *testing.T) {
	w := workspace(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha", "goals:\n  - Be quick"),
		"prd/prd_p1p1p1.md":          record("prd_p1p1p1", "Search PRD", "status: proposed", "part_of: "+iniA),
	})
	got := readme(t, overview(t, w, "alpha"))
	goals, prd := strings.Index(got, "## Goals\n"), strings.Index(got, "## PRD\n")
	require.GreaterOrEqual(t, goals, 0, got)
	assert.Greater(t, prd, goals, got)
	for _, h := range []string{"## Ideas", "## Findings", "## Tasks", "## Promoted tasks", "## Bill of materials"} {
		assert.NotContains(t, got, h)
	}
	if !strings.HasPrefix(got, "# Initiative alpha\n\n"+Marker+"\n") {
		t.Errorf("the page should start with the title and the marker:\n%s", got)
	}
}

func TestREADMEEndsATasksLineWithWhereItStands(t *testing.T) {
	const url = "https://github.com/o/r/issues/1"
	link := ", [issue](" + url + ")"
	shownAs := func(s observe.Shown) map[string]observe.Shown {
		return map[string]observe.Shown{"task_t1t1t1": s}
	}
	for _, c := range []struct {
		name     string
		progress string
		tracked  *index.Tracked
		shown    map[string]observe.Shown
		want     string
	}{
		{"not promoted", "in_progress", nil, nil, "in progress"},
		{"issue open", "", &index.Tracked{URL: url}, shownAs(observe.Shown{State: "open"}), "open" + link},
		{"issue closed", "", &index.Tracked{URL: url}, shownAs(observe.Shown{State: "closed", Closed: true}), "done" + link},
		{"issue not found", "", &index.Tracked{URL: url}, shownAs(observe.Shown{NotFound: true}), "state unknown" + link},
		{"nothing known", "", &index.Tracked{URL: url}, nil, "state unknown" + link},
		{"no address", "", &index.Tracked{}, nil, "state unknown"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := readmeWith(t, &index.Overview{
				Initiative: summary("initiative", iniA, "Alpha", ""),
				Slug:       "alpha",
				Tasks: []index.PageEntry{{
					Summary:  summary("task", "task_t1t1t1", "T", "accepted"),
					Progress: c.progress,
					Tracked:  c.tracked,
				}},
			}, c.shown)
			assert.Contains(t, got, "- T ([task_t1t1t1](../../graph/task/task_t1t1t1.md)): "+c.want+"\n")
		})
	}
}

func TestREADMEListsAnOnlyPromotedTaskUnderTasks(t *testing.T) {
	w := workspace(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"artifact/art_a1a1a1.md":     record("art_a1a1a1", "Issue", "kind: issue", "url: https://github.com/o/r/issues/1"),
		"task/task_p1p1p1.md":        promoted("Ship [it]"),
	})
	got := readme(t, overview(t, w, "alpha"))
	assert.Contains(t, got, "\n## Tasks\n\n- Ship \\[it\\] ([task_p1p1p1](../../graph/task/task_p1p1p1.md)): state unknown, [issue](https://github.com/o/r/issues/1)\n")
	assert.NotContains(t, got, "Promoted tasks")
}

func TestREADMEDrawsWhichTaskWaitsOnWhich(t *testing.T) {
	for _, c := range []struct {
		name    string
		records map[string]string
		want    string // the Tasks section, up to the first task's line
	}{
		{"tasks that wait on each other", map[string]string{
			"task/task_t1t1t1.md": task("task_t1t1t1", "Build the index", iniA),
			"task/task_t2t2t2.md": task("task_t2t2t2", "Add the query box", iniA, "blocked_by: [task_t1t1t1]"),
			"task/task_t3t3t3.md": task("task_t3t3t3", "Rank the results", iniA, "blocked_by: [task_t1t1t1]"),
		}, "\n```mermaid\nflowchart LR\n" +
			"  task_t2t2t2[\"Add the query box\"]\n  task_t1t1t1[\"Build the index\"]\n  task_t3t3t3[\"Rank the results\"]\n" +
			"  task_t1t1t1 --> task_t2t2t2\n  task_t1t1t1 --> task_t3t3t3\n```\n\n"},
		{"a promoted task in the order", map[string]string{
			"artifact/art_a1a1a1.md": record("art_a1a1a1", "Issue", "kind: issue", "url: https://github.com/o/r/issues/1"),
			"task/task_p1p1p1.md":    promoted("Connect the crawler"),
			"task/task_t1t1t1.md":    task("task_t1t1t1", "Build the index", iniA, "blocked_by: [task_p1p1p1]"),
		}, "\n```mermaid\nflowchart LR\n" +
			"  task_t1t1t1[\"Build the index\"]\n  task_p1p1p1[\"Connect the crawler\"]\n" +
			"  task_p1p1p1 --> task_t1t1t1\n```\n\n"},
		{"no task waits on another", map[string]string{
			"task/task_t1t1t1.md": task("task_t1t1t1", "Build the index", iniA),
			"task/task_t2t2t2.md": task("task_t2t2t2", "Add the query box", iniA),
		}, "\n"},
		{"the only blockers aren't listed", map[string]string{
			"initiative/" + iniB + ".md": initiative(iniB, "beta"),
			"task/task_r1r1r1.md":        record("task_r1r1r1", "Rejected", "status: rejected", "part_of: "+iniA),
			"task/task_t2t2t2.md":        task("task_t2t2t2", "Elsewhere", iniB),
			"task/task_t1t1t1.md":        task("task_t1t1t1", "Build the index", iniA, "blocked_by: [task_r1r1r1, task_t2t2t2]"),
		}, "\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.records["initiative/"+iniA+".md"] = initiative(iniA, "alpha")
			got := readme(t, overview(t, workspace(t, c.records), "alpha"))
			_, tasks, found := strings.Cut(got, "\n## Tasks\n")
			require.True(t, found, got)
			assert.True(t, strings.HasPrefix(tasks, c.want+"- "), tasks)
			assert.Equal(t, strings.Contains(c.want, "mermaid"), strings.Contains(got, "mermaid"), got)
		})
	}
}

func TestREADMEWritesATitleAsTheTextOfItsBox(t *testing.T) {
	for _, c := range []struct{ name, title, want string }{
		{"quotes, brackets and backticks", "Fix the \"index\" [now] with `mason sync`", "Fix the 'index' #91;now#93; with 'mason sync'"},
		{"characters Mermaid reads", "Style: a<b> & c; #1 100%", "Style#58; a#60;b#62; #38; c#59; #35;1 100#37;"},
		{"letters and marks that are safe", "Prüfe pre-commit's blocked_by (v2.0), 日本", "Prüfe pre-commit's blocked_by (v2.0), 日本"},
		{"several lines", "Build\n  the index", "Build the index"},
		{"as long as a box shows", strings.Repeat("a", 60), strings.Repeat("a", 60)},
		{"longer, cut at a word", strings.Repeat("word ", 12) + "more", strings.TrimSpace(strings.Repeat("word ", 12)) + "…"},
		{"longer, with no space", strings.Repeat("é", 61), strings.Repeat("é", 60) + "…"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := readme(t, &index.Overview{
				Initiative: summary("initiative", iniA, "Alpha", ""),
				Slug:       "alpha",
				Tasks: []index.PageEntry{
					{Summary: summary("task", "task_t1t1t1", c.title, "accepted")},
					{Summary: summary("task", "task_t2t2t2", "Next", "accepted")},
				},
				Order: []index.TaskOrder{{Task: "task_t2t2t2", After: "task_t1t1t1"}},
			})
			assert.Contains(t, got, "\n  task_t1t1t1[\""+c.want+"\"]\n")
		})
	}
}

// summary is a record of a type, with its file where the workspace keeps it.
func summary(typ, id, title, status string) index.Summary {
	return index.Summary{ID: id, Title: title, Status: status, Path: "graph/" + typ + "/" + id + ".md"}
}

func TestREADMEWritesEveryRecordAsItsTitleAndLinkedID(t *testing.T) {
	const title = "A [link] and `code`"
	entry := func(typ, id string) []index.PageEntry {
		return []index.PageEntry{{Summary: summary(typ, id, title, "")}}
	}
	part := summary("part", "part_a1a1a1", title, "")
	got := readme(t, &index.Overview{
		Initiative: summary("initiative", iniA, title, ""),
		Slug:       "alpha",
		Ideas:      entry("idea", "idea_d1d1d1"),
		Findings:   entry("finding", "fnd_f1f1f1"),
		PRDs:       entry("prd", "prd_p1p1p1"),
		Tasks: append(entry("task", "task_t1t1t1"),
			index.PageEntry{Summary: summary("task", "task_p1p1p1", title, ""), Tracked: &index.Tracked{}}),
		BOM: []index.BOMLine{{Summary: summary("bom-line", "bom_a1a1a1", title, "need"), Part: &part}},
	})
	for _, c := range []struct{ name, before, typ, id string }{
		{"header", "initiative record ", "initiative", iniA},
		{"idea", "- ", "idea", "idea_d1d1d1"},
		{"finding", "- ", "finding", "fnd_f1f1f1"},
		{"PRD", "- ", "prd", "prd_p1p1p1"},
		{"task", "- ", "task", "task_t1t1t1"},
		{"promoted task", "- ", "task", "task_p1p1p1"},
		{"BOM line", "- ", "bom-line", "bom_a1a1a1"},
		{"selected part", ", need: ", "part", "part_a1a1a1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			want := c.before + "A \\[link\\] and \\`code\\` ([" + c.id + "](../../graph/" + c.typ + "/" + c.id + ".md))"
			assert.Contains(t, got, want)
		})
	}
}

func TestREADMEEscapesEachSegmentOfALinkPath(t *testing.T) {
	o := &index.Overview{
		Initiative: index.Summary{ID: iniA, Title: "Alpha", Path: "graph/initiative/" + iniA + ".md"},
		Slug:       "alpha",
		Tasks: []index.PageEntry{{
			Summary:  index.Summary{ID: "task_t1t1t1", Title: "T", Status: "accepted", Path: "graph/my tasks/50%#1 (a)?.md"},
			Progress: "todo",
		}},
	}
	got := readme(t, o)
	if want := "- T ([task_t1t1t1](../../graph/my%20tasks/50%25%231%20%28a%29%3F.md)): todo\n"; !strings.Contains(got, want) {
		t.Errorf("missing %q in:\n%s", want, got)
	}
}

func TestREADMESortsEntriesByTitleIgnoringCase(t *testing.T) {
	w := workspace(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "banana", iniA),
		"task/task_t2t2t2.md":        task("task_t2t2t2", "Cherry", iniA),
		"task/task_t3t3t3.md":        task("task_t3t3t3", "apple", iniA),
	})
	got := readme(t, overview(t, w, "alpha"))
	a, b, c := strings.Index(got, "- apple ("), strings.Index(got, "- banana ("), strings.Index(got, "- Cherry (")
	if a < 0 || !(a < b && b < c) {
		t.Errorf("tasks should read apple, banana, Cherry:\n%s", got)
	}
}

func TestREADMEShowsAStatusForPRDsAndNoneForIdeasAndFindings(t *testing.T) {
	got := readme(t, &index.Overview{
		Initiative: summary("initiative", iniA, "Alpha", ""),
		Slug:       "alpha",
		Ideas:      []index.PageEntry{{Summary: summary("idea", "idea_d1d1d1", "An idea", "open")}},
		Findings:   []index.PageEntry{{Summary: summary("finding", "fnd_f1f1f1", "A finding", "open")}},
		PRDs: []index.PageEntry{
			{Summary: summary("prd", "prd_p1p1p1", "First", "proposed")},
			{Summary: summary("prd", "prd_p2p2p2", "Second", "accepted")},
		},
	})
	assert.Contains(t, got, "/prd_p1p1p1.md)): proposed\n")
	assert.Contains(t, got, "/prd_p2p2p2.md)): accepted\n")
	assert.Contains(t, got, "/idea_d1d1d1.md))\n")
	assert.Contains(t, got, "/fnd_f1f1f1.md))\n")
}

func TestREADMETrimsThePurposeAndIndentsAGoalsLaterLines(t *testing.T) {
	got := readme(t, &index.Overview{
		Initiative: summary("initiative", iniA, "Alpha", ""),
		Slug:       "alpha",
		Purpose:    "\n\nMake search fast.\n\n",
		Goals:      []string{"First line\nsecond line\n", "Another goal"},
	})
	assert.Contains(t, got, "run `mason pages`.*\n\nMake search fast.\n\n## Goals\n")
	assert.Contains(t, got, "\n- First line\n  second line\n- Another goal\n")
}

func TestREADMETellsItsReaderToRunMasonPages(t *testing.T) {
	got := readme(t, &index.Overview{Initiative: summary("initiative", iniA, "Alpha", ""), Slug: "alpha"})
	assert.Contains(t, got, "Edit the records, then run `mason pages`.")
	assert.NotContains(t, got, "mason sync")
}

func TestREADMELeavesOutTheBodyPeopleAndOtherRecords(t *testing.T) {
	w := workspace(t, map[string]string{
		"actor/" + andy + ".md":      "---\nid: " + andy + "\ntitle: Andy Example\nkind: person\ncreated: 2026-11-22\n---\n",
		"initiative/" + iniA + ".md": "---\nid: " + iniA + "\ntitle: Alpha\nslug: alpha\nstatus: active\ninvolves:\n  - {to: " + andy + ", role: decides}\ncreated: 2026-11-22\n---\n\nSearch is slow today.\n",
		"prd/prd_a1a1a1.md":          record("prd_a1a1a1", "Search", "status: proposed", "part_of: "+iniA),
		"requirement/req_a1a1a1.md":  record("req_a1a1a1", "Results in a second", "statement: Results in a second", "status: accepted", "part_of: [prd_a1a1a1]"),
		"decision/dec_a1a1a1.md":     record("dec_a1a1a1", "Use a cache", "status: proposed", "part_of: "+iniA),
		"question/q_a1a1a1.md":       record("q_a1a1a1", "How fresh is enough", "status: open", "part_of: "+iniA),
	})
	got := readme(t, overview(t, w, "alpha"))
	for _, out := range []string{
		"Search is slow today.", "Andy Example", "decides",
		"Results in a second", "Use a cache", "How fresh is enough",
		"## People", "## Requirements", "## Decisions", "## Questions", "Tech specs",
	} {
		assert.NotContains(t, got, out)
	}
}

func TestREADMEFollowsTheLayout(t *testing.T) {
	o := &index.Overview{
		Initiative: summary("initiative", iniA, "Alpha", ""),
		Slug:       "alpha",
		Ideas:      []index.PageEntry{{Summary: summary("idea", "idea_d1d1d1", "An idea", "")}},
		Tasks:      []index.PageEntry{{Summary: summary("task", "task_t1t1t1", "A task", "accepted")}},
	}
	from, to := strings.Index(layoutText, "{{if .Ideas}}"), strings.Index(layoutText, "{{if .Findings}}")
	require.GreaterOrEqual(t, from, 0)
	require.Greater(t, to, from)
	ideas, rest := layoutText[from:to], layoutText[:from]+layoutText[to:]
	moved := rest + "\n" + ideas

	t.Chdir(t.TempDir()) // no template file is near
	tmpl, err := parse(moved)
	require.NoError(t, err)
	page, err := render(tmpl, o, nil)
	require.NoError(t, err)

	order := func(page string) (int, int) {
		i, k := strings.Index(page, "\n\n## Ideas\n"), strings.Index(page, "\n\n## Tasks\n")
		require.GreaterOrEqual(t, i, 0, page)
		require.GreaterOrEqual(t, k, 0, page)
		return i, k
	}
	i, k := order(string(page))
	assert.Greater(t, i, k)
	i, k = order(readme(t, o))
	assert.Less(t, i, k)
}

func TestREADMEEndsWithTheBillOfMaterials(t *testing.T) {
	_, bom, found := strings.Cut(readmeWorkspace(t), "\n## Bill of materials\n\n")
	require.True(t, found)
	assert.Equal(t, 2, strings.Count(bom, "\n"), bom)
	assert.NotContains(t, bom, "\n#")
}

func TestREADMEEndsABOMLineWithItsSupplyAndSelectedPart(t *testing.T) {
	const before = "- Level shifter ([bom_a1a1a1](../../graph/bom-line/bom_a1a1a1.md))"
	for _, c := range []struct{ name, record, want string }{
		{"a selected part", bomLine("bom_a1a1a1", "Level shifter", "need", 2, "set_aside", "selected"),
			" ×2, need: Quad buffer ([part_b1b1b1](../../graph/part/part_b1b1b1.md))"},
		{"no selected part", bomLine("bom_a1a1a1", "Level shifter", "decide", 3, "candidate", "set_aside"), " ×3, decide"},
		{"no quantity", record("bom_a1a1a1", "Level shifter", "status: have", "part_of: "+iniA), ", have"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := workspace(t, map[string]string{
				"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
				"part/part_a1a1a1.md":        record("part_a1a1a1", "Buffer", "lifecycle: active"),
				"part/part_b1b1b1.md":        record("part_b1b1b1", "Quad buffer", "lifecycle: active"),
				"bom-line/bom_a1a1a1.md":     c.record,
			})
			got := readme(t, overview(t, w, "alpha"))
			assert.True(t, strings.HasSuffix(got, "\n## Bill of materials\n\n"+before+c.want+"\n"), got)
		})
	}
}
