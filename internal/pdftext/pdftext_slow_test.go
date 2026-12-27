//go:build slow

package pdftext_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/pdftext"
)

// The content streams of the pages the tests draw: text, a picture and lines.
const (
	picture = "q 200 0 0 200 100 300 cm BI /W 2 /H 2 /CS /G /BPC 8 /F /AHx ID 00ff ff00> EI Q"
	drawing = "100 100 m 300 300 l S 100 300 200 100 re S"
	// undefinedFont draws with a font the page's resources don't have.
	undefinedFont = "BT /F9 12 Tf (x) Tj ET"
)

// nullPage, in place of a content stream, makes the page tree's entry null.
const nullPage = "null"

// printed is a page that reads title, then an indented row of two cells, then
// the page number printed on it.
func printed(title string, number int) string {
	return fmt.Sprintf("BT /F1 12 Tf 72 700 Td (%s) Tj 40 -20 Td (Voltage) Tj 200 0 Td (5V) Tj ET "+
		"BT /F1 12 Tf 300 40 Td (%d) Tj ET", title, number)
}

// writePDF writes a PDF with one page for each content stream, and returns its
// path. For nullPage the page tree still counts an entry, but it is null.
func writePDF(t *testing.T, dir, name string, contents ...string) string {
	t.Helper()
	var kids []string
	for i := range contents {
		kids = append(kids, fmt.Sprintf("%d 0 R", 4+2*i))
	}
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(kids)),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	for i, c := range contents {
		page := fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", 5+2*i)
		if c == nullPage {
			page = "null"
		}
		objects = append(objects, page,
			fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(c), c))
	}
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	var offsets []int
	for i, o := range objects {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, at := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", at)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte(b.String()), 0o644))
	return path
}

func needPDFToText(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext isn't installed")
	}
}

func TestRead(t *testing.T) {
	t.Parallel()
	needPDFToText(t)

	t.Run("The text comes with its PDF pages", func(t *testing.T) {
		path := writePDF(t, t.TempDir(), "sheet.pdf", printed("First", 5), printed("Second", 6), printed("Third", 7))

		pages, said, err := pdftext.Read(path, 0)

		require.NoError(t, err)
		assert.Empty(t, said)
		require.Len(t, pages, 3)
		for i, title := range []string{"First", "Second", "Third"} {
			assert.Equal(t, i+1, pages[i].Number)
			assert.Contains(t, pages[i].Text, title)
			// The row's indentation and the gap between its cells are kept.
			assert.Regexp(t, `\n +Voltage {5,}5V\n`, pages[i].Text)
			assert.Regexp(t, fmt.Sprintf(`(?m)^ +%d$`, 5+i), pages[i].Text)
		}
	})

	t.Run("A page with no text keeps its place", func(t *testing.T) {
		path := writePDF(t, t.TempDir(), "sheet.pdf", printed("First", 5), picture, printed("Third", 7))

		pages, _, err := pdftext.Read(path, 0)

		require.NoError(t, err)
		require.Len(t, pages, 3)
		assert.True(t, pages[1].Blank())
		assert.Equal(t, 3, pages[2].Number)
		assert.Contains(t, pages[2].Text, "Third")
	})

	t.Run("A sheet with no text at all", func(t *testing.T) {
		path := writePDF(t, t.TempDir(), "drawing.pdf", drawing)

		pages, _, err := pdftext.Read(path, 0)

		require.NoError(t, err)
		require.Len(t, pages, 1)
		assert.True(t, pages[0].Blank())
	})

	t.Run("what pdftotext complained of when it succeeds", func(t *testing.T) {
		path := writePDF(t, t.TempDir(), "sheet.pdf", undefinedFont)

		_, said, err := pdftext.Read(path, 0)

		require.NoError(t, err)
		assert.NotEmpty(t, said)
	})

	t.Run("The file isn't a PDF", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "notes.txt")
		require.NoError(t, os.WriteFile(path, []byte("not a PDF\n"), 0o644))

		pages, _, err := pdftext.Read(path, 0)

		assert.ErrorContains(t, err, path)
		assert.Empty(t, pages)
	})
}

func TestReadOnePage(t *testing.T) {
	t.Parallel()
	needPDFToText(t)
	path := writePDF(t, t.TempDir(), "sheet.pdf", printed("First", 5), printed("Second", 6), printed("Third", 7))

	pages, _, err := pdftext.Read(path, 2)

	require.NoError(t, err)
	require.Len(t, pages, 1)
	assert.Equal(t, 2, pages[0].Number)
	assert.Contains(t, pages[0].Text, "Second")

	_, _, err = pdftext.Read(path, 4)

	assert.ErrorContains(t, err, path)
}

func TestReadFailsWithoutTheOnePageAskedFor(t *testing.T) {
	t.Parallel()
	needPDFToText(t)

	for name, c := range map[string]struct {
		second string // the second of three pages
		page   int
	}{
		"nothing comes back":    {nullPage, 3},
		"every page comes back": {printed("Second", 6), 3000000000},
	} {
		t.Run(name, func(t *testing.T) {
			path := writePDF(t, t.TempDir(), "sheet.pdf", printed("First", 5), c.second, printed("Third", 7))

			pages, _, err := pdftext.Read(path, c.page)

			assert.ErrorContains(t, err, fmt.Sprintf("pdftotext gave no page %d of %s", c.page, path))
			assert.Empty(t, pages)
		})
	}
}

func TestReadAFileNameThatStartsWithADash(t *testing.T) {
	needPDFToText(t)
	dir := t.TempDir()
	writePDF(t, dir, "-sheet.pdf", printed("First", 5))
	t.Chdir(dir)

	pages, _, err := pdftext.Read("-sheet.pdf", 0)

	require.NoError(t, err)
	require.Len(t, pages, 1)
	assert.Contains(t, pages[0].Text, "First")
}
