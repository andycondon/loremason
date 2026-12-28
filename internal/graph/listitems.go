package graph

import "strings"

// ListItems returns the text of each bullet in the section called name, in
// order, without its marker, and nil when there is no such section or it has
// no bullets. A bullet is -, * or + and a space, at any indent, so a nested
// bullet is an item of its own. The lines that follow a bullet, indented or
// not, belong to it and are joined to it with one space. An item ends at a
// blank line, the next bullet, a line starting with |, a heading, fenced code
// or an HTML comment; fenced code and comments (literal) are never read. It is
// the one home for a list's items in a body. See Entries for a record's
// sub-records.
func (n *Node) ListItems(section string) []string {
	text, _ := n.Section(section)
	var items []string
	var l literal
	open := false // the last item takes the lines that follow
	for _, line := range strings.Split(text, "\n") {
		if l.skips(line) {
			open = false
			continue
		}
		if _, _, ok := headingLine(line); ok {
			open = false
			continue
		}
		rest := strings.TrimLeft(line, " \t")
		if entry, ok := bulletLine(rest); ok {
			items = append(items, strings.TrimSpace(entry))
			open = true
			continue
		}
		rest = strings.TrimSpace(rest)
		if rest == "" || strings.HasPrefix(rest, "|") {
			open = false
			continue
		}
		if open {
			last := len(items) - 1
			items[last] = strings.TrimSpace(items[last] + " " + rest)
		}
	}
	return items
}

// bulletLine returns what follows the marker of a line, its indent already
// dropped, and false when the line isn't a bullet.
func bulletLine(line string) (string, bool) {
	if len(line) < 2 || !strings.ContainsRune("-*+", rune(line[0])) || line[1] != ' ' {
		return "", false
	}
	return line[2:], true
}
