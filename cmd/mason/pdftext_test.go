package main

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/andycondon/loremason/internal/pdftext"
)

// pdfAsked is one call of readPDF.
type pdfAsked struct {
	path string
	page int
}

// usePDF stands in for pdftotext: it gives the pages, or the one asked for,
// with said and err, and records each call.
func usePDF(t *testing.T, said string, err error, pages ...pdftext.Page) *[]pdfAsked {
	t.Helper()
	asked := &[]pdfAsked{}
	old := readPDF
	readPDF = func(path string, page int) ([]pdftext.Page, string, error) {
		*asked = append(*asked, pdfAsked{path, page})
		if page > 0 && page <= len(pages) {
			return pages[page-1 : page], said, err
		}
		return pages, said, err
	}
	t.Cleanup(func() { readPDF = old })
	return asked
}

// threePages is a sheet whose printed page numbers start at 5.
func threePages() []pdftext.Page {
	return []pdftext.Page{
		{Number: 1, Text: "  Regulator\n\n      5\n"},
		{Number: 2, Text: "Ratings     Max\nInput       12 V\n      6\n"},
		{Number: 3, Text: "Package\n      7"},
	}
}

func TestPDFText(t *testing.T) {
	// No workspace: the command needs none.
	t.Setenv("LOREMASON_WORKSPACE", "")
	t.Chdir(t.TempDir())

	t.Run("The text comes with its PDF pages", func(t *testing.T) {
		asked := usePDF(t, "", nil, threePages()...)

		code, out, errOut := mason("pdf-text", "sheet.pdf")

		assert.Zero(t, code, errOut)
		assert.Empty(t, errOut)
		assert.Equal(t, "=== page 1 ===\n  Regulator\n\n      5\n"+
			"=== page 2 ===\nRatings     Max\nInput       12 V\n      6\n"+
			"=== page 3 ===\nPackage\n      7\n", out)
		assert.Equal(t, []pdfAsked{{"sheet.pdf", 0}}, *asked)
	})

	t.Run("A page with no text keeps its place", func(t *testing.T) {
		usePDF(t, "", nil, pdftext.Page{Number: 1, Text: "one\n"}, pdftext.Page{Number: 2, Text: "\n  \n"}, pdftext.Page{Number: 3, Text: "three\n"})

		code, out, errOut := mason("pdf-text", "sheet.pdf")

		assert.Zero(t, code, errOut)
		assert.Equal(t, "=== page 1 ===\none\n=== page 2: no text ===\n=== page 3 ===\nthree\n", out)
	})

	t.Run("A sheet with no text at all", func(t *testing.T) {
		usePDF(t, "", nil, pdftext.Page{Number: 1}, pdftext.Page{Number: 2, Text: "\n"})

		code, out, errOut := mason("pdf-text", "drawing.pdf")

		assert.Zero(t, code, errOut)
		assert.Equal(t, "The sheet has no text: read it from its pages' images.\n", out)
	})

	t.Run("The tool it needs is missing", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())

		code, out, errOut := mason("pdf-text", "sheet.pdf")

		assert.Equal(t, 1, code)
		assert.Empty(t, out)
		assert.Contains(t, errOut, "pdftotext")
		assert.Contains(t, errOut, "Poppler provides it")
	})

	t.Run("one page", func(t *testing.T) {
		asked := usePDF(t, "", nil, threePages()...)

		code, out, errOut := mason("pdf-text", "--page", "2", "sheet.pdf")

		assert.Zero(t, code, errOut)
		assert.Equal(t, "=== page 2 ===\nRatings     Max\nInput       12 V\n      6\n", out)
		assert.Equal(t, []pdfAsked{{"sheet.pdf", 2}}, *asked)
	})

	t.Run("one page with no text says nothing about the sheet", func(t *testing.T) {
		usePDF(t, "", nil, pdftext.Page{Number: 1})

		code, out, errOut := mason("pdf-text", "--page", "1", "sheet.pdf")

		assert.Zero(t, code, errOut)
		assert.Equal(t, "=== page 1: no text ===\n", out)
	})

	t.Run("a page below 1", func(t *testing.T) {
		asked := usePDF(t, "", nil, threePages()...)

		for _, page := range []string{"0", "-1", "two"} {
			code, out, errOut := mason("pdf-text", "--page", page, "sheet.pdf")

			assert.Equal(t, 2, code, page)
			assert.Empty(t, out, page)
			assert.Contains(t, errOut, "page", page)
		}
		assert.Empty(t, *asked)
	})

	t.Run("what pdftotext said is warned of once", func(t *testing.T) {
		usePDF(t, "Syntax Error: first\nSyntax Error: second\nSyntax Error: third", nil, pdftext.Page{Number: 1, Text: "one\n"})

		code, out, errOut := mason("pdf-text", "sheet.pdf")

		assert.Zero(t, code, errOut)
		assert.Equal(t, "=== page 1 ===\none\n", out)
		assert.Equal(t, "mason: warning: some text may be missing, or pages misnumbered; pdftotext said: Syntax Error: first (and 2 more lines)\n", errOut)
	})

	t.Run("a failed read", func(t *testing.T) {
		usePDF(t, "", errors.New("pdftotext can't read notes.txt: exit status 1"), threePages()...)

		code, out, errOut := mason("pdf-text", "notes.txt")

		assert.Equal(t, 1, code)
		assert.Empty(t, out)
		assert.Equal(t, "mason: pdftotext can't read notes.txt: exit status 1\n", errOut)
	})
}
