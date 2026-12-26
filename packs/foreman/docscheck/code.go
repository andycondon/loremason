package docscheck

import (
	"bytes"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// codeLine is one text of a page's code: an inline code span, or a line of a
// code block.
type codeLine struct {
	page   string
	line   int // where the text starts on the page
	text   string
	output bool // it is what a command printed, not what is typed
}

// shellLanguages are the languages of the fenced code blocks that are read. A
// block with no language is read too.
var shellLanguages = []string{"", "sh", "bash", "zsh", "shell", "console"}

// codeOn lists, in page order, the inline code spans of the page and the lines
// of its code blocks that are indented, or fenced with no language or a
// shell's. A span broken over lines is one text, as is a line of a block that
// ends in a backslash with the line after it. In a block with a line that
// starts with a "$ " prompt, every text that doesn't start with one is output.
func codeOn(p Page) []codeLine {
	src := []byte(p.Text)
	var found []codeLine
	add := func(start int, s string, output bool) {
		found = append(found, codeLine{
			page: p.Name, line: 1 + bytes.Count(src[:start], []byte("\n")), text: s, output: output,
		})
	}
	addBlock := func(lines *text.Segments) {
		var joined strings.Builder
		start := -1 // of the text being joined
		session := false
		for i := range lines.Len() {
			segment := lines.At(i)
			session = session || prompted(string(segment.Value(src)))
		}
		for i := range lines.Len() {
			segment := lines.At(i)
			if start < 0 {
				start = segment.Start
			}
			line := strings.TrimRight(string(segment.Value(src)), "\r\n")
			line, continued := strings.CutSuffix(line, `\`)
			joined.WriteString(line)
			if continued && i < lines.Len()-1 {
				// Output never takes in the prompted line after it.
				next := lines.At(i + 1)
				if !session || prompted(joined.String()) || !prompted(string(next.Value(src))) {
					continue
				}
			}
			add(start, joined.String(), session && !prompted(joined.String()))
			joined.Reset()
			start = -1
		}
	}
	doc := goldmark.DefaultParser().Parse(text.NewReader(src))
	// Walk fails only when the function it calls does, and this one doesn't.
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.CodeBlock:
			addBlock(n.Lines())
		case *ast.FencedCodeBlock:
			if slices.Contains(shellLanguages, string(n.Language(src))) {
				addBlock(n.Lines())
			}
		case *ast.CodeSpan:
			var span strings.Builder
			start := -1
			for c := n.FirstChild(); c != nil; c = c.NextSibling() {
				t, ok := c.(*ast.Text)
				if !ok {
					continue
				}
				value := string(t.Value(src))
				if start < 0 && strings.TrimSpace(value) != "" {
					start = t.Segment.Start
				}
				span.WriteString(value)
			}
			if start >= 0 {
				s := strings.NewReplacer("\r\n", " ", "\n", " ", `\|`, "|").Replace(span.String())
				add(start, strings.TrimSpace(s), false)
			}
		}
		return ast.WalkContinue, nil
	})
	return found
}

// prompted reports whether a line of a block starts with a "$ " prompt.
func prompted(line string) bool {
	return strings.HasPrefix(strings.TrimLeft(line, " "), "$ ")
}
