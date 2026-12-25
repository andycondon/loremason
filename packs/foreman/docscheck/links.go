package docscheck

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// pagesPerRun is how many pages one run of a program is given: sh takes the
// command as one argument, which Linux limits to 128 KB.
const pagesPerRun = 200

// literal makes lychee, which reads an input as a glob, take a name as it is.
var literal = strings.NewReplacer("[", "[[]", "*", "[*]", "?", "[?]")

// Links fails a page with a link to a page or heading of the repo that doesn't
// exist, which lychee decides. Links to the web aren't followed. top is an
// absolute path, and pages are paths relative to it. When there are no pages,
// nothing is run. A page that isn't UTF-8 is skipped by lychee.
//
// lychee runs in the root folder, with no config of its own, so neither a
// .lycheeignore nor a config file in the repo changes what it finds.
//
// A link to a line of a Markdown page, such as docs/other.md?plain=1#L3, is
// reported as a missing heading though it works on GitHub: lychee takes L3 for
// a heading.
//
// It gives at most one finding, never a warning: for each broken link, a line
// naming the page, the line of the link, then the link and what is wrong with
// it, in page order. The link is its target relative to top, or as lychee
// gives it when it isn't below top. When lychee isn't installed, or gives no
// report, the finding says the links weren't checked. When ctx ends, Links
// returns an error wrapping ctx.Err().
func Links(ctx context.Context, top string, pages []string, shell Shell) ([]Finding, error) {
	if len(pages) == 0 {
		return nil, nil
	}
	found, err := installed(ctx, top, "lychee", shell)
	if err != nil {
		return nil, err
	}
	if !found {
		return linksFinding("lychee isn't installed, so the links weren't checked"), nil
	}
	var broken []brokenLink
	for batch := range slices.Chunk(pages, pagesPerRun) {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("the link check was cut short: %w", err)
		}
		command := "lychee --config=/dev/null --offline --include-fragments=anchor-only --no-progress --format=json" +
			" --root-dir=" + quote(top) + " --"
		page := map[string]string{} // by the file lychee read
		for _, p := range batch {
			file := filepath.Join(top, p)
			page[file] = p
			command += " " + quote(literal.Replace(file))
		}
		var out bytes.Buffer
		runErr := shell(string(filepath.Separator), &out).Run(ctx, toolset.Command(command))
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("the link check was cut short: %w", ctxErr)
		}
		// lychee exits 2 for a broken link and for a bad flag alike, so the
		// report decides, not the exit.
		report, ok := readReport(out.Bytes())
		if !ok {
			said := strings.TrimSpace(out.String())
			if said == "" && runErr != nil {
				said = runErr.Error()
			}
			if said == "" {
				said = "lychee printed no report"
			}
			return LinksNotChecked(errors.New(said)), nil
		}
		for file, faults := range report.ErrorMap {
			name, ok := page[file]
			if !ok {
				name = file
			}
			for _, f := range faults {
				broken = append(broken, brokenLink{
					page:   name,
					line:   f.Span.Line,
					column: f.Span.Column,
					link:   linkBelow(top, f.URL),
					fault:  f.Status.Text,
				})
			}
		}
	}
	if len(broken) == 0 {
		return nil, nil
	}
	slices.SortFunc(broken, func(a, b brokenLink) int {
		return cmp.Or(cmp.Compare(a.page, b.page), cmp.Compare(a.line, b.line),
			cmp.Compare(a.column, b.column), cmp.Compare(a.link, b.link))
	})
	var text strings.Builder
	for _, b := range broken {
		fmt.Fprintf(&text, "%s:%d: %s: %s\n", b.page, b.line, b.link, b.fault)
	}
	return linksFinding(text.String()), nil
}

// LinksNotChecked is the finding that the links couldn't be checked, with the
// whole of why. It fails the check.
func LinksNotChecked(why error) []Finding {
	return linksFinding("the links weren't checked: " + why.Error())
}

func linksFinding(text string) []Finding {
	return []Finding{{From: "links", Text: text}}
}

type brokenLink struct {
	page         string
	line, column int
	link, fault  string
}

// lycheeReport is the part of lychee's JSON report that Links reads.
type lycheeReport struct {
	ErrorMap map[string][]struct {
		URL    string `json:"url"`
		Status struct {
			Text string `json:"text"`
		} `json:"status"`
		Span struct {
			Line   int `json:"line"`
			Column int `json:"column"`
		} `json:"span"`
	} `json:"error_map"`
}

// objectStart is a line that could open the report.
var objectStart = regexp.MustCompile(`(?m)^\{`)

// readReport finds lychee's report in what it printed: its warnings share the
// output, so text can stand around it.
func readReport(printed []byte) (lycheeReport, bool) {
	for _, at := range objectStart.FindAllIndex(printed, -1) {
		var r lycheeReport
		err := json.NewDecoder(bytes.NewReader(printed[at[0]:])).Decode(&r)
		if err == nil && r.ErrorMap != nil {
			return r, true
		}
	}
	return lycheeReport{}, false
}

// linkBelow is the target of a link as a path relative to top, with its
// heading, or the link as it is when it names nothing below top.
func linkBelow(top, link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "file" {
		return link
	}
	rel, err := filepath.Rel(top, filepath.FromSlash(u.Path))
	if err != nil || !filepath.IsLocal(rel) {
		return link
	}
	rel = filepath.ToSlash(rel)
	if u.Fragment != "" {
		rel += "#" + u.Fragment
	}
	return rel
}
