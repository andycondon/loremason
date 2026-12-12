package page

import (
	"bytes"
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/index"
)

var update = flag.Bool("update", false, "rewrite the golden README with what is rendered")

// ---- Path ----

func TestPath(t *testing.T) {
	if got := Path("search-redesign"); got != "initiatives/search-redesign/README.md" {
		t.Errorf("Path = %q", got)
	}
}

// ---- README ----

// readmeWorkspace is an initiative with purpose, goals, people, a body, and
// one of each kind of record the page lists.
func readmeWorkspace(t *testing.T) string {
	w := workspace(t, map[string]string{
		"actor/" + andy + ".md":      "---\nid: " + andy + "\ntitle: Andy\nkind: person\ncreated: 2026-11-22\n---\n",
		"actor/" + ci + ".md":        "---\nid: " + ci + "\ntitle: CI bot\nkind: software_agent\ncreated: 2026-11-22\n---\n",
		"initiative/" + iniA + ".md": "---\nid: " + iniA + "\ntitle: Search [redesign]\nslug: search-redesign\nstatus: active\npurpose: Make search fast and findable.\ngoals:\n  - Answer a query in under 100 ms\n  - Rank by what people open\ninvolves:\n  - {to: " + ci + ", role: interested}\n  - {to: " + andy + ", role: decides}\ncreated: 2026-11-22\n---\n\nSearch is slow today.\n",
		"tech-spec/ts_c5r1tw.md":     record("ts_c5r1tw", "Index layout", "status: accepted", "part_of: "+iniA),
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
	})
	return string(README(overview(t, w, "search-redesign")))
}

func TestREADMEGolden(t *testing.T) {
	got := readmeWorkspace(t)
	const golden = "testdata/search-redesign.md"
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
	first := README(overview(t, w, "alpha"))
	if second := README(overview(t, w, "alpha")); !bytes.Equal(first, second) {
		t.Errorf("two renders differ:\n%s\n%s", first, second)
	}
}

func TestPageListsTechSpecs(t *testing.T) {
	w := workspace(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"tech-spec/ts_c5r1tw.md":     record("ts_c5r1tw", "Index layout", "status: accepted", "part_of: "+iniA),
		"tech-spec/dd_k3m9qx.md":     record("dd_k3m9qx", "Written as a design doc", "status: proposed", "part_of: "+iniA),
	})
	got := string(README(overview(t, w, "alpha")))
	for _, want := range []string{
		"## Tech specs\n",
		"[Index layout](../../graph/tech-spec/ts_c5r1tw.md): accepted",
		"[Written as a design doc](../../graph/tech-spec/dd_k3m9qx.md): proposed",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the page lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Design docs") {
		t.Errorf("the page has a Design docs heading:\n%s", got)
	}
}

func TestREADMEOmitsEmptySections(t *testing.T) {
	w := workspace(t, map[string]string{"initiative/" + iniA + ".md": initiative(iniA, "alpha")})
	got := string(README(overview(t, w, "alpha")))
	for _, h := range []string{"## Goals", "## People", "## Tech specs", "## PRDs", "## Tasks"} {
		if strings.Contains(got, h) {
			t.Errorf("an empty section is shown: %s\n%s", h, got)
		}
	}
	if !strings.HasPrefix(got, "# Initiative alpha\n\n"+Marker+"\n") {
		t.Errorf("the page should start with the title and the marker:\n%s", got)
	}
}

func TestREADMEListsPromotedTasksWithTheirIssue(t *testing.T) {
	promoted := "---\nid: task_p1p1p1\ntitle: Ship [it]\nstatus: accepted\npart_of: " + iniA + "\ntracked_in: [art_a1a1a1]\ncreated: 2026-11-22\n---\n\nSee the issue.\n"
	w := workspace(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"artifact/art_a1a1a1.md":     record("art_a1a1a1", "Issue", "kind: issue", "url: https://github.com/o/r/issues/1"),
		"task/task_p1p1p1.md":        promoted,
		"task/task_t1t1t1.md":        task("task_t1t1t1", "Local", iniA),
	})
	got := string(README(overview(t, w, "alpha")))
	if want := "\n## Promoted tasks\n\n- [Ship \\[it\\]](https://github.com/o/r/issues/1): accepted\n"; !strings.Contains(got, want) {
		t.Errorf("missing %q in:\n%s", want, got)
	}
	tasks := got[strings.Index(got, "## Tasks"):strings.Index(got, "## Promoted tasks")]
	if strings.Contains(tasks, "Ship") || !strings.Contains(tasks, "Local") {
		t.Errorf("the Tasks section should list only the local task:\n%s", tasks)
	}
}

func TestREADMEEscapesAndLinksRelatively(t *testing.T) {
	w := workspace(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"task/task_t1t1t1.md":        task("task_t1t1t1", "A [link] and `code`", iniA),
	})
	got := string(README(overview(t, w, "alpha")))
	if want := "- [A \\[link\\] and \\`code\\`](../../graph/task/task_t1t1t1.md): accepted, todo\n"; !strings.Contains(got, want) {
		t.Errorf("missing %q in:\n%s", want, got)
	}
}

func TestREADMEEscapesEachSegmentOfALinkPath(t *testing.T) {
	o := &index.Overview{
		Initiative: index.Summary{ID: iniA, Title: "Alpha", Path: "graph/initiative/" + iniA + ".md"},
		Slug:       "alpha",
		Tasks: []index.PageEntry{{
			Summary: index.Summary{ID: "task_t1t1t1", Title: "T", Status: "accepted", Path: "graph/my tasks/50%#1 (a)?.md"},
		}},
	}
	got := string(README(o))
	if want := "- [T](../../graph/my%20tasks/50%25%231%20%28a%29%3F.md): accepted\n"; !strings.Contains(got, want) {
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
	got := string(README(overview(t, w, "alpha")))
	a, b, c := strings.Index(got, "[apple]"), strings.Index(got, "[banana]"), strings.Index(got, "[Cherry]")
	if a < 0 || !(a < b && b < c) {
		t.Errorf("tasks should read apple, banana, Cherry:\n%s", got)
	}
}

// The page lists an initiative's requirements, each with the status it
// holds: its PRD's.
func TestPageListsTheHeldStatus(t *testing.T) {
	w := workspace(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"prd/prd_a1a1a1.md":          record("prd_a1a1a1", "Search", "status: proposed", "part_of: "+iniA),
		"requirement/req_a1a1a1.md":  record("req_a1a1a1", "Results in a second", "statement: Results in a second", "status: accepted", "part_of: [prd_a1a1a1]"),
	})
	got := string(README(overview(t, w, "alpha")))
	want := "\n## Requirements\n\n- [Results in a second](../../graph/requirement/req_a1a1a1.md): proposed\n"
	if !strings.Contains(got, want) {
		t.Errorf("want %q in:\n%s", want, got)
	}
}
