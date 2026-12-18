package pluginlint

import (
	"bytes"
	"io/fs"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/record"
)

// readItem reads its file, a skill's (skill true) or an agent's: the
// references in the code spans of its body, and for a skill its frontmatter
// agent: field. The body is what follows the frontmatter (record.Split), or the
// whole file when it has none; the frontmatter is never read for references.
// Only a skill's frontmatter is read as YAML, through record.Parse; when Parse
// can't read it, FieldsErr holds Parse's first error, and the agent: field is
// read from its own line alone (readAgentLine). Parse also returns a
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
	if !skill || !hasFront || len(bytes.TrimSpace(header)) == 0 {
		return nil
	}
	r, errs := record.Parse(raw)
	if r == nil {
		it.FieldsErr = errs[0]
		readAgentLine(it, header)
		return nil
	}
	if v, ok := r.Header.Get("agent"); ok {
		if s, ok := v.Text(); ok && s != "" {
			it.AgentField = &Field{Pos: diag.Pos{Path: it.Path, Line: v.Line()}, Value: s}
		}
	}
	return nil
}

// agentKey matches a header line that starts a top-level agent: field.
var agentKey = regexp.MustCompile(`^agent[ \t]*:`)

// readAgentLine reads a skill's agent: field from its first top-level
// agent: line alone, for a header the rest of which isn't YAML. The line is
// read through yaml.v3 on its own: a text value sets it.AgentField, as in a
// header Parse can read; a line that isn't YAML sets it.AgentUnread, since
// the check can't tell what the field names. A value that isn't text is
// ignored, as it is there. The header starts on line 2 of the file.
func readAgentLine(it *Item, header []byte) {
	for i, line := range strings.Split(string(header), "\n") {
		if !agentKey.MatchString(line) {
			continue
		}
		pos := diag.Pos{Path: it.Path, Line: i + 2}
		var m map[string]any
		if err := yaml.Unmarshal([]byte(line), &m); err != nil {
			it.AgentUnread = &pos
			return
		}
		if s, ok := m["agent"].(string); ok && s != "" {
			it.AgentField = &Field{Pos: pos, Value: s}
		}
		return
	}
}
