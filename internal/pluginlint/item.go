package pluginlint

import (
	"bytes"
	"io/fs"
	"regexp"
	"strings"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/record"
)

// readItem reads its file, a skill's (skill true) or an agent's: the
// references in the code spans of its frontmatter description: text, then of
// its body, and for a skill its frontmatter agent: field. The body is what
// follows the frontmatter (record.Split), or the whole file when it has none.
// The frontmatter is read as YAML through record.Parse; a description's spans
// are all reported on the line of the description: key, however many lines
// it spans. When the frontmatter can't be read, FieldsErr holds Parse's first
// error and the description goes unread; a skill's agent: field is then read
// from its line and the lines that continue it (readAgentLine). Parse also returns a
// record, with errors, for YAML it can't hold, such as a field written twice;
// the header is then still used and those errors are ignored. It returns an
// error only when the file can't be read.
func readItem(fsys fs.FS, it *Item, skill bool) error {
	raw, err := fs.ReadFile(fsys, it.Path)
	if err != nil {
		return err
	}
	header, body, bodyLine, hasFront := record.Split(raw)
	it.Spans = readSpans(it.Path, body, bodyLine)
	if !hasFront || len(bytes.TrimSpace(header)) == 0 {
		return nil
	}
	r, errs := record.Parse(raw)
	if r == nil {
		it.FieldsErr = errs[0]
		if skill {
			readAgentLine(it, header)
		}
		return nil
	}
	if v, ok := r.Header.Get("description"); ok {
		if s, ok := v.Text(); ok {
			spans := readSpans(it.Path, []byte(s), v.Line())
			for i := range spans {
				spans[i].Pos.Line = v.Line()
			}
			it.Spans = append(spans, it.Spans...)
		}
	}
	if v, ok := r.Header.Get("agent"); ok && skill {
		setAgent(it, v, v.Line())
	}
	return nil
}

// setAgent records a skill's agent: value, found on line of its file: one
// line of text that isn't empty sets it.AgentField; an empty value, or a
// YAML null, is ignored; text of several lines, such as a | block that keeps
// its line break, or any other value (a list, a map, a number) can't name an
// agent, so it sets it.AgentUnread.
func setAgent(it *Item, v record.Value, line int) {
	pos := diag.Pos{Path: it.Path, Line: line}
	if s, ok := v.Text(); ok {
		switch {
		case strings.Contains(s, "\n"):
			it.AgentUnread = &pos
		case s != "":
			it.AgentField = &Field{Pos: pos, Value: s}
		}
		return
	}
	if _, ok := v.Scalar(); ok || v.IsList() {
		it.AgentUnread = &pos
		return
	}
	if _, ok := v.Map(); ok {
		it.AgentUnread = &pos
	}
}

// agentKey matches a header line that starts a top-level agent: field.
var agentKey = regexp.MustCompile(`^agent[ \t]*:`)

// readAgentLine reads a skill's agent: field from its first top-level
// agent: line and the lines that continue it (indented ones, and ones that
// are - or start with "- ", a list at the key's own indent), for a header the rest
// of which isn't YAML. That text is read through record.ParseDocument on its
// own: a text value sets it.AgentField, as in a header Parse can read; text
// that isn't YAML, or a value that isn't text, sets it.AgentUnread, since the
// check can't tell what the field names. The header starts on line 2 of the
// file.
func readAgentLine(it *Item, header []byte) {
	lines := strings.Split(string(header), "\n")
	for i, line := range lines {
		if !agentKey.MatchString(line) {
			continue
		}
		end := i + 1
		for end < len(lines) && (lines[end] == "" || lines[end][0] == ' ' || lines[end][0] == '\t' || lines[end] == "-" || strings.HasPrefix(lines[end], "- ")) {
			end++
		}
		m, _, errs := record.ParseDocument([]byte(strings.Join(lines[i:end], "\n") + "\n"))
		if len(errs) > 0 {
			it.AgentUnread = &diag.Pos{Path: it.Path, Line: i + 2}
			return
		}
		if v, ok := m.Get("agent"); ok {
			setAgent(it, v, i+1+v.Line())
		}
		return
	}
}
