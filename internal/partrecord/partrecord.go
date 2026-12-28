// Package partrecord holds how a part record's body is laid out: its sections,
// their tables and the kinds of row in them. It reads the part template, writes
// a table's rows and reads those of a filed record. A row of each kind says
// whether a newly read one is the same, and whether it changed.
package partrecord

import (
	"fmt"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/record"
)

// The part template's headings and table columns that this code fills. The
// template gives their order.
const (
	SecSummary    = "Summary"
	SecRatings    = "Ratings"
	SecPackage    = "Package and pinout"
	SecErrata     = "Errata"
	SecNotRead    = "Not read or not stated"
	SecExtraction = "Extraction"
)

var (
	sectionNames   = []string{SecSummary, SecRatings, SecPackage, SecErrata, SecNotRead, SecExtraction}
	ratingColumns  = columnsOf(RatingRow{})
	packageColumns = columnsOf(PackageRow{})
	pinColumns     = columnsOf(PinRow{})
)

// Section is one section of the part template.
type Section struct {
	Name   string
	Tables []Table
}

// Table is the header row of one of its tables.
type Table struct {
	header, delimiter string
	columns           []string
}

// Pins reports whether the table is the pinout's.
func (t Table) Pins() bool { return slices.Contains(t.columns, "Pin") }

// Body wraps text so that graph, the home of heading and table syntax, can
// read it.
func Body(text string) *graph.Node {
	return &graph.Node{File: &graph.File{Record: &record.Record{Body: text}}}
}

// Sections reads the part template's body: its headings in order, each
// with its tables' header rows.
func Sections(body string) ([]Section, error) {
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if len(line) > 1 && strings.HasPrefix(line, "_") && strings.HasSuffix(line, "_") {
			line = "" // a guide line
		}
		lines[i] = line
	}
	headings := map[int]graph.Heading{}
	for _, h := range Body(strings.Join(lines, "\n")).Headings() {
		headings[h.Line] = h
	}

	var out []Section
	seen := map[string]bool{}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if h, ok := headings[i]; ok {
			if h.Level != 2 || !slices.Contains(sectionNames, h.Text) || seen[h.Text] {
				return nil, fmt.Errorf("the part template has the heading %q, which a part record can't be filled under", line)
			}
			seen[h.Text] = true
			out = append(out, Section{Name: h.Text})
			continue
		}
		if line == "" {
			continue
		}
		if len(out) == 0 || !strings.HasPrefix(line, "|") {
			return nil, fmt.Errorf("the part template has a line that nothing fills: %q", line)
		}
		end := i + 1
		for end < len(lines) && strings.HasPrefix(lines[end], "|") {
			end++
		}
		read, ok := Body("## t\n" + strings.Join(lines[i:end], "\n")).Table("t")
		if !ok || len(read.Rows) > 0 {
			return nil, fmt.Errorf("the part template has a table that isn't a header row alone: %q", line)
		}
		s := &out[len(out)-1]
		s.Tables = append(s.Tables, Table{header: line, delimiter: lines[i+1], columns: read.Columns})
		i = end - 1
	}

	for _, name := range sectionNames {
		if !seen[name] {
			return nil, fmt.Errorf("the part template lacks the heading %q", name)
		}
	}
	for _, s := range out {
		if err := s.checkTables(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// checkTables reports a table or column of the section that this code has
// nothing for, or one it needs that is missing.
func (s Section) checkTables() error {
	var want [][]string
	switch s.Name {
	case SecRatings:
		want = [][]string{ratingColumns}
	case SecPackage:
		want = [][]string{packageColumns, pinColumns}
	}
	found := make([]bool, len(want))
	for _, t := range s.Tables {
		i := slices.IndexFunc(want, func(w []string) bool { return slices.Contains(w, "Pin") == t.Pins() })
		if i < 0 || found[i] {
			return fmt.Errorf("the part template's %s section has a table that nothing fills: %q", s.Name, t.header)
		}
		found[i] = true
		for n, c := range t.columns {
			if !slices.Contains(want[i], c) || slices.Index(t.columns, c) != n {
				return fmt.Errorf("the part template's %s section has the column %q, which nothing fills", s.Name, c)
			}
		}
		for _, c := range want[i] {
			if !slices.Contains(t.columns, c) {
				return fmt.Errorf("the part template's %s section lacks the column %q", s.Name, c)
			}
		}
	}
	for i, ok := range found {
		if !ok {
			return fmt.Errorf("the part template's %s section lacks the table with the columns %s", s.Name, strings.Join(want[i], ", "))
		}
	}
	return nil
}

// Fill writes the table with a row for each entry, its cells in the template's
// column order, or says none after it when there is no entry. checkTables has
// found a column for every cell.
func (t Table) Fill(rows []Row, none string) string {
	out := t.header + "\n" + t.delimiter + "\n"
	for _, r := range rows {
		cells := make([]string, len(t.columns))
		for _, c := range r.Cells() {
			cells[slices.Index(t.columns, c.Column)] = c.Text
		}
		out += graph.TableRow(cells) + "\n"
	}
	if len(rows) == 0 {
		out += "\n" + none + "\n"
	}
	return out
}

// SpotCheckPending is what a part record's Extraction section says, as a list
// item of its own, until its spot check is filed.
const SpotCheckPending = "Spot check: pending"
