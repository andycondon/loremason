package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/extraction"
	"github.com/andycondon/loremason/internal/testws"
)

// writePartSheet is the artifact the example extraction names, once
// exampleExtraction has put its ID in.
const writePartSheet = "art_d1d1d1"

// writePartWorkspace is a workspace holding the datasheet's artifact, which
// records the example's decimal point, its file and the records given.
func writePartWorkspace(t *testing.T, records map[string]string) *testws.Workspace {
	t.Helper()
	artifact := fileArtifact(writePartSheet, "datasheets/a.pdf", testws.SumHex([]byte("sheet v1")))
	files := map[string]string{
		"artifact/" + writePartSheet + ".md": strings.Replace(artifact, "created:", "conventions: {decimal_marker: point}\ncreated:", 1),
	}
	for name, text := range records {
		files[name] = text
	}
	w := newWorkspace(t, files)
	require.NoError(t, os.MkdirAll(filepath.Join(w.Root, "datasheets"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(w.Root, "datasheets", "a.pdf"), []byte("sheet v1"), 0o644))
	return w
}

// exampleExtraction is the format's own example, about the artifact of
// writePartWorkspace.
func exampleExtraction() string {
	return strings.Replace(extraction.Format(), "art_xxxxxx", writePartSheet, 1)
}

// rereadExtraction is the example file read again: the lifecycle and a value
// have changed, a rating has another item, the summary is new and there is a
// second erratum.
func rereadExtraction(t *testing.T) string {
	t.Helper()
	text := exampleExtraction()
	for _, change := range [][2]string{
		{"lifecycle: unknown ", "lifecycle: active  "},
		{`max: "12"`, `max: "14"`},
		{"item: Reverse voltage", "item: Reverse voltage, absolute"},
		{"A linear regulator that gives", "A low-dropout regulator that gives"},
		{"\nnot_stated:", "\n  - {id: \"E2\", summary: \"the reference drifts when cold\", applies_to: \"revision B\", " +
			"workaround: \"none\", page: 15, read_from: text}\n\nnot_stated:"},
	} {
		require.Equal(t, 1, strings.Count(text, change[0]), "%q in the example file", change[0])
		text = strings.Replace(text, change[0], change[1], 1)
	}
	return text
}

// writtenPart writes the example file's part record, synced, into a new
// workspace, and returns the workspace and the record's ID.
func writtenPart(t *testing.T) (w *testws.Workspace, id string) {
	t.Helper()
	w = writePartWorkspace(t, nil)
	mustMason(t, "write-part", writePartFile(t, w, exampleExtraction()))
	return w, newRecordOnDisk(t, w.Root, "part")
}

// writePartFile writes text as an extraction file at the workspace's root and
// returns its path.
func writePartFile(t *testing.T, w *testws.Workspace, text string) string {
	t.Helper()
	p := filepath.Join(w.Root, "extraction.yaml")
	require.NoError(t, os.WriteFile(p, []byte(text), 0o644))
	return p
}

// partFiles is the names of the workspace's part records.
func partFiles(t *testing.T, w *testws.Workspace) []string {
	t.Helper()
	paths, err := filepath.Glob(w.Path("part/*.md"))
	require.NoError(t, err)
	return paths
}

// unsyncedPart is a part no sync has pinned, so write-part's sync writes it,
// and a change to it under the sync refuses the commit.
func unsyncedPart() map[string]string {
	return map[string]string{"part/part_a1b2c3.md": strings.Replace(heldPart, "%s", writePartSheet, 1)}
}

// runWritePart runs write-part with between at the sync's seam.
func runWritePart(between func(), args ...string) (code int, out, errOut string) {
	app := &cli.App{Name: "mason", Commands: []*cli.Command{newWritePartCmd(between)}}
	var o, e bytes.Buffer
	code = app.Run(append([]string{"write-part"}, args...), &o, &e)
	return code, o.String(), e.String()
}

func TestWritePart(t *testing.T) {
	w := writePartWorkspace(t, nil)
	file := writePartFile(t, w, exampleExtraction())

	code, out, errOut := mason("write-part", file)

	require.Zero(t, code, errOut)
	id := newRecordOnDisk(t, w.Root, "part")
	require.Len(t, partFiles(t, w), 1)
	rel := "part/" + id + ".md"
	record := w.Read(rel)
	assert.Contains(t, record, "id: "+id+"\n")
	assert.Contains(t, record, "title: 'Example Corp EX1234: ")
	assert.Contains(t, record, "manufacturer: Example Corp\n")
	assert.Contains(t, record, "part_number: EX1234\n")
	assert.Contains(t, record, writePartSheet)
	assert.Contains(t, out, id+".md\n")
	assert.Contains(t, out, "0 errors, 0 warnings\n")

	code, out, errOut = mason("sync")
	require.Zero(t, code, errOut)
	assert.Equal(t, "nothing to sync\n", out)
	assert.Equal(t, record, w.Read(rel))
}

func TestWritePartShowsThatTwoRecordsNameThePart(t *testing.T) {
	for _, filed := range []string{"part_000000", "part_zzzzzz"} {
		t.Run(filed, func(t *testing.T) {
			text := strings.Replace(heldPart, "%s", writePartSheet, 1)
			text = strings.NewReplacer("part_a1b2c3", filed, "Acme", "Example Corp", "AC100", "EX1234").Replace(text)
			w := writePartWorkspace(t, map[string]string{"part/" + filed + ".md": text})
			file := writePartFile(t, w, exampleExtraction())

			code, out, errOut := mason("write-part", file)

			require.Zero(t, code, errOut)
			assert.Contains(t, out, filed)
			assert.Contains(t, out, "warning: ")
			assert.Contains(t, out, "0 errors, 1 warning\n")
		})
	}
}

func TestWritePartSyncsAfterAFileChangedOnce(t *testing.T) {
	w := writePartWorkspace(t, unsyncedPart())
	file := writePartFile(t, w, exampleExtraction())
	calls := 0

	code, out, errOut := runWritePart(func() {
		if calls++; calls == 1 {
			w.Write("part/part_a1b2c3.md", w.Read("part/part_a1b2c3.md")+"\nMore.\n")
		}
	}, file)

	require.Zero(t, code, errOut)
	assert.Equal(t, 2, calls)
	assert.NotContains(t, errOut, "run `mason sync`")
	assert.Contains(t, out, "0 errors, 0 warnings\n")
	code, out, errOut = mason("sync")
	require.Zero(t, code, errOut)
	assert.Equal(t, "nothing to sync\n", out)
}

func TestWritePartAsksForASyncWhenFilesKeepChanging(t *testing.T) {
	w := writePartWorkspace(t, unsyncedPart())
	file := writePartFile(t, w, exampleExtraction())
	calls := 0

	code, out, errOut := runWritePart(func() {
		calls++
		w.Write("part/part_a1b2c3.md", w.Read("part/part_a1b2c3.md")+"\nMore.\n")
	}, file)

	require.Zero(t, code, errOut)
	assert.Equal(t, syncTries, calls)
	assert.Contains(t, errOut, "run `mason sync`")
	assert.Contains(t, out, "and the held files it touches: 0 errors")
}

func TestWritePartIgnoresAnotherRecordsError(t *testing.T) {
	w := writePartWorkspace(t, map[string]string{"task/task_9w4hzd.md": "---\nid: task_9w4hzd\n---\n"})
	file := writePartFile(t, w, exampleExtraction())

	code, out, errOut := mason("write-part", file)

	require.Zero(t, code, errOut)
	assert.Contains(t, out, "0 errors, 0 warnings\n")
	code, _, _ = mason("validate", "task_9w4hzd")
	assert.Equal(t, 1, code, "the other record has an error")
}

func TestWritePartFailsOnItsOwnRecordsError(t *testing.T) {
	w := writePartWorkspace(t, nil)
	file := writePartFile(t, w, exampleExtraction())

	// The seam is after the record is written and before it is validated. A
	// second call writes the same lifecycle again.
	lifecycle := regexp.MustCompile(`(?m)^lifecycle: .*$`)
	code, out, errOut := runWritePart(func() {
		rel := "part/" + newRecordOnDisk(t, w.Root, "part") + ".md"
		w.Write(rel, lifecycle.ReplaceAllString(w.Read(rel), "lifecycle: retired"))
	}, file)

	assert.Equal(t, 1, code, errOut)
	require.Len(t, partFiles(t, w), 1)
	path := partFiles(t, w)[0]
	assert.Contains(t, out, path+"\n")
	assert.Regexp(t, `(?m)^graph/part/`+regexp.QuoteMeta(filepath.Base(path))+`:\d+: error: .*lifecycle`, out)
}

func TestWritePartWritesNothingFromABadFile(t *testing.T) {
	for name, tc := range map[string]struct{ text, want string }{
		"an unknown artifact": {strings.Replace(exampleExtraction(), writePartSheet, "art_nosuch", 1), "datasheet.artifact"},
	} {
		t.Run(name, func(t *testing.T) {
			w := writePartWorkspace(t, nil)
			file := writePartFile(t, w, tc.text)

			code, out, errOut := mason("write-part", file)

			assert.Equal(t, 1, code)
			assert.Empty(t, out)
			assert.Contains(t, errOut, file)
			assert.Contains(t, errOut, tc.want)
			assert.Empty(t, partFiles(t, w))
		})
	}
}

func TestWritePartRefusesAFaultyFile(t *testing.T) {
	change := func(old, new string) string {
		require.Equal(t, 1, strings.Count(exampleExtraction(), old), old)
		return strings.Replace(exampleExtraction(), old, new, 1)
	}
	const noPage = "rating 3 (Reverse voltage): no page"
	const differs = "in the file it is a decimal comma, and on the datasheet's artifact " + writePartSheet +
		" it is a decimal point"
	noPageText := change("    page: 5\n", "")
	// lines is the number of faults in the refusal, one to a line.
	for name, tc := range map[string]struct {
		text  string
		lines int
		wants []string
	}{
		"text that isn't YAML": {"part: [", 1, []string{"line 1: not valid YAML"}},
		"a field the format lacks": {
			change("  lifecycle: unknown", "  colour: red\n  lifecycle: unknown"), 1,
			[]string{"the format has no field `part.colour`"},
		},
		"a rating with no page": {noPageText, 1, []string{noPage}},
		"a decimal comma against a point": {
			change("decimal_marker: point", "decimal_marker: comma"), 1, []string{differs},
		},
		"a rating with no page and a decimal comma against a point": {
			strings.Replace(noPageText, "decimal_marker: point", "decimal_marker: comma", 1), 2,
			[]string{noPage, differs},
		},
		"a rating with no page and an unknown artifact": {
			strings.Replace(noPageText, writePartSheet, "art_nosuch", 1), 2,
			[]string{noPage, "datasheet.artifact: "},
		},
		"no artifact": {
			change("artifact: "+writePartSheet, `artifact: ""`), 1, []string{"datasheet.artifact"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := writePartWorkspace(t, nil)
			file := writePartFile(t, w, tc.text)
			before := snapshot(t, w)

			code, out, errOut := mason("write-part", file)

			assert.Equal(t, 1, code)
			assert.Empty(t, out)
			_, faults, found := strings.Cut(errOut, file+": no record was written:\n")
			require.True(t, found, errOut)
			assert.Len(t, strings.Split(strings.TrimSpace(faults), "\n"), tc.lines, errOut)
			for _, want := range tc.wants {
				assert.Contains(t, faults, want)
			}
			assert.Empty(t, partFiles(t, w))
			sameFiles(t, w, before)
		})
	}
}

func TestWritePartWithNoMarkerSettled(t *testing.T) {
	w := writePartWorkspace(t, map[string]string{
		"artifact/" + writePartSheet + ".md": fileArtifact(writePartSheet, "datasheets/a.pdf", testws.SumHex([]byte("sheet v1"))),
	})
	file := writePartFile(t, w, strings.Replace(exampleExtraction(), "decimal_marker: point", "decimal_marker: null", 1))

	code, out, errOut := mason("write-part", file)

	require.Zero(t, code, errOut)
	assert.Len(t, partFiles(t, w), 1)
	assert.Contains(t, out, "0 errors, 0 warnings\n")
}

func TestWritePartUpdatesTheFiledRecord(t *testing.T) {
	useNoCommit(t)
	w, id := writtenPart(t)
	rel := "part/" + id + ".md"
	checked := strings.Replace(w.Read(rel), "Spot check: pending", "Spot check: done", 1)
	require.Contains(t, checked, "Spot check: done")
	require.Contains(t, checked, "5 V, 1.25 A linear")
	checked = strings.Replace(checked, "5 V, 1.25 A linear", "12 V, 1.25 A linear", 1)
	w.Write(rel, checked)
	mustMason(t, "sync")

	code, stdout, stderr := mason("write-part", "--record", id, writePartFile(t, w, rereadExtraction(t)))

	require.Equal(t, 0, code, "stderr = %q", stderr)
	assert.True(t, strings.HasPrefix(stdout, filepath.Join(w.Root, "graph", "part", id+".md")+"\n"), "stdout = %q", stdout)
	assert.Contains(t, stdout, "0 errors")
	assert.Equal(t, id, newRecordOnDisk(t, w.Root, "part"), "there is still one part record")
	got := w.Read(rel)
	assert.Contains(t, got, "id: "+id+"\n")
	assert.Contains(t, got, "title: 'Example Corp EX1234: 14 V, 1.25 A linear regulator'\n")
	assert.Contains(t, got, "lifecycle: active\n")
	for _, want := range []string{"A low-dropout regulator that gives", "14", "Reverse voltage, absolute",
		"the reference drifts when cold", "Spot check: pending"} {
		assert.Contains(t, got, want)
	}
	assert.NotContains(t, got, "A linear regulator that gives")
	assert.NotContains(t, got, "Spot check: done")

	before := snapshot(t, w)
	mustMason(t, "sync")
	sameFiles(t, w, before)
}

func TestWritePartSaysTheRecordAlreadyHoldsTheFile(t *testing.T) {
	useNoCommit(t)
	w, id := writtenPart(t)
	before := snapshot(t, w)

	code, stdout, stderr := mason("write-part", "--record", id, filepath.Join(w.Root, "extraction.yaml"))

	require.Equal(t, 0, code, "stderr = %q", stderr)
	assert.Contains(t, stdout, "the record already holds this\n")
	assert.Contains(t, stdout, "0 errors")
	sameFiles(t, w, before)
}

func TestWritePartPrintsTheUnmatchedRowsAndPasses(t *testing.T) {
	useNoCommit(t)
	w, id := writtenPart(t)

	code, stdout, stderr := mason("write-part", "--record", id, writePartFile(t, w, rereadExtraction(t)))

	require.Equal(t, 0, code, "stderr = %q", stderr)
	assert.Contains(t, stdout, "New rows that weren't matched:")
	assert.Contains(t, stdout, "Filed rows that weren't matched:")
	assert.Contains(t, stdout, "Reverse voltage, absolute")
}

func TestWritePartOpensABreakingRevisionOfAPinnedRecord(t *testing.T) {
	useNoCommit(t)
	w, id := writtenPart(t)
	rel := "part/" + id + ".md"
	fp := revisionFingerprint.FindString(w.Read(rel))
	require.NotEmpty(t, fp)
	// Nothing pins a link to a part, so the link is written with its pin and
	// left unsynced.
	w.Write("bom-line/bom_a1a1a1.md", "---\nid: bom_a1a1a1\ntitle: Regulator\nstatus: decide\nquantity: 1\n"+
		"mentions: [{to: "+id+", rev: 1, "+fp+"}]\ncreated: 2026-11-22\n---\n")
	changed := strings.Replace(exampleExtraction(), `max: "12"`, `max: "14"`, 1)

	code, stdout, stderr := mason("write-part", "--record", id, writePartFile(t, w, changed))

	require.Equal(t, 0, code, "stderr = %q", stderr)
	assert.Contains(t, stdout, "open revision 2 (breaking)")
	assert.Contains(t, w.Read(rel), "rev: 2")
}

func TestWritePartRefusesAnUpdateAndChangesNothing(t *testing.T) {
	cases := []struct {
		name   string
		record string // the written part's ID when empty
		file   string
		want   string
	}{
		{"a bad file", "", "part: {manufacturer: Example Corp}\n", "part.part_number"},
		{"another decimal marker", "", strings.Replace(exampleExtraction(), "decimal_marker: point", "decimal_marker: comma", 1), "marker"},
		{"an ID that doesn't exist", "part_z9z9z9", exampleExtraction(), "no record is called"},
		{"a record that isn't a part", writePartSheet, exampleExtraction(), "isn't a part record"},
		{"a file for another part number", "", strings.Replace(exampleExtraction(), "part_number: EX1234", "part_number: EX9999", 1), "EX9999"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			useNoCommit(t)
			w, id := writtenPart(t)
			if c.record != "" {
				id = c.record
			}
			file := writePartFile(t, w, c.file)
			before := snapshot(t, w)

			code, stdout, stderr := mason("write-part", "--record", id, file)

			assert.Equal(t, 1, code)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, "the record wasn't changed")
			assert.Contains(t, stderr, c.want)
			sameFiles(t, w, before)
		})
	}
}

func TestWritePartUsage(t *testing.T) {
	t.Setenv("LOREMASON_WORKSPACE", "")
	t.Chdir(t.TempDir())
	for _, args := range [][]string{
		{"write-part"},
		{"write-part", "--format", "extraction.yaml"},
		{"write-part", "--record", "part_a1b2c3"},
		{"write-part", "--record", "part_a1b2c3", "--format"},
	} {
		code, out, _ := mason(args...)
		assert.Equal(t, 2, code, args)
		assert.Empty(t, out, args)
	}

	code, out, errOut := mason("write-part", "--format")

	assert.Zero(t, code, errOut)
	assert.Equal(t, extraction.Format(), out)
}

func TestWritePartNamesARecordThatCitesRewrittenWordingAndChangesNone(t *testing.T) {
	useNoCommit(t)
	const was, now, item = "470 to 1,000 µF", "470 to 1000 µF", "Input voltage, recommended"
	extracted := exampleExtraction()
	require.Contains(t, extracted, `condition: ""`)
	filed := strings.Replace(extracted, `condition: ""`, `condition: "`+was+`"`, 1)
	w, id := writtenPart(t)
	mustMason(t, "write-part", "--record", id, writePartFile(t, w, filed))
	const chain = "chain/chain_c1c1c1.md"
	w.Write(chain, `---
id: chain_c1c1c1
title: 5 V rail
current: 1 A
accepts: []
part_of: []
elements:
  - {id: e1, title: Wall adapter, role: supply, voltage: {value: 9 V, source: bench measurement}, current_rating: {value: 5 A, source: label}}
  - {id: e2, title: Regulator, role: load, part: `+id+`, voltage: {value: 6 V, rating: "`+item+`", condition: "`+was+`"}}
created: 2026-11-22
---

A chain.
`)
	mustMason(t, "sync")
	mustMason(t, "sync")
	before := w.Read(chain)

	// The reread rewrites the wording the chain cites and changes the value.
	reread := strings.Replace(filed, was, now, 1)
	require.Contains(t, reread, `min: "6"`)
	out := mustMason(t, "write-part", "--record", id,
		writePartFile(t, w, strings.Replace(reread, `min: "6"`, `min: "7"`, 1)))

	assert.Contains(t, out, "Records that cite wording whose numbers changed:\n"+
		"- chain_c1c1c1 (chain) 5 V rail: e2, voltage\n"+
		"  old: Item: "+item+"; Condition: "+was+"\n"+
		"  new: Item: "+item+"; Condition: "+now+"\n")
	assert.Contains(t, out, "Values that changed:")
	assert.Equal(t, before, w.Read(chain))
	mustMason(t, "sync")
	assert.Equal(t, before, w.Read(chain))
}
