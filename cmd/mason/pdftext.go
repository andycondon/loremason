package main

import (
	"flag"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/pdftext"
	"github.com/andycondon/loremason/internal/words"
)

// readPDF reads a PDF's text. Tests stand in a stub, so a fast test runs no
// program.
var readPDF = pdftext.Read

// noText is all pdf-text prints for a PDF none of whose pages has text.
const noText = "The sheet has no text: read it from its pages' images."

var pdfTextCmd = &cli.Command{
	Name:    "pdf-text",
	Summary: "print a PDF's text, page by page",
	Detail: "Each page's text is under `=== page N ===`, N being its place in the PDF, not the number " +
		"printed on it. A page with no text is marked `=== page N: no text ===`. It needs Poppler's " +
		"pdftotext, and no workspace.",
	Args: []string{"PDF"},
	Setup: func(fs *flag.FlagSet) cli.Action {
		var page *int // nil when --page isn't given, unlike page 0
		fs.Func("page", "give only page `N` of the PDF, counted from 1", func(s string) error {
			n, err := strconv.Atoi(s)
			if err != nil {
				return fmt.Errorf("not a page number")
			}
			page = &n
			return nil
		})
		return func(env *cli.Env, args []string) error {
			only := 0 // every page
			if page != nil {
				if *page < 1 {
					return cli.Usagef("--page is a page of the PDF, counted from 1, not %d", *page)
				}
				only = *page
			}
			pages, said, err := readPDF(args[0], only)
			if err != nil {
				return err
			}
			if said != "" {
				warnSaid(env, said)
			}
			if only == 0 && !slices.ContainsFunc(pages, func(p pdftext.Page) bool { return !p.Blank() }) {
				fmt.Fprintln(env.Stdout, noText)
				return nil
			}
			for _, p := range pages {
				printPage(env.Stdout, p)
			}
			return nil
		}
	},
}

// warnSaid warns once of what pdftotext complained of, giving its first line
// and how many more there are.
func warnSaid(env *cli.Env, said string) {
	first, rest, more := strings.Cut(said, "\n")
	if more {
		first += " (and " + words.Plural(strings.Count(rest, "\n")+1, "more line") + ")"
	}
	env.Warnf("some text may be missing, or pages misnumbered; pdftotext said: %s", first)
}

// printPage prints a page under its marker, ending in a newline so that the
// next marker starts a line.
func printPage(w io.Writer, p pdftext.Page) {
	if p.Blank() {
		fmt.Fprintf(w, "=== page %d: no text ===\n", p.Number)
		return
	}
	fmt.Fprintf(w, "=== page %d ===\n%s", p.Number, p.Text)
	if !strings.HasSuffix(p.Text, "\n") {
		fmt.Fprintln(w)
	}
}
