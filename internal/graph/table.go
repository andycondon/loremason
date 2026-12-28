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
		if fenced[i] || fenced[i+1] {
			continue
		}
		if t, end, ok := readTable(lines, i); ok {
			tables = append(tables, t)
			i = end - 1 // a row is never the next table's heading
		}
	}
	return tables
}

// TableRow returns one table row, without a line ending, that Table reads back
// as the given cells: a | in a cell is escaped, and each run of white space,
// line breaks included, becomes one space, with none left at a cell's ends.
func TableRow(cells []string) string {
	var b strings.Builder
	b.WriteString("|")
	for _, c := range cells {
		c = strings.Join(strings.Fields(c), " ")
		b.WriteString(" " + strings.ReplaceAll(c, "|", `\|`) + " |")
	}
	return b.String()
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

// readTable reads the table whose header row is lines[i], and returns it and
// the index of the first line after it. It doesn't look at whether the lines
// are fenced code.
func readTable(lines []string, i int) (t Table, end int, ok bool) {
	if i+1 >= len(lines) {
		return Table{}, 0, false
	}
	head := strings.TrimSpace(lines[i])
	if !strings.HasPrefix(head, "|") || !isDelimiterRow(strings.TrimSpace(lines[i+1])) {
		return Table{}, 0, false
	}
	t = Table{Columns: splitRow(head)}
	for end = i + 2; end < len(lines); end++ {
		line := strings.TrimSpace(lines[end])
		if !strings.HasPrefix(line, "|") {
			break
		}
		t.Rows = append(t.Rows, splitRow(line))
	}
	return t, end, true
}

// Block is one piece of a record's body, as Node.Blocks splits it.
type Block struct {
	Section string // the text of the level-2 heading it is under; "" before the first
	Text    string // its lines as written; "" for a table
	Table   *Table // set for a table
}

// Blocks splits the whole body into its blocks, in order, so that a caller
// can go through all of it and miss nothing: each line that isn't blank and
// isn't a level-2 heading is in exactly one. A block is a table; a list item,
// with its continuation lines and what is nested in it; or a paragraph, a
// heading of another level, a piece of fenced code or an HTML comment. A
// table is a block of its own, inside a list item too. A sub-record or
// unreadable file has none.
func (n *Node) Blocks() []Block {
	if n.IsSubrecord() || n.File == nil || n.File.Record == nil {
		return nil
	}
	s := newBodyLines(n.File.Record.Body)
	var out []Block
	section := ""
	for i := 0; i < len(s.lines); {
		line := s.lines[i]
		level, text, heading := headingLine(line)
		t, tableEnd, isTable := s.table(i)
		var end int
		switch {
		case s.literal[i] > 0:
			end = s.literalEnd(i)
		case strings.TrimSpace(line) == "":
			i++
			continue
		case heading && level == 2:
			section = text
			i++
			continue
		case isTable:
			out = append(out, Block{Section: section, Table: &t})
			i = tableEnd
			continue
		case heading:
			end = i + 1
		default:
			if col, ok := listItem(line); ok {
				end = s.itemEnd(i, col)
			} else {
				end = s.paragraphEnd(i)
			}
		}
		out = append(out, Block{Section: section, Text: strings.TrimRight(strings.Join(s.lines[i:end], "\n"), " \t\n")})
		i = end
	}
	return out
}

// bodyLines is a body's lines, with the fenced code and HTML comments marked.
type bodyLines struct {
	lines []string
	// literal is, for each line of fenced code or of an HTML comment, one more
	// than the index of the line that opened it, and 0 for every other line.
	literal []int
}

func newBodyLines(body string) bodyLines {
	s := bodyLines{lines: strings.Split(lf(body), "\n")}
	s.literal = make([]int, len(s.lines))
	var l literal
	start := 0
	for i, line := range s.lines {
		open := l.comment || l.fence.size > 0
		if l.skips(line) {
			if !open {
				start = i + 1
			}
			s.literal[i] = start
		}
	}
	return s
}

// literalEnd returns the index after the fenced code or comment holding line i.
func (s bodyLines) literalEnd(i int) int {
	end := i + 1
	for end < len(s.lines) && s.literal[end] == s.literal[i] {
		end++
	}
	return end
}

// table is readTable where neither the header row nor the delimiter row is
// literal. A row of a table starts with "|", so it is never literal itself.
func (s bodyLines) table(i int) (Table, int, bool) {
	if s.literal[i] > 0 || i+1 < len(s.lines) && s.literal[i+1] > 0 {
		return Table{}, 0, false
	}
	return readTable(s.lines, i)
}

// starts reports whether line i, which isn't literal, ends a paragraph or a
// list item's lazy continuation: it is a heading, a list item or a table's
// header row.
func (s bodyLines) starts(i int) bool {
	_, _, heading := headingLine(s.lines[i])
	_, item := listItem(s.lines[i])
	_, _, table := s.table(i)
	return heading || item || table
}

// paragraphEnd returns the index after the paragraph starting at line i.
func (s bodyLines) paragraphEnd(i int) int {
	end := i + 1
	for end < len(s.lines) && s.literal[end] == 0 && strings.TrimSpace(s.lines[end]) != "" && !s.starts(end) {
		end++
	}
	return end
}

// itemEnd returns the index after the last line of the list item starting at
// line i, whose content starts at column col. Lines indented that far are in
// it; a line indented less is only when it carries its text straight on. A
// level-2 heading or a table ends it wherever it stands.
func (s bodyLines) itemEnd(i, col int) int {
	end, gap := i+1, false
	for j := i + 1; j < len(s.lines); {
		line := s.lines[j]
		inside := len(line)-len(strings.TrimLeft(line, " \t")) >= col
		switch {
		case s.literal[j] > 0:
			if !inside {
				return end
			}
			j = s.literalEnd(j)
			end, gap = j, false
		case strings.TrimSpace(line) == "":
			gap = true
			j++
		default:
			level, _, heading := headingLine(line)
			_, _, table := s.table(j)
			if table || heading && level == 2 || !inside && (gap || s.starts(j)) {
				return end
			}
			j++
			end, gap = j, false
		}
	}
	return end
}

// listItem reports whether line starts a list item, and the column its
// content starts at.
func listItem(line string) (col int, ok bool) {
	rest := strings.TrimLeft(line, " \t")
	indent := len(line) - len(rest)
	size := 0
	switch digits := len(rest) - len(strings.TrimLeft(rest, "0123456789")); {
	case digits > 0 && digits <= 9 && digits < len(rest) && (rest[digits] == '.' || rest[digits] == ')'):
		size = digits + 1
	case rest != "" && strings.IndexByte("-*+", rest[0]) >= 0:
		size = 1
	}
	if size == 0 || size < len(rest) && rest[size] != ' ' && rest[size] != '\t' {
		return 0, false
	}
	return indent + size + 1, true
}
