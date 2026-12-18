package pluginlint

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// spanShape is a reference span's whole text: <prefix>:<name>, both
// kebab-case, after an optional / (a slash command), with optional arguments
// after a space.
var spanShape = regexp.MustCompile(`^/?([a-z][a-z0-9-]*):([a-z][a-z0-9-]*)(?: .*)?$`)

// spanRef reads text, a code span's whole text, as a reference. ok is false
// unless the whole text has spanShape: so tool:docs/a.md (a path), Tool:x, and
// a reference inside a longer span such as `see tool:x` are not references.
// Whether the prefix names a plugin is not its concern.
func spanRef(text string) (ref Ref, ok bool) {
	m := spanShape.FindStringSubmatch(text)
	if m == nil {
		return Ref{}, false
	}
	return Ref{Plugin: m[1], Name: m[2]}, true
}

// readSpans returns each reference read from an inline code span of the
// Markdown src, in the order they appear, as found by goldmark with its table
// extension (so a span in a table cell is read). Fenced and indented code
// blocks, raw HTML and plain prose hold no code span and yield none. src is
// the text of the file path from its line first on, so a span's line is first
// plus the line endings before it. It returns nil when there are none.
func readSpans(path string, src []byte, first int) []Span {
	doc := goldmark.New(goldmark.WithExtensions(extension.Table)).Parser().Parse(text.NewReader(src))
	var out []Span
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || n.Kind() != ast.KindCodeSpan {
			return ast.WalkContinue, nil
		}
		if s, start, ok := spanText(n, src); ok {
			if ref, ok := spanRef(s); ok {
				out = append(out, Span{Pos: diag.Pos{Path: path, Line: first + bytes.Count(src[:start], []byte("\n"))}, Ref: ref, Text: s})
			}
		}
		return ast.WalkSkipChildren, nil
	})
	return out
}

// spanText is a code span's text, with each line ending made a space as
// CommonMark does, and the offset in src where it starts; ok is false for a
// span with no text.
func spanText(n ast.Node, src []byte) (s string, start int, ok bool) {
	var b strings.Builder
	start = -1
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c := c.(type) {
		case *ast.Text:
			if start < 0 {
				start = c.Segment.Start
			}
			v := c.Segment.Value(src)
			b.Write(v)
			if (c.SoftLineBreak() || c.HardLineBreak()) && !bytes.HasSuffix(v, []byte("\n")) {
				b.WriteByte('\n')
			}
		case *ast.String:
			b.Write(c.Value)
		}
	}
	if start < 0 {
		return "", 0, false
	}
	return strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(b.String()), start, true
}
