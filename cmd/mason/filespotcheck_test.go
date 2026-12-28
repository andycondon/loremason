package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/testws"
)

// writeReport writes a spot check's report, one row per verdict, at the
// workspace's root and returns its path.
func writeReport(t *testing.T, w *testws.Workspace, verdicts ...string) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("Checked against the sheet.\n\n| Item | Record says | Sheet says | Page | Verdict |\n| --- | --- | --- | --- | --- |\n")
	for i, v := range verdicts {
		fmt.Fprintf(&b, "| Item %d | 1 V | 1 V | 4 | %s |\n", i+1, v)
	}
	path := filepath.Join(w.Root, "report.md")
	require.NoError(t, os.WriteFile(path, []byte(b.String()), 0o644))
	return path
}

// spotCheckLine is the line about the spot check in the part record id.
func spotCheckLine(t *testing.T, w *testws.Workspace, id string) string {
	t.Helper()
	for line := range strings.Lines(w.Read("part/" + id + ".md")) {
		if strings.HasPrefix(line, "- Spot check:") {
			return strings.TrimRight(line, "\n")
		}
	}
	require.Fail(t, "the part record has no spot check line")
	return ""
}

// addSheet gives the part record id a second datasheet, and returns that
// artifact's ID.
func addSheet(t *testing.T, w *testws.Workspace, id string) string {
	t.Helper()
	const second = "art_e2e2e2"
	w.Write("artifact/"+second+".md", fileArtifact(second, "datasheets/b.pdf", testws.SumHex([]byte("sheet b"))))
	require.NoError(t, os.WriteFile(filepath.Join(w.Root, "datasheets", "b.pdf"), []byte("sheet b"), 0o644))
	rel := "part/" + id + ".md"
	text := w.Read(rel)
	n := nodeOnDisk(t, w.Root, id)
	require.Len(t, n.Links("datasheets"), 1)
	require.Contains(t, text, "datasheets:")
	w.Write(rel, strings.Replace(text, "datasheets:", "datasheets:\n  - "+second, 1))
	require.Len(t, nodeOnDisk(t, w.Root, id).Links("datasheets"), 2)
	return second
}

func TestFileSpotCheck(t *testing.T) {
	t.Run("The result is filed as evidence", func(t *testing.T) {
		w, id := writtenPart(t)
		verdicts := []string{"wrong", "not found"}
		for range 10 {
			verdicts = append(verdicts, "confirmed")
		}
		path := writeReport(t, w, verdicts...)
		report, err := os.ReadFile(path)
		require.NoError(t, err)

		out := mustMason(t, "file-spot-check", "--part", id, "--fixed", "Item 1 now says 2 V.", path)

		ev := newRecordOnDisk(t, w.Root, "evidence")
		n := nodeOnDisk(t, w.Root, ev)
		require.Len(t, n.Links("about"), 1)
		assert.Equal(t, id, n.Links("about")[0].Target.ID)
		require.Len(t, n.Links("from"), 1)
		assert.Equal(t, writePartSheet, n.Links("from")[0].Target.ID)
		text := w.Read("evidence/" + ev + ".md")
		assert.Contains(t, text, string(report))
		assert.Contains(t, text, "Item 1 now says 2 V.")
		assert.Contains(t, out, ev+".md")
		assert.Contains(t, out, id+".md")
		assert.Contains(t, spotCheckLine(t, w, id), ev)
	})

	t.Run("--from names one of several datasheets", func(t *testing.T) {
		w, id := writtenPart(t)
		second := addSheet(t, w, id)

		mustMason(t, "file-spot-check", "--part", id, "--from", second, writeReport(t, w, "confirmed"))

		n := nodeOnDisk(t, w.Root, newRecordOnDisk(t, w.Root, "evidence"))
		require.Len(t, n.Links("from"), 1)
		assert.Equal(t, second, n.Links("from")[0].Target.ID)
	})
}

func TestFileSpotCheckRefusesAndChangesNothing(t *testing.T) {
	// refused runs file-spot-check, which must exit with code, write no
	// evidence and no activity, and leave every file as it was. It returns
	// what it wrote to stderr.
	refused := func(t *testing.T, w *testws.Workspace, code int, args ...string) string {
		t.Helper()
		before := snapshot(t, w)
		got, out, errOut := mason(append([]string{"file-spot-check"}, args...)...)
		assert.Equal(t, code, got, errOut)
		assert.Empty(t, out)
		sameFiles(t, w, before)
		return errOut
	}

	t.Run("A report it can't count", func(t *testing.T) {
		w, id := writtenPart(t)
		path := writeReport(t, w, "confirmed", "probably")

		errOut := refused(t, w, 1, "--part", id, path)

		assert.Contains(t, errOut, path)
		assert.Contains(t, errOut, "nothing was filed")
		assert.Contains(t, errOut, `"probably"`)
	})

	t.Run("a record that isn't a part", func(t *testing.T) {
		w, _ := writtenPart(t)

		errOut := refused(t, w, 1, "--part", writePartSheet, writeReport(t, w, "confirmed"))

		assert.Contains(t, errOut, "isn't a part record")
	})

	t.Run("a check already filed", func(t *testing.T) {
		w, id := writtenPart(t)
		path := writeReport(t, w, "confirmed")
		mustMason(t, "file-spot-check", "--part", id, path)

		errOut := refused(t, w, 1, "--part", id, path)

		assert.Contains(t, errOut, "Spot check: pending")
	})

	t.Run("several datasheets and no --from", func(t *testing.T) {
		w, id := writtenPart(t)
		second := addSheet(t, w, id)

		errOut := refused(t, w, 1, "--part", id, writeReport(t, w, "confirmed"))

		assert.Contains(t, errOut, "--from")
		assert.Contains(t, errOut, writePartSheet)
		assert.Contains(t, errOut, second)
	})

	t.Run("an artifact that isn't the part's", func(t *testing.T) {
		w, id := writtenPart(t)
		other := "art_f3f3f3"
		w.Write("artifact/"+other+".md", fileArtifact(other, "datasheets/a.pdf", testws.SumHex([]byte("sheet v1"))))

		errOut := refused(t, w, 1, "--part", id, "--from", other, writeReport(t, w, "confirmed"))

		assert.Contains(t, errOut, "isn't a datasheet of")
	})

	t.Run("a part record that can't be rewritten", func(t *testing.T) {
		t.Setenv("LOREMASON_SESSION", sessionKey)
		w, id := writtenPart(t)
		rel := "part/" + id + ".md"
		w.Write(rel, strings.Replace(w.Read(rel), "\ncreated:", "\nbogus: 1\ncreated:", 1))

		errOut := refused(t, w, 1, "--part", id, writeReport(t, w, "confirmed"))

		assert.Contains(t, errOut, "nothing was filed")
		assert.Contains(t, errOut, "errors")
	})

	t.Run("usage", func(t *testing.T) {
		w, id := writtenPart(t)
		path := writeReport(t, w, "confirmed")

		refused(t, w, 2, "--part", id)
		refused(t, w, 2, path)
		refused(t, w, 2, "--part", id, "--fixed", " ", path)
	})
}
