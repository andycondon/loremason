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

// Headings returns the body's headings in order, skipping fenced code and HTML
// comments (literal). A sub-record, or a record whose file couldn't be read,
// has none.
func (n *Node) Headings() []Heading {
	if n.IsSubrecord() || n.File == nil || n.File.Record == nil {
		return nil
	}
	var out []Heading
	var l literal
	for i, line := range strings.Split(n.File.Record.Body, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if l.skips(line) {
			continue
		}
		level, text, ok := headingLine(line)
		if !ok {
			continue
		}
		out = append(out, Heading{Level: level, Text: text, Line: n.File.Record.BodyLine + i})
	}
	return out
}

// headingLine reads one line outside fenced code as an ATX heading: its level
// and its text, with closing #s and the space around it dropped. ok is false
// when the line isn't a heading. It is the one home of heading syntax.
func headingLine(line string) (level int, text string, ok bool) {
	rest, ok := indented(strings.TrimSuffix(line, "\r"))
	if !ok {
		return 0, "", false
	}
	level = leadingRun(rest, '#')
	if level < 1 || level > 6 {
		return 0, "", false
	}
	after := rest[level:]
	if after != "" && after[0] != ' ' && after[0] != '\t' {
		return 0, "", false
	}
	text = strings.TrimSpace(after)
	if t := strings.TrimRight(text, "#"); t != text && (t == "" || t[len(t)-1] == ' ' || t[len(t)-1] == '\t') {
		text = strings.TrimSpace(t)
	}
	return level, text, true
}

// Repeat is a heading whose text matches an earlier heading's at the same
// level in the same body, ignoring case.
type Repeat struct {
	First Heading // the earliest heading with the text
	Again Heading // a later one
}

// RepeatedHeadings returns, in order, each heading whose text matches an
// earlier heading's at the same level (sameName), paired with the first one.
// Headings in fenced code or HTML comments aren't headings (Headings), and a
// heading with no text isn't counted. A sub-record and an unreadable file have
// none.
func (n *Node) RepeatedHeadings() []Repeat {
	var firsts []Heading
	var out []Repeat
	for _, h := range n.Headings() {
		if h.Text == "" {
			continue
		}
		i := slices.IndexFunc(firsts, func(f Heading) bool { return f.Level == h.Level && sameName(f.Text, h.Text) })
		if i >= 0 {
			out = append(out, Repeat{First: firsts[i], Again: h})
		} else {
			firsts = append(firsts, h)
		}
	}
	return out
}

// Section returns the text under the body's first level-2 heading whose text
// matches name (sameName), up to the next heading of level 1 or 2 or the end
// of the body, with the space around it trimmed. ok is false when there is no
// such heading, for a sub-record, and for a file that couldn't be read.
func (n *Node) Section(name string) (text string, ok bool) {
	sec, ok := n.section(name)
	return sec.text, ok
}

// SectionLines returns where the lines Section reads are: the indexes, into
// the body split on "\n", of the first line under the heading and of the line
// after the last one. ok is false wherever Section's is.
func (n *Node) SectionLines(name string) (start, end int, ok bool) {
	sec, ok := n.section(name)
	if !ok {
		return 0, 0, false
	}
	return sec.start + 1, sec.end, true
}

// section returns the first level-2 section whose heading matches name
// (sameName).
func (n *Node) section(name string) (level2, bool) {
	for _, sec := range n.level2Sections() {
		if sameName(sec.Heading.Text, name) {
			return sec, true
		}
	}
	return level2{}, false
}

// sameName reports whether two section names match: compared without case or
// surrounding space. It is the one home for matching a heading, so every rule
// that reads a section by name, and the warning about repeated ones, agree.
func sameName(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

// MissingSections returns the names in the type's Sections, in the type's
// order, for which the body has no level-2 heading with that text (sameName).
// It matches through Section. A sub-record, an unreadable file
// or a type with no Sections has none missing.
func (n *Node) MissingSections() []string {
	if n.IsSubrecord() || n.File == nil || n.File.Record == nil {
		return nil
	}
	var missing []string
	for _, name := range n.Type().Sections {
		if _, ok := n.Section(name); !ok {
			missing = append(missing, name)
		}
	}
	return missing
}

// literal tracks the lines of a body that are literal text rather than
// markdown structure, line by line: fenced code (fence), and HTML comments
// from a line starting `<!--` to the first line holding `-->`, as CommonMark
// reads an HTML block. A `#` line inside either isn't a heading.
type literal struct {
	fence   fence
	comment bool // an HTML comment is open
}

// skips reports whether the next line is literal text: part of fenced code or
// of an HTML comment, its opening and closing lines included. Call it on every
// line in order.
func (l *literal) skips(line string) bool {
	if l.comment {
		l.comment = !strings.Contains(line, "-->")
		return true
	}
	if l.fence.skips(line) {
		return true
	}
	if rest, ok := indented(line); ok && strings.HasPrefix(rest, "<!--") {
		l.comment = !strings.Contains(rest, "-->")
		return true
	}
	return false
}

// fence tracks fenced code (``` or ~~~, three or more) line by line. It is the
// one home for fence syntax.
type fence struct {
	char byte // the fence's character; meaningful while open
	size int  // the opening run's length; 0 when no fence is open
}

// skips reports whether the next line is part of fenced code: the opening
// fence, a line inside, or the closing fence. Call it on every line in order.
func (f *fence) skips(line string) bool {
	rest, ok := indented(line)
	if f.size > 0 {
		if ok {
			run := leadingRun(rest, f.char)
			if run >= f.size && strings.Trim(rest[run:], " ") == "" {
				f.size = 0
			}
		}
		return true
	}
	if !ok {
		return false
	}
	if c := rest[:min(1, len(rest))]; c == "`" || c == "~" {
		if run := leadingRun(rest, c[0]); run >= 3 {
			f.char, f.size = c[0], run
			return true
		}
	}
	return false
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

// Unready returns the sections the type declares ready (for a task, Intent
// and Acceptance criteria) that aren't written yet, in the type's order. A section is written when it holds a
// non-blank line that isn't a line of the type's template body, so the
// template's guide lines and placeholder blocks don't count. A missing
// heading is unready too. A sub-record, an unreadable file and a type with no
// ReadySections have none. Only the first section with a name counts.
func (n *Node) Unready() []string {
	if n.IsSubrecord() || n.File == nil || n.File.Record == nil || len(n.Type().ReadySections) == 0 {
		return nil
	}
	var out []string
	for _, name := range n.Type().ReadySections {
		if !n.written(name) {
			out = append(out, name)
		}
	}
	return out
}

// level2 is one level-2 section of a body: its heading, the body-line range
// [start, end) it spans (heading line included, up to the next heading of level
// 1 or 2), and its own text with the space around it trimmed.
type level2 struct {
	Heading    Heading
	start, end int
	text       string
}

// level2Sections returns the body's level-2 sections in order, each with its
// own span and text. A sub-record and an unreadable file have none. It is the
// one place spans are worked out.
func (n *Node) level2Sections() []level2 {
	if n.IsSubrecord() || n.File == nil || n.File.Record == nil {
		return nil
	}
	rec := n.File.Record
	lines := strings.Split(strings.ReplaceAll(rec.Body, "\r\n", "\n"), "\n")
	headings := n.Headings()
	var out []level2
	for i, h := range headings {
		if h.Level != 2 {
			continue
		}
		start, end := h.Line-rec.BodyLine, len(lines)
		for _, next := range headings[i+1:] {
			if next.Level <= 2 {
				end = next.Line - rec.BodyLine
				break
			}
		}
		out = append(out, level2{h, start, end, strings.TrimSpace(strings.Join(lines[start+1:end], "\n"))})
	}
	return out
}

// written reports whether the named section (the first with that name) holds
// a non-blank line that isn't a line of the type's template body. A missing
// section isn't written.
func (n *Node) written(name string) bool {
	text, _ := n.Section(name)
	return n.writtenText(text)
}

// writtenText reports whether text holds a non-blank line that isn't a line of
// the type's template body.
func (n *Node) writtenText(text string) bool {
	template := map[string]bool{}
	for _, line := range strings.Split(n.Type().Body, "\n") {
		template[strings.TrimSpace(line)] = true
	}
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" && !template[line] {
			return true
		}
	}
	return false
}

// TemplateOnly returns the names of the level-2 sections of the body, in
// order, that still hold only the type's template lines, so nothing has been
// written in them. Each section is judged by its own text, and a name appears
// once. A sub-record, an unreadable file and a type with no Sections have none.
func (n *Node) TemplateOnly() []string {
	if n.IsSubrecord() || n.File == nil || n.File.Record == nil || len(n.Type().Sections) == 0 {
		return nil
	}
	var out []string
	for _, s := range n.level2Sections() {
		name := strings.TrimSpace(s.Heading.Text)
		if !n.writtenText(s.text) && !slices.ContainsFunc(out, func(o string) bool { return sameName(o, name) }) {
			out = append(out, name)
		}
	}
	return out
}

// UnwrittenSections returns the sections TemplateOnly returns, in order, less
// those the type declares optional (OptionalSections, sameName):
// the sections that still hold only the template though nothing says to
// delete them. The guards are TemplateOnly's.
func (n *Node) UnwrittenSections() []string {
	var out []string
	for _, name := range n.TemplateOnly() {
		if !slices.ContainsFunc(n.Type().OptionalSections, func(o string) bool { return sameName(o, name) }) {
			out = append(out, name)
		}
	}
	return out
}

// Body returns the record's body, or "" for a sub-record and for a file that
// couldn't be read.
func (n *Node) Body() string {
	if n.IsSubrecord() || n.File == nil || n.File.Record == nil {
		return ""
	}
	return n.File.Record.Body
}

// BodyWithoutEmptyOptional returns the body less any section the type declares
// optional (for a task, Notes) that still holds only the template, since the
// template says to delete it when empty.
func (n *Node) BodyWithoutEmptyOptional() string {
	if n.IsSubrecord() || n.File == nil || n.File.Record == nil {
		return ""
	}
	rec := n.File.Record
	lines := strings.SplitAfter(rec.Body, "\n")
	type span struct{ start, end int }
	var cuts []span
	for _, s := range n.level2Sections() {
		name := strings.TrimSpace(s.Heading.Text)
		if n.writtenText(s.text) || !slices.ContainsFunc(n.Type().OptionalSections, func(o string) bool { return sameName(o, name) }) {
			continue
		}
		cuts = append(cuts, span{s.start, s.end})
	}
	if len(cuts) == 0 {
		return rec.Body
	}
	for i := len(cuts) - 1; i >= 0; i-- {
		lines = append(slices.Clone(lines[:cuts[i].start]), lines[cuts[i].end:]...)
	}
	return strings.TrimRight(strings.Join(lines, ""), "\n") + "\n"
}
