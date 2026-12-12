package graph

import (
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/registry"
)

// This file is the one home of the member list a type may declare
// (registry.ListSpec, a PRD's requirements): its marker comments, the shape
// of its lines, where sync puts it in a body, and what a fingerprint leaves
// out.

// listEnd is the marker line that closes a list.
const listEnd = "<!-- mason: end of list -->"

// listStartPrefix begins the marker line that opens a list; listStart gives
// the whole line. A line with the prefix is taken as a start marker whatever
// type it names, so renaming the member type rewrites the list in place.
const listStartPrefix = "<!-- mason: list of "

// listStart returns the marker line that opens a list of records of the
// named type.
func listStart(memberType string) string {
	return listStartPrefix + strings.ReplaceAll(memberType, "_", " ") + " records; edit those, then run mason sync -->"
}

// isListStart reports whether a line is a start marker.
func isListStart(line string) bool {
	l := strings.TrimSpace(line)
	return strings.HasPrefix(l, listStartPrefix) && strings.HasSuffix(l, "-->")
}

// isListEnd reports whether a line is the end marker.
func isListEnd(line string) bool { return strings.TrimSpace(line) == listEnd }

// ListLine is one member of a list: its ID and its text, the declared field
// with each run of white space made one space.
type ListLine struct {
	ID   string
	Text string
}

func (l ListLine) String() string {
	if l.Text == "" {
		return "- " + l.ID
	}
	return "- " + l.ID + ": " + l.Text
}

// MemberList is the list a record's type declares, as the records give it
// now.
type MemberList struct {
	Owner *Node
	Lines []ListLine
}

// What names the list in messages: "list of requirements", from the
// declared heading.
func (m MemberList) What() string {
	return "list of " + strings.ToLower(m.Owner.Type().List.Heading)
}

// Block returns the list as sync writes it: the start marker, one line per
// member (or a line saying there are none yet), and the end marker, each
// ending in a line break.
func (m MemberList) Block() string { return ListBlock(m.Owner.Type().List, m.Lines) }

// ListBlock is Block for a declaration and its lines.
func ListBlock(spec *registry.ListSpec, lines []ListLine) string {
	var b strings.Builder
	b.WriteString(listStart(spec.Type) + "\n")
	for _, l := range lines {
		b.WriteString(l.String() + "\n")
	}
	if len(lines) == 0 {
		b.WriteString("_No " + strings.ToLower(spec.Heading) + " yet._\n")
	}
	b.WriteString(listEnd + "\n")
	return b.String()
}

// MemberList returns the list n's type declares, from the records: those of
// the declared type, not sub-records, with a link by the declared edge to n,
// in force, each once, sorted by ID. ok is false when the type declares no
// list, for a sub-record, and for a file that couldn't be read.
func (n *Node) MemberList() (MemberList, bool) {
	if n.IsSubrecord() || n.File == nil || n.File.Record == nil || n.Type().List == nil {
		return MemberList{}, false
	}
	spec := n.Type().List
	m := MemberList{Owner: n}
	var seen []*Node
	for _, e := range n.Incoming {
		from := e.From
		if e.Name != spec.Edge || from.IsSubrecord() || from.Type().Name != spec.Type || !from.InForce() || slices.Contains(seen, from) {
			continue
		}
		seen = append(seen, from)
		m.Lines = append(m.Lines, ListLine{ID: from.ID, Text: strings.Join(strings.Fields(from.Fields.Text(spec.Field)), " ")})
	}
	slices.SortFunc(m.Lines, func(a, b ListLine) int { return strings.Compare(a.ID, b.ID) })
	return m, true
}

// WrittenList is where a body holds its list: the file lines of its start
// and end markers, and the text from the start marker to the end marker,
// both included. Found is false when the body has no start marker followed
// by an end marker outside fenced code.
type WrittenList struct {
	Found      bool
	Start, End int
	Text       string
}

// WrittenList finds the list in n's body. See findList.
func (n *Node) WrittenList() WrittenList {
	if n.IsSubrecord() || n.File == nil || n.File.Record == nil {
		return WrittenList{}
	}
	lines := strings.SplitAfter(n.File.Record.Body, "\n")
	s, e, ok := findList(lines)
	if !ok {
		return WrittenList{}
	}
	at := n.File.Record.BodyLine
	return WrittenList{Found: true, Start: at + s, End: at + e, Text: strings.Join(lines[s:e+1], "")}
}

// findList returns the indexes in lines of the first end marker outside
// fenced code and of the last start marker before it. ok is false when there
// is no such pair, so a start marker left without an end is never taken to
// run to a later list's end.
func findList(lines []string) (start, end int, ok bool) {
	var f fence
	start = -1
	for i, line := range lines {
		if f.skips(strings.TrimRight(line, "\r\n")) {
			continue
		}
		switch {
		case isListStart(line):
			start = i
		case isListEnd(line) && start >= 0:
			return start, i, true
		}
	}
	return 0, 0, false
}

// listSection returns the lines of the first level-2 section outside fenced
// code headed like the list: from its heading up to the next level-1 or
// level-2 heading, or the end. ok is false when there is none.
func listSection(spec *registry.ListSpec, lines []string) (start, end int, ok bool) {
	var f fence
	start = -1
	for i, line := range lines {
		l := strings.TrimRight(line, "\r\n")
		if f.skips(l) {
			continue
		}
		level, _, isHeading := headingLine(l)
		switch {
		case !isHeading || level > 2:
		case start >= 0:
			return start, i, true
		case isListHeading(spec, l):
			start = i
		}
	}
	return start, len(lines), start >= 0
}

// isListHeading reports whether a line outside fenced code is a level-2
// heading named like the list, without case or surrounding space.
func isListHeading(spec *registry.ListSpec, line string) bool {
	level, text, ok := headingLine(strings.TrimRight(line, "\r\n"))
	return ok && level == 2 && strings.EqualFold(text, spec.Heading)
}

// ListSection returns the list's heading, a blank line and the list (see
// Block), as sync adds them to a body with no list.
func ListSection(spec *registry.ListSpec, lines []ListLine) string {
	return "## " + spec.Heading + "\n\n" + ListBlock(spec, lines)
}

// strayMarker returns the index of the first marker line outside fenced
// code, and whether it is a start marker. Called on a body where findList
// finds no list, it is the marker left without its pair: a start with no
// end after it, or an end with no start before it.
func strayMarker(lines []string) (i int, isStart, ok bool) {
	var f fence
	for i, line := range lines {
		if f.skips(strings.TrimRight(line, "\r\n")) {
			continue
		}
		if isListStart(line) || isListEnd(line) {
			return i, isListStart(line), true
		}
	}
	return 0, false, false
}

// endsInFence reports whether lines end inside fenced code, so text added
// after them would read as code.
func endsInFence(lines []string) bool {
	var f fence
	for _, line := range lines {
		f.skips(strings.TrimRight(line, "\r\n"))
	}
	return f.size > 0
}

// ListChange says what BodyWithList does to a body.
type ListChange int

const (
	ListCurrent         ListChange = iota // the list is written and up to date
	ListRewritten                         // the text between the markers is replaced
	ListAppended                          // the heading and the list are added at the end of the body
	ListReplacedSection                   // a section headed like the list, with no markers, is replaced by the heading and the list
	ListLeftSealed                        // one of the changes above would alter the meaning of the current revision, which is sealed; Would says which
	ListBroken                            // one marker is left without its pair, so where the list ends (or starts) isn't known; Line says where
	ListInOpenFence                       // the body ends inside fenced code, so a list added at its end would read as code
)

// ListedBody is the body as sync should write it, and how it differs from
// the body as it is. Body has LF line endings; the writer gives it the
// file's own. Unless How is ListRewritten, ListAppended or
// ListReplacedSection, Body is the body as it is.
type ListedBody struct {
	Body       string
	How        ListChange
	Would      ListChange // with ListLeftSealed: the change refused
	Line       int        // with ListBroken: the file line of the marker left without its pair
	MissingEnd bool       // with ListBroken: that marker is a start, so its end is missing; else an end, missing its start
}

// BodyWithList returns n's body with its list as the records give it now:
// the text between the markers replaced, or with no markers, the first
// level-2 section headed like the list (see listSection) replaced, or else
// the heading and the list added at the end. Every change leaves the meaning
// as it is, except replacing a section; a change that would alter it is
// refused (ListLeftSealed) when the current revision is sealed. A body with
// one marker left without its pair, or with no list that ends inside fenced
// code, is left as it is (ListBroken, ListInOpenFence). ok is false when
// MemberList's is.
func (n *Node) BodyWithList() (ListedBody, bool) {
	m, ok := n.MemberList()
	if !ok {
		return ListedBody{}, false
	}
	spec := n.Type().List
	body := lf(n.File.Record.Body)
	block := m.Block()
	lines := strings.SplitAfter(body, "\n")
	var out ListedBody
	if s, e, ok := findList(lines); ok {
		if strings.Join(lines[s:e+1], "") == block {
			return ListedBody{Body: body, How: ListCurrent}, true
		}
		out = ListedBody{Body: strings.Join(lines[:s], "") + block + strings.Join(lines[e+1:], ""), How: ListRewritten}
	} else if i, isStart, ok := strayMarker(lines); ok {
		return ListedBody{Body: body, How: ListBroken, Line: n.File.Record.BodyLine + i, MissingEnd: isStart}, true
	} else if s, e, ok := listSection(spec, lines); ok {
		after := strings.Join(lines[e:], "")
		replaced := ListSection(spec, m.Lines)
		if after != "" {
			replaced += "\n"
		}
		out = ListedBody{Body: strings.Join(lines[:s], "") + replaced + after, How: ListReplacedSection}
	} else if endsInFence(lines) {
		return ListedBody{Body: body, How: ListInOpenFence}, true
	} else if before := strings.TrimRight(body, "\n"); strings.TrimSpace(before) == "" {
		out = ListedBody{Body: "\n" + ListSection(spec, m.Lines), How: ListAppended}
	} else {
		out = ListedBody{Body: before + "\n\n" + ListSection(spec, m.Lines), How: ListAppended}
	}
	if cur := n.Current(); cur != nil && n.Sealed(cur.Rev) && n.FingerprintOf(out.Body) != n.Fingerprint() {
		return ListedBody{Body: body, How: ListLeftSealed, Would: out.How}, true
	}
	return out, true
}

// ListDifference returns the first line where the list written in n's body
// differs from the list the records give now: its file line, and what it
// reads and should read. ok is false when no list is written, or it is
// current.
func (n *Node) ListDifference() (line int, got, want string, ok bool) {
	m, ok := n.MemberList()
	w := n.WrittenList()
	if !ok || !w.Found {
		return 0, "", "", false
	}
	g, b := strings.Split(lf(w.Text), "\n"), strings.Split(m.Block(), "\n")
	for i := range min(len(g), len(b)) {
		if g[i] != b[i] {
			return w.Start + i, g[i], b[i], true
		}
	}
	return 0, "", "", false
}

// MembersUnread reports whether a file of the type n's list holds couldn't
// be read, so the list can't be known: that record's links aren't. Sync
// leaves the list as it is meanwhile, and validate doesn't check it.
func (g *Graph) MembersUnread(n *Node) bool {
	spec := n.Type().List
	if spec == nil {
		return false
	}
	for _, f := range g.Files {
		if f.Record == nil && f.Type != nil && f.Type.Name == spec.Type {
			return true
		}
	}
	return false
}

// withEmptyList returns the body of a new record of type t: body with the
// heading and an empty list added at the end, when t declares a list and
// body holds neither the markers nor a level-2 heading named like the list.
// So a record `mason new` writes is valid before its first sync.
func withEmptyList(t *registry.Type, body string) string {
	if t.List == nil {
		return body
	}
	lines := strings.SplitAfter(body, "\n")
	if _, _, ok := findList(lines); ok {
		return body
	}
	if _, _, ok := listSection(t.List, lines); ok {
		return body
	}
	section := ListSection(t.List, nil)
	if before := strings.TrimRight(body, "\r\n"); strings.TrimSpace(before) != "" {
		return before + "\n\n" + section
	}
	return section
}

// lf returns text with CRLF line endings changed to LF.
func lf(text string) string { return strings.ReplaceAll(text, "\r\n", "\n") }

// meaningBody returns body less its list, for a fingerprint: the markers and
// what is between them, and the declared heading when it is the first
// non-blank line above the start marker. A type with no list, or a body with
// no list written, gives the body as it is.
func (n *Node) meaningBody(body string) string {
	spec := n.File.Type.List
	if spec == nil {
		return body
	}
	lines := strings.SplitAfter(body, "\n")
	s, e, ok := findList(lines)
	if !ok {
		return body
	}
	from := s
	j := s - 1
	for j >= 0 && strings.TrimSpace(lines[j]) == "" {
		j--
	}
	if j >= 0 {
		if isListHeading(spec, lines[j]) {
			from = j
		}
	}
	return strings.Join(lines[:from], "") + strings.Join(lines[e+1:], "")
}
