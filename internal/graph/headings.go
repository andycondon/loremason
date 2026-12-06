package graph

import (
	"slices"
	"strings"
)

// Heading is a markdown heading in a record's body.
type Heading struct {
	Level int    // 2 for "##"
	Text  string // "Acceptance criteria"
	Line  int    // the file's own line number
}

// Headings returns the body's headings in order, skipping fenced code. A
// sub-record, or a record whose file couldn't be read, has none.
func (n *Node) Headings() []Heading {
	if n.IsSubrecord() || n.File == nil || n.File.Record == nil {
		return nil
	}
	var out []Heading
	var fenceChar byte
	var fenceLen int
	for i, line := range strings.Split(n.File.Record.Body, "\n") {
		line = strings.TrimSuffix(line, "\r")
		rest, ok := indented(line)
		if !ok {
			continue
		}
		if fenceLen > 0 {
			run := leadingRun(rest, fenceChar)
			if run >= fenceLen && strings.Trim(rest[run:], " ") == "" {
				fenceLen = 0
			}
			continue
		}
		if c := rest[:min(1, len(rest))]; c == "`" || c == "~" {
			if run := leadingRun(rest, c[0]); run >= 3 {
				fenceChar, fenceLen = c[0], run
				continue
			}
		}
		level := leadingRun(rest, '#')
		if level < 1 || level > 6 {
			continue
		}
		after := rest[level:]
		if after != "" && after[0] != ' ' && after[0] != '\t' {
			continue
		}
		text := strings.TrimSpace(after)
		if t := strings.TrimRight(text, "#"); t != text && (t == "" || t[len(t)-1] == ' ' || t[len(t)-1] == '\t') {
			text = strings.TrimSpace(t)
		}
		out = append(out, Heading{Level: level, Text: text, Line: n.File.Record.BodyLine + i})
	}
	return out
}

// MissingSections returns the names in the type's Sections, in the type's
// order, for which the body has no level-2 heading with that text (compared
// without case). It is the one home for "does the body have section X". A
// sub-record, an unreadable file or a type with no Sections has none missing.
func (n *Node) MissingSections() []string {
	if n.IsSubrecord() || n.File == nil || n.File.Record == nil {
		return nil
	}
	headings := n.Headings()
	var missing []string
	for _, name := range n.Type().Sections {
		has := slices.ContainsFunc(headings, func(h Heading) bool {
			return h.Level == 2 && strings.EqualFold(strings.TrimSpace(h.Text), name)
		})
		if !has {
			missing = append(missing, name)
		}
	}
	return missing
}

// indented drops up to 3 leading spaces; ok is false when there are more.
func indented(line string) (string, bool) {
	rest := strings.TrimLeft(line, " ")
	return rest, len(line)-len(rest) <= 3
}

// leadingRun counts the leading c bytes of s.
func leadingRun(s string, c byte) int {
	n := 0
	for n < len(s) && s[n] == c {
		n++
	}
	return n
}
