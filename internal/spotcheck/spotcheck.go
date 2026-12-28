// Package spotcheck reads a spot check's report on a part record, and says in
// the record how the check went.
package spotcheck

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/partrecord"
	"github.com/andycondon/loremason/internal/words"
)

// Report is a spot check's report that was read: its values counted by
// verdict.
type Report struct {
	Confirmed int
	Wrong     int
	NotFound  int

	report string
}

// Read counts the rows of every table of the report that has a
// Verdict column. The report's own count isn't read. It is an error when there
// is no such table or no row in them, and when a row can't be counted: one in
// such a table that can't be read, or a line starting with | that is in no
// table at all, wherever it stands. Every such row is named, one to a line.
func Read(report string) (*Report, error) {
	c := &Report{report: report}
	tables, rows := 0, 0
	var bad []string
	for _, block := range partrecord.Body(report).Blocks() {
		if block.Table == nil {
			// Rows cut off from their table, such as by a blank line or a
			// line of text.
			for line := range strings.SplitSeq(block.Text, "\n") {
				if line = strings.TrimSpace(line); strings.HasPrefix(line, "|") {
					bad = append(bad, fmt.Sprintf("the line %q is in no table; join it to its table, with no blank line, text or code fence between", line))
				}
			}
			continue
		}
		t := block.Table
		verdict := slices.IndexFunc(t.Columns, func(name string) bool { return strings.EqualFold(name, "Verdict") })
		if verdict < 0 {
			continue
		}
		tables++
		for i, row := range t.Rows {
			rows++
			name := fmt.Sprintf("table %d, row %d", tables, i+1)
			if len(row) > 0 {
				name += fmt.Sprintf(" (%q)", strings.Join(row[:min(2, len(row))], " | "))
			}
			if len(row) != len(t.Columns) {
				bad = append(bad, fmt.Sprintf(`%s: it has %s and the heading has %d; write a | inside a cell as \|`,
					name, words.Plural(len(row), "cell"), len(t.Columns)))
				continue
			}
			switch {
			case saysVerdict(row[verdict], "confirmed"):
				c.Confirmed++
			case saysVerdict(row[verdict], "wrong"):
				c.Wrong++
			case saysVerdict(row[verdict], "not found"):
				c.NotFound++
			default:
				bad = append(bad, fmt.Sprintf("%s: the verdict %q is none of confirmed, wrong or not found", name, row[verdict]))
			}
		}
	}
	switch {
	case tables == 0:
		return nil, errors.New("the report has no table with a Verdict column")
	case len(bad) > 0:
		return nil, fmt.Errorf("the report has rows that can't be counted:\n%s", strings.Join(bad, "\n"))
	case rows == 0:
		return nil, errors.New("the report's table with a Verdict column has no rows")
	}
	return c, nil
}

// saysVerdict reports whether the cell begins with the verdict, without case
// and past any bold or italic marks, and not as the start of a longer word.
func saysVerdict(cell, verdict string) bool {
	rest, ok := strings.CutPrefix(strings.ToLower(strings.TrimLeft(cell, "*_ ")), verdict)
	if !ok {
		return false
	}
	for _, r := range rest {
		return !unicode.IsLetter(r)
	}
	return true
}

// Evidence is the body of the evidence record: the report word for word, then
// what was fixed, when the note says anything.
func (c *Report) Evidence(fixed string) string {
	fixed = strings.TrimSpace(fixed)
	if fixed == "" {
		return c.report
	}
	return strings.TrimRight(c.report, "\r\n") + "\n\n## What was fixed\n\n" + fixed + "\n"
}

// Record returns the filed part record's body with the pending line of its
// Extraction section replaced by the result, which names the evidence record.
// It is an error when that section doesn't hold exactly one pending line.
func (c *Report) Record(filed *graph.Node, evidence string) (string, error) {
	pending := "- " + partrecord.SpotCheckPending
	lines := strings.Split(filed.Body(), "\n")
	var found []int
	// With no such section the range is empty.
	start, end, _ := filed.SectionLines(partrecord.SecExtraction)
	for i := start; i < end; i++ {
		if strings.TrimRight(lines[i], " \t\r") == pending {
			found = append(found, i)
		}
	}
	if len(found) != 1 {
		return "", fmt.Errorf("the part record's %s section must hold the line %q exactly once, and holds it %s",
			partrecord.SecExtraction, pending, words.Plural(len(found), "time"))
	}

	wrong := "none"
	if c.Wrong > 0 {
		wrong = fmt.Sprint(c.Wrong)
	}
	result := fmt.Sprintf("- Spot check: %s checked, %s wrong", words.Plural(c.Confirmed+c.Wrong+c.NotFound, "value"), wrong)
	if c.NotFound > 0 {
		result += fmt.Sprintf(", %d not found", c.NotFound)
	}
	i := found[0]
	lines[i] = result + " (" + evidence + ")" + lines[i][len(pending):]
	return strings.Join(lines, "\n"), nil
}
