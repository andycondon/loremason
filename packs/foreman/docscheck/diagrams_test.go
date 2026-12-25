package docscheck_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/andycondon/loremason/packs/foreman/docscheck"
	"github.com/andycondon/loremason/packs/foreman/toolset"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const findMmdc toolset.Command = "command -v 'mmdc'"

// renderCommand is the command that renders a diagram with no single quote.
func renderCommand(source string) toolset.Command {
	return toolset.Command("printf %s '" + source + "' | mmdc -i - -o - -e svg >/dev/null")
}

var renderGood = renderCommand("graph TD\n  A-->B\n")

func diagrams(t *testing.T, s *shell, pages ...docscheck.Page) []docscheck.Finding {
	t.Helper()
	f, err := docscheck.Diagrams(context.Background(), "/repo", pages, s.make)
	require.NoError(t, err)
	return f
}

func fence(source string) string { return "```mermaid\n" + source + "```\n" }

func page(name string, sources ...string) docscheck.Page {
	p := docscheck.Page{Name: name}
	for _, s := range sources {
		p.Text += fence(s)
	}
	return p
}

func failing(text string) []docscheck.Finding {
	return []docscheck.Finding{{From: "diagrams", Text: text}}
}

// rendered is the sources the fake shell was asked to render.
func rendered(s *shell) []toolset.Command {
	var c []toolset.Command
	for _, r := range s.ran {
		if r.command != findMmdc {
			c = append(c, r.command)
		}
	}
	return c
}

func TestEachDiagramAReaderSeesIsRenderedOnItsOwn(t *testing.T) {
	cases := map[string]struct {
		text string
		want []string
	}{
		"plain":              {"# Title\n\n```mermaid\none\n```\n\n```mermaid\ntwo\n```\n", []string{"one\n", "two\n"}},
		"in a list":          {"- item\n\n  ```mermaid\n  one\n    two\n  ```\n", []string{"one\n  two\n"}},
		"in a quote":         {"> ```mermaid\n> one\n> ```\n", []string{"one\n"}},
		"fenced with tildes": {"~~~mermaid\none\n~~~\n", []string{"one\n"}},
		"inside a fence":     {"````markdown\n```mermaid\none\n```\n````\n", nil},
		"in a comment":       {"<!--\n```mermaid\none\n```\n-->\n", nil},
		"another language":   {"```go\none\n```\n\n```\ntwo\n```\n", nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := &shell{}
			assert.Empty(t, diagrams(t, s, docscheck.Page{Name: "a.md", Text: c.text}))
			var want []toolset.Command
			for _, source := range c.want {
				want = append(want, renderCommand(source))
			}
			assert.Equal(t, want, rendered(s))
			for _, r := range s.ran {
				assert.Equal(t, "/repo", r.dir)
			}
		})
	}
}

func TestNoDiagramRunsNothing(t *testing.T) {
	s := &shell{results: map[toolset.Command]result{findMmdc: {err: errExit}}}
	assert.Empty(t, diagrams(t, s, docscheck.Page{Name: "a.md", Text: "# Title\n"}))
	assert.Empty(t, s.ran)
}

func TestOnlyTheDiagramThatDoesNotRenderIsReported(t *testing.T) {
	s := &shell{results: map[toolset.Command]result{renderCommand("two\n"): {"Parse error\n", errExit}}}
	got := diagrams(t, s, page("docs/a.md", "one\n", "two\n", "three\n"))
	assert.Equal(t, failing("docs/a.md:4: diagram 2 doesn't render\nParse error\n"), got)
	assert.True(t, docscheck.Report{Findings: got}.Failed())
}

func TestEveryBadDiagramIsInOneFindingInPageOrder(t *testing.T) {
	s := &shell{results: map[toolset.Command]result{
		renderCommand("bad\n"):   {"first\n", errExit},
		renderCommand("worse\n"): {err: errExit},
	}}
	got := diagrams(t, s, page("a.md", "bad\n"), page("b.md", "fine\n", "worse\n"))
	assert.Equal(t, failing("a.md:1: diagram 1 doesn't render\nfirst\n"+
		"b.md:4: diagram 2 doesn't render\n"+errExit.Error()+"\n"), got)
	assert.Equal(t, []toolset.Command{
		renderCommand("bad\n"), renderGood, renderCommand("fine\n"), renderCommand("worse\n"),
	}, rendered(s), "the good diagram is rendered once")
}

func TestTheStackTraceIsLeftOut(t *testing.T) {
	said := "\nError: Parse error on line 2:\n...A[oops\n---^\nExpecting 'SQE', got '1'\n" +
		"Parser.parseError (https://mermaid-cli-intercept.invalid/x/chunk.mjs:1721:21)\n" +
		"    at #evaluate (file:///x/ExecutionContext.js:416:19)\n" +
		"    at $eval ($eval at renderMermaid (file:///x/index.js:690:33), <anonymous>:43:47)\n" +
		"https://mermaid-cli-intercept.invalid/tmp/x/sequenceDiagram-QGIOQJWG.mjs:1604:14\n\n"
	s := &shell{results: map[toolset.Command]result{renderCommand("bad\n"): {said, errExit}}}
	assert.Equal(t, failing("a.md:1: diagram 1 doesn't render\n"+
		"Error: Parse error on line 2:\n...A[oops\n---^\nExpecting 'SQE', got '1'\n"),
		diagrams(t, s, page("a.md", "bad\n")))
}

func TestADiagramOverMermaidsTextLimitIsReportedAndNotRun(t *testing.T) {
	atLimit := strings.Repeat("a", 49_999) + "\n"
	// Two bytes a character, so well over the limit in bytes.
	otherScript := strings.Repeat("\u00e9", 49_999) + "\n"
	s := &shell{}
	got := diagrams(t, s, page("a.md", atLimit, "a"+atLimit, otherScript))
	assert.Equal(t, failing("a.md:4: diagram 2 doesn't render\n"+
		"it is over Mermaid's limit of 50000 characters\n"), got)
	assert.Equal(t, []toolset.Command{renderCommand(atLimit), renderCommand(otherScript)}, rendered(s))
}

func TestAMissingMmdcIsOneFindingAndIsNotRun(t *testing.T) {
	s := &shell{results: map[toolset.Command]result{findMmdc: {err: errExit}}}
	assert.Equal(t, failing("mmdc isn't installed, so the diagrams weren't checked"),
		diagrams(t, s, page("a.md", "one\n", "two\n")))
	assert.Equal(t, []run{{"/repo", findMmdc}}, s.ran)
}

func TestAnMmdcThatCantWorkNamesNoDiagram(t *testing.T) {
	s := &shell{results: map[toolset.Command]result{
		renderCommand("one\n"): {"no browser\n", errExit},
		renderGood:             {"no browser\n    at launch (file:///x.js:1:2)\n", errExit},
	}}
	assert.Equal(t, failing("the diagrams weren't checked: no browser"),
		diagrams(t, s, page("a.md", "one\n", "two\n")))
	assert.Equal(t, []toolset.Command{renderCommand("one\n"), renderGood}, rendered(s))
}

func TestADiagramReachesShAsItIs(t *testing.T) {
	s := &shell{}
	diagrams(t, s, page("a.md", `A["it's $HOME \n \\"]`+"\n"))
	assert.Equal(t, []toolset.Command{renderCommand(`A["it'\''s $HOME \n \\"]` + "\n")}, rendered(s))
}

func TestDiagramsThatCantBeCheckedFailSayingWhy(t *testing.T) {
	assert.Equal(t, failing("the diagrams weren't checked: git: not a repository\nfatal"),
		docscheck.DiagramsNotChecked(errors.New("git: not a repository\nfatal")))
}

func TestTheDiagramCheckStopsWhenTheContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	s := &shell{cancel: cancel}
	f, err := docscheck.Diagrams(ctx, "/repo", []docscheck.Page{page("a.md", "one\n")}, s.make)
	assert.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, f)
	assert.Len(t, s.ran, 1)
}
