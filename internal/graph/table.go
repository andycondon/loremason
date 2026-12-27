package graph

import "strings"

// Table is a markdown table in a body section: its column headings and its
// rows, each cell trimmed, with \| read as |.
type Table struct {
	Columns []string
	Rows    [][]string
}

// Cell returns the row's cell under the column named name (matched exactly),
// or "" when the table has no such column or the row is short.
func (t Table) Cell(row []string, name string) string {
	for i, c := range t.Columns {
		if c == name {
			if i < len(row) {
				return row[i]
			}
			return ""
		}
	}
	return ""
}

// Table returns the first table in the section called name, and false when
// there is no such section or it holds no table. Call it when the section's
// table comes first; call Tables to pick among several.
func (n *Node) Table(section string) (Table, bool) {
	tables := n.Tables(section)
	if len(tables) == 0 {
		return Table{}, false
	}
	return tables[0], true
}

// Tables returns every table in the section called name, in order, and nil
// when there is no such section or it holds no table; call Table when only
// the first matters. Fenced code isn't searched. A table is a line starting
// with |, then a delimiter row (| --- |), then rows up to the first line not
// starting with |. It is the one home for markdown table syntax.
func (n *Node) Tables(section string) []Table {
	text, ok := n.Section(section)
	if !ok {
		return nil
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var f fence
	fenced := make([]bool, len(lines))
	for i, line := range lines {
		fenced[i] = f.skips(line)
	}
	var tables []Table
	for i := 0; i+1 < len(lines); i++ {
		head := strings.TrimSpace(lines[i])
		if fenced[i] || fenced[i+1] || !strings.HasPrefix(head, "|") || !isDelimiterRow(strings.TrimSpace(lines[i+1])) {
			continue
		}
		t := Table{Columns: splitRow(head)}
		end := i + 2
		for ; end < len(lines); end++ {
			line := strings.TrimSpace(lines[end])
			if !strings.HasPrefix(line, "|") {
				break
			}
			t.Rows = append(t.Rows, splitRow(line))
		}
		tables = append(tables, t)
		i = end - 1 // a row is never the next table's heading
	}
	return tables
}

// isDelimiterRow reports whether line is a table's delimiter row: it starts
// with | and every cell is dashes with optional colons.
func isDelimiterRow(line string) bool {
	if !strings.HasPrefix(line, "|") {
		return false
	}
	cells := splitRow(line)
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		if strings.Trim(c, ":") == "" || strings.Trim(c, "-:") != "" || !strings.Contains(c, "-") {
			return false
		}
	}
	return true
}

// splitRow splits a row on | not preceded by \, drops the empty first and
// last cells, trims each cell and reads \| as |.
func splitRow(line string) []string {
	var cells []string
	start := 0
	for i := 0; i < len(line); i++ {
		if line[i] == '|' && (i == 0 || line[i-1] != '\\') {
			cells = append(cells, line[start:i])
			start = i + 1
		}
	}
	cells = append(cells, line[start:])
	cells = cells[1:] // before the leading |
	if last := len(cells) - 1; strings.TrimSpace(cells[last]) == "" {
		cells = cells[:last]
	}
	for i, c := range cells {
		cells[i] = strings.ReplaceAll(strings.TrimSpace(c), `\|`, "|")
	}
	return cells
}
