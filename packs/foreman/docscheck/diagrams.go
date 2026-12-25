package docscheck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/andycondon/loremason/packs/foreman/toolset"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// Page is one page of a repo's docs.
type Page struct {
	Name string // its path relative to the top level
	Text string
}

// goodDiagram renders wherever mmdc works, so its failing says mmdc can't.
const goodDiagram = "graph TD\n  A-->B\n"

// maxTextSize is Mermaid's default limit on a diagram's source, counted as a
// JavaScript string's length.
const maxTextSize = 50_000

// Diagrams fails a page whose Mermaid diagram doesn't render, which Mermaid's
// mmdc decides, run in the folder top once for each diagram. When no page has a
// diagram, nothing is run.
//
// It gives at most one finding, never a warning: for each diagram that doesn't
// render, in page order, a line naming the page, the line of the diagram's
// opening fence and its number on the page, then what mmdc said. When mmdc
// isn't installed, or can't render a diagram known to be good, the finding says
// the diagrams weren't checked. When ctx ends, Diagrams returns an error
// wrapping ctx.Err().
//
// One case is decided here, not by mmdc: a diagram over Mermaid's text limit of
// 50,000 characters doesn't render, and mmdc isn't run on it. mmdc would exit 0,
// having drawn a picture that only says the limit was exceeded.
func Diagrams(ctx context.Context, top string, pages []Page, shell Shell) ([]Finding, error) {
	var all []diagram
	for _, p := range pages {
		all = append(all, diagramsOn(p)...)
	}
	if len(all) == 0 {
		return nil, nil
	}
	found, err := installed(ctx, top, "mmdc", shell)
	if err != nil {
		return nil, err
	}
	if !found {
		return diagramsFinding("mmdc isn't installed, so the diagrams weren't checked"), nil
	}
	var report strings.Builder
	works := false // mmdc has rendered goodDiagram
	add := func(d diagram, fault string) {
		fmt.Fprintf(&report, "%s:%d: diagram %d doesn't render\n%s\n", d.page, d.line, d.number, fault)
	}
	for _, d := range all {
		if len(utf16.Encode([]rune(d.source))) > maxTextSize {
			add(d, fmt.Sprintf("it is over Mermaid's limit of %d characters", maxTextSize))
			continue
		}
		fault, err := render(ctx, top, d.source, shell)
		if err != nil {
			return nil, err
		}
		if fault == "" {
			continue
		}
		if !works {
			broken, err := render(ctx, top, goodDiagram, shell)
			if err != nil {
				return nil, err
			}
			if broken != "" {
				return DiagramsNotChecked(errors.New(broken)), nil
			}
			works = true
		}
		add(d, fault)
	}
	if report.Len() == 0 {
		return nil, nil
	}
	return diagramsFinding(report.String()), nil
}

// DiagramsNotChecked is the finding that the diagrams couldn't be checked, with
// the whole of why. It fails the check.
func DiagramsNotChecked(why error) []Finding {
	return diagramsFinding("the diagrams weren't checked: " + why.Error())
}

func diagramsFinding(text string) []Finding {
	return []Finding{{From: "diagrams", Text: text}}
}

type diagram struct {
	page   string
	line   int // of its opening fence
	number int // on its page, from 1
	source string
}

// diagramsOn lists the fenced code blocks in the language mermaid that a reader
// of the page sees.
func diagramsOn(p Page) []diagram {
	src := []byte(p.Text)
	var found []diagram
	doc := goldmark.DefaultParser().Parse(text.NewReader(src))
	// Walk fails only when the function it calls does, and this one doesn't.
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		block, ok := n.(*ast.FencedCodeBlock)
		if !ok || !entering || string(block.Language(src)) != "mermaid" {
			return ast.WalkContinue, nil
		}
		var source strings.Builder
		lines := block.Lines()
		for i := range lines.Len() {
			line := lines.At(i)
			source.Write(line.Value(src))
		}
		found = append(found, diagram{
			page: p.Name,
			// A block with a language has its info on the opening fence's line.
			line:   1 + bytes.Count(src[:block.Info.Segment.Start], []byte("\n")),
			number: len(found) + 1,
			source: source.String(),
		})
		return ast.WalkContinue, nil
	})
	return found
}

// stackLine is a line of a JavaScript stack trace, as Node or the browser
// writes it.
var stackLine = regexp.MustCompile(`(?m)^(\s+at .*|\S+ \([a-z]+://.*:\d+:\d+\)|[a-z]+://\S+:\d+:\d+)(\n|$)`)

// render has mmdc draw the diagram, and throws the picture away. fault is empty
// when it could, and otherwise what mmdc said, without its stack trace. It
// fails only when ctx ends.
func render(ctx context.Context, top, source string, shell Shell) (fault string, err error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("the diagram check was cut short: %w", err)
	}
	command := "printf %s " + quote(source) + " | mmdc -i - -o - -e svg >/dev/null"
	var out bytes.Buffer
	runErr := shell(top, &out).Run(ctx, toolset.Command(command))
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", fmt.Errorf("the diagram check was cut short: %w", ctxErr)
	}
	if runErr == nil {
		return "", nil
	}
	if said := strings.TrimSpace(stackLine.ReplaceAllString(out.String(), "")); said != "" {
		return said, nil
	}
	return runErr.Error(), nil
}
