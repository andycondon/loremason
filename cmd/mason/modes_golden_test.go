package main

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/pdftext"
	"github.com/andycondon/loremason/internal/testws"
)

// revisionFingerprint is a revision's fingerprint in a record's text.
var revisionFingerprint = regexp.MustCompile(`fp: "fp1:[0-9a-f]+"`)

// TestModesGolden pins, word for word, the output modes that no other
// golden-file test covers: find, show and where with --links, show with
// --review, sync with --dry-run, pages with and
// without --dry-run, write-part with a file and with --format, and init,
// status, gate, reopened, file-spot-check, symbols check and diff, held and pdf-text.
// Run with -update to rewrite testdata/modes.
func TestModesGolden(t *testing.T) {
	cases := []struct {
		name string
		// run sets up the workspace, runs mason and returns the workspace
		// whose root the transcript hides.
		run func(t *testing.T, sb *strings.Builder) *testws.Workspace
	}{
		{name: "find-links", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := newWorkspace(t, initiativeWorkspace(t))
			goldenRun(t, sb, "find", "--links", "index")
			return w
		}},
		{name: "show-links", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := newWorkspace(t, initiativeWorkspace(t))
			goldenRun(t, sb, "sync")
			goldenRun(t, sb, "show", "--links", "task_b2b2b2")
			return w
		}},
		{name: "show-review", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			root := reviewWorkspace(t, "ws", "bin/review")
			goldenRun(t, sb, "show", "--review", "bel_7k3m9q")
			return &testws.Workspace{Root: root}
		}},
		{name: "where-links", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := newWorkspace(t, initiativeWorkspace(t))
			goldenRun(t, sb, "where", "--links", "search")
			return w
		}},
		{name: "sync-dry-run", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := newWorkspace(t, initiativeWorkspace(t))
			goldenRun(t, sb, "sync", "--dry-run")
			return w
		}},
		{name: "write-part", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := writePartWorkspace(t, nil)
			file := writePartFile(t, w, exampleExtraction())
			var run strings.Builder
			goldenRun(t, &run, "write-part", file)
			id := newRecordOnDisk(t, w.Root, "part")
			goldenFile(t, &run, w, "graph/part/"+id+".md")
			// The revision's fingerprint covers the body, which holds today's date.
			text := revisionFingerprint.ReplaceAllString(run.String(), `fp: "<fp>"`)
			sb.WriteString(strings.ReplaceAll(text, id, "part_<id>"))
			return w
		}},
		{name: "file-spot-check", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w, id := writtenPart(t)
			report := writeReport(t, w, "confirmed", "confirmed")
			var run strings.Builder
			goldenRun(t, &run, "file-spot-check", "--part", id, report)
			rel := "graph/part/" + id + ".md"
			goldenFile(t, &run, w, "graph/evidence/"+newRecordOnDisk(t, w.Root, "evidence")+".md")
			run.WriteString("=== " + rel + ", the line about the check\n" + spotCheckLine(t, w, id) + "\n")
			sb.WriteString(strings.ReplaceAll(run.String(), id, "part_<id>"))
			return w
		}},
		{name: "write-part-record", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			useNoCommit(t)
			w := writePartWorkspace(t, nil)
			file := writePartFile(t, w, exampleExtraction())
			mustMason(t, "write-part", file)
			id := newRecordOnDisk(t, w.Root, "part")
			// The title gets a rating whose row changes, beside one no row gives.
			rel := "part/" + id + ".md"
			require.Contains(t, w.Read(rel), "5 V, 1.25 A linear")
			w.Write(rel, strings.Replace(w.Read(rel), "5 V, 1.25 A linear", "5 V, 12 V in, 1.25 A linear", 1))
			mustMason(t, "sync")
			writePartFile(t, w, rereadExtraction(t))
			var run strings.Builder
			goldenRun(t, &run, "write-part", "--record", id, file)
			goldenFile(t, &run, w, "graph/part/"+id+".md")
			// The revision's fingerprint covers the body, which holds today's date.
			text := revisionFingerprint.ReplaceAllString(run.String(), `fp: "<fp>"`)
			sb.WriteString(strings.ReplaceAll(text, id, "part_<id>"))
			return w
		}},
		{name: "write-part-format", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := newWorkspace(t, nil)
			goldenRun(t, sb, "write-part", "--format")
			return w
		}},
		{name: "pages", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := pagesWorkspace(t)
			goldenRun(t, sb, "pages")
			goldenRun(t, sb, "pages")
			return w
		}},
		{name: "pages-dry-run", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := pagesWorkspace(t)
			goldenRun(t, sb, "pages", "--dry-run")
			return w
		}},
		{name: "init", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			initEnv(t)
			dir := t.TempDir()
			t.Chdir(dir)
			goldenRun(t, sb, "init", "new-ws")
			return &testws.Workspace{Root: dir}
		}},
		{name: "status", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := newWorkspace(t, localTask(t, "status: proposed"))
			goldenRun(t, sb, "sync")
			goldenRun(t, sb, "status", "accepted", "task_g1g1g1")
			return w
		}},
		{name: "gate", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := newWorkspace(t, localTask(t, "status: accepted"))
			goldenRun(t, sb, "gate", "task_g1g1g1")
			return w
		}},
		{name: "reopened", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := newWorkspace(t, map[string]string{
				"belief/bel_7k3m9q.md": strings.Replace(testws.Belief, "status: held", "status: incorrect", 1),
				"task/task_9w4hzd.md":  task,
			})
			goldenRun(t, sb, "reopened")
			return w
		}},
		{name: "new-help", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			w := newWorkspace(t, map[string]string{})
			goldenRun(t, sb, "new", "task", "--help")
			return w
		}},
		{name: "symbols-check", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			dir := t.TempDir()
			t.Chdir(dir)
			writeTables(t, dir, map[string]string{"good.json": wellFormedTable, "bad.json": missingHashTable, "other.json": notATable})
			goldenRun(t, sb, "symbols", "check", "good.json")
			goldenRun(t, sb, "symbols", "check", "bad.json")
			goldenRun(t, sb, "symbols", "check", "other.json")
			return &testws.Workspace{Root: dir}
		}},
		{name: "symbols-diff", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			dir := t.TempDir()
			t.Chdir(dir)
			writeTables(t, dir, map[string]string{"old.json": oldTable, "new.json": newTable, "bad.json": missingHashTable})
			goldenRun(t, sb, "symbols", "diff", "old.json", "new.json")
			goldenRun(t, sb, "symbols", "diff", "old.json", "old.json")
			goldenRun(t, sb, "symbols", "diff", "old.json", "bad.json")
			goldenRun(t, sb, "symbols", "diff", "bad.json", "bad.json")
			return &testws.Workspace{Root: dir}
		}},
		{name: "held", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			records := sheetRecords()
			records["part/part_a1b2c3.md"] = strings.Replace(heldPart, "%s", "art_a1a1a1", 1)
			w := newWorkspace(t, records)
			putFile(t, w.Root, "inbox/new.pdf", "another sheet")
			useFiles(t, nil, "inbox/new.pdf")
			dir := t.TempDir()
			t.Chdir(dir)
			putFile(t, dir, "held.pdf", heldSheet)
			putFile(t, dir, "copied.pdf", "another sheet")
			putFile(t, dir, "unknown.pdf", "a third sheet")
			goldenRun(t, sb, "held", "held.pdf")
			goldenRun(t, sb, "held", "copied.pdf")
			goldenRun(t, sb, "held", "unknown.pdf")
			return w
		}},
		{name: "pdf-text", run: func(t *testing.T, sb *strings.Builder) *testws.Workspace {
			dir := t.TempDir()
			t.Chdir(dir)
			usePDF(t, "", nil,
				pdftext.Page{Number: 1, Text: "   Regulator\n\n                    5\n"},
				pdftext.Page{Number: 2},
				pdftext.Page{Number: 3, Text: "Ratings       Max\nInput         12 V\n"})
			goldenRun(t, sb, "pdf-text", "sheet.pdf")
			goldenRun(t, sb, "pdf-text", "--page", "3", "sheet.pdf")
			usePDF(t, "", nil, pdftext.Page{Number: 1})
			goldenRun(t, sb, "pdf-text", "drawing.pdf")
			return &testws.Workspace{Root: dir}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// The path is made absolute first: the init case changes folder.
			path, err := filepath.Abs(filepath.Join("testdata", "modes", c.name+".txt"))
			if err != nil {
				t.Fatal(err)
			}
			var sb strings.Builder
			w := c.run(t, &sb)
			got := normalise(w, sb.String())
			checkGolden(t, path, got)
		})
	}
}
