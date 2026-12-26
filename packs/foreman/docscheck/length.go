package docscheck

import (
	"fmt"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"

	"github.com/andycondon/loremason/packs/foreman/repoprofile"
)

// Length warns about the pages that have more words than the limit docs gives
// them. A page's words are all the text of its file split at white space, so
// front matter, tables and code count too. What a Mermaid diagram is made of
// doesn't: nobody reads it, and a limit on words shouldn't cost a page its
// diagrams.
//
// It gives at most one finding, always a warning, with a line for each page
// over its limit, in the order of pages.
func Length(pages []Page, docs repoprofile.Docs) []Finding {
	var over strings.Builder
	for _, p := range pages {
		n, limit := wordsOn(p), docs.WordLimit(p.Name)
		if n > limit {
			fmt.Fprintf(&over, "%s: %d words, over its limit of %d\n", p.Name, n, limit)
		}
	}
	if over.Len() == 0 {
		return nil
	}
	return lengthWarning(over.String())
}

// wordsOn counts the words of a page, without those inside its Mermaid blocks.
func wordsOn(p Page) int {
	src := []byte(p.Text)
	n := len(strings.Fields(p.Text))
	doc := goldmark.DefaultParser().Parse(text.NewReader(src))
	// Walk fails only when the function it calls does, and this one doesn't.
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		block, ok := node.(*ast.FencedCodeBlock)
		if entering && ok && string(block.Language(src)) == "mermaid" {
			n -= len(strings.Fields(string(block.Lines().Value(src))))
		}
		return ast.WalkContinue, nil
	})
	return n
}

func lengthWarning(text string) []Finding {
	return []Finding{{From: "length", Warning: true, Text: text}}
}
