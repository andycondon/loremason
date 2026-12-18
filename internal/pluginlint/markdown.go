package pluginlint

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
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

// nameShape is a bare name's whole text: kebab-case, as a reference's parts are.
var nameShape = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// spanName reads text, a code span's whole text, as a bare name, such as a
// plugin's or a skill's; ok is false unless the whole text is kebab-case, so
// alpha:one, Alpha and `a b` are not names.
func spanName(text string) (name string, ok bool) {
	if !nameShape.MatchString(text) {
		return "", false
	}
	return text, true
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

// MarkdownTable is a table in a Markdown file, as goldmark's table extension reads it.
type MarkdownTable struct {
	Line   int           // the line its header row is on
	Header []Cell        // its header row's cells, in order
	Rows   []MarkdownRow // its body rows, in order
}

// MarkdownRow is one body row of a MarkdownTable.
type MarkdownRow struct {
	Line  int    // the line it is on
	Cells []Cell // in order; a row with fewer cells than the header has empty ones added
}

// Cell is one cell of a Markdown table's row.
type Cell struct {
	Text  string   // its text, with Markdown's marks dropped and the text of its code spans kept, trimmed of spaces
	Codes []string // the whole text of each code span in it, in order, as spanText gives it; nil when none
}

// HeaderText is the text of the table's first header cell, "" when it has none.
func (t *MarkdownTable) HeaderText() string {
	if len(t.Header) == 0 {
		return ""
	}
	return t.Header[0].Text
}

// readTables returns each table in the Markdown src, the whole text of a
// file, in the order they appear, as goldmark with its table extension finds
// them, so a table in a list item or a quote is read and text in a fenced
// code block is not. Lines are counted from 1. It returns nil when there are none.
func readTables(src []byte) []MarkdownTable {
	doc := goldmark.New(goldmark.WithExtensions(extension.Table)).Parser().Parse(text.NewReader(src))
	var out []MarkdownTable
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		tbl, ok := n.(*east.Table)
		if !ok || !entering {
			return ast.WalkContinue, nil
		}
		t := MarkdownTable{Line: posLine(src, tbl.Pos())}
		for c := tbl.FirstChild(); c != nil; c = c.NextSibling() {
			switch c := c.(type) {
			case *east.TableHeader:
				t.Header = cellsOf(c, src)
			case *east.TableRow:
				t.Rows = append(t.Rows, MarkdownRow{Line: posLine(src, c.Pos()), Cells: cellsOf(c, src)})
			}
		}
		out = append(out, t)
		return ast.WalkSkipChildren, nil
	})
	return out
}

// posLine is the line, from 1, of the byte offset pos in src, which a node's
// Pos may leave outside it.
func posLine(src []byte, pos int) int {
	return lineAt(src, min(max(pos, 0), len(src)))
}

// cellsOf reads each cell of a table's header or body row.
func cellsOf(row ast.Node, src []byte) []Cell {
	var out []Cell
	for c := row.FirstChild(); c != nil; c = c.NextSibling() {
		var b strings.Builder
		var codes []string
		_ = ast.Walk(c, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
			if !entering {
				return ast.WalkContinue, nil
			}
			switch n := n.(type) {
			case *ast.CodeSpan:
				if s, _, ok := spanText(n, src); ok {
					codes = append(codes, s)
				}
			case *ast.Text:
				b.Write(n.Segment.Value(src))
			case *ast.String:
				b.Write(n.Value)
			}
			return ast.WalkContinue, nil
		})
		out = append(out, Cell{Text: strings.TrimSpace(b.String()), Codes: codes})
	}
	return out
}
