package pluginlint

import (
	"bytes"
	"io/fs"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/record"
)

// readItem reads it's file, a skill's (skill true) or an agent's: the
// references in the code spans of its body, and for a skill its frontmatter
// agent: field. The body is what follows the frontmatter (record.Split), or the
// whole file when it has none; the frontmatter is never read for references.
// Only a skill's frontmatter is read as YAML, through record.Parse; when Parse
// can't read it, FieldsErr holds Parse's first error. Parse also returns a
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
		return nil
	}
	if v, ok := r.Header.Get("agent"); ok {
		if s, ok := v.Text(); ok && s != "" {
			it.AgentField = &Field{Pos: diag.Pos{Path: it.Path, Line: v.Line()}, Value: s}
		}
	}
	return nil
}
