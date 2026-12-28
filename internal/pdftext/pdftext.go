// Package pdftext reads a PDF's text, page by page, by running Poppler's
// pdftotext.
package pdftext

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Page is the text of one page of a PDF.
type Page struct {
	Number int    // the page's place in the PDF, from 1, whatever number is printed on it
	Text   string // the text, laid out as on the page
}

// Blank says whether the page has no text: nothing but white space.
func (p Page) Blank() bool {
	return strings.TrimSpace(p.Text) == ""
}

// Read returns the text of the PDF at path, keeping its layout: of the one
// page numbered page, or of every page when page is 0. said is what pdftotext
// complained of although it succeeded, so some text may be missing or pages
// misnumbered. It fails when pdftotext fails, or gives other than one page
// for the one asked for. Its error names path as given, or says that pdftotext
// isn't installed.
func Read(path string, page int) (pages []Page, said string, err error) {
	args := []string{"-layout"}
	first := 1
	if page != 0 {
		n := strconv.Itoa(page)
		args = append(args, "-f", n, "-l", n)
		first = page
	}
	file := path
	if strings.HasPrefix(file, "-") {
		// pdftotext would read it as an option, or "-" as standard input.
		file = "." + string(filepath.Separator) + file
	}
	cmd := exec.Command("pdftotext", append(args, file, "-")...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	said = strings.TrimSpace(stderr.String())
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, "", errors.New("pdftotext isn't installed: Poppler provides it, so install that, with `brew install poppler` or `apt-get install poppler-utils`")
		}
		return nil, "", fmt.Errorf("pdftotext can't read %s: %w: %s", path, err, said)
	}
	pages = cut(string(out), first)
	// pdftotext succeeds with no page where the page tree is damaged, and with
	// every page where the number is too big for it.
	if page != 0 && len(pages) != 1 {
		msg := fmt.Sprintf("pdftotext gave no page %d of %s", page, path)
		if said != "" {
			msg += ": " + said
		}
		return nil, "", errors.New(msg)
	}
	return pages, said, nil
}

// cut cuts pdftotext's output into its pages, the first of them numbered
// first. pdftotext ends every page with a form feed, one with no text
// included.
func cut(out string, first int) []Page {
	if out == "" {
		return nil
	}
	var pages []Page
	for text := range strings.SplitSeq(strings.TrimSuffix(out, "\f"), "\f") {
		pages = append(pages, Page{Number: first + len(pages), Text: text})
	}
	return pages
}
