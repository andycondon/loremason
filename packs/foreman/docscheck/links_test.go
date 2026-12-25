package docscheck_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/andycondon/loremason/packs/foreman/docscheck"
	"github.com/andycondon/loremason/packs/foreman/toolset"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	findLychee = toolset.Command("command -v 'lychee'")
	lychee     = "lychee --config=/dev/null --offline --include-fragments=anchor-only" +
		" --no-progress --format=json --root-dir='/repo' --"
)

// fault is one entry of a made-up lychee report.
func fault(url, what string, line, column int) string {
	return fmt.Sprintf(`{"url": %q, "status": {"text": %q}, "span": {"line": %d, "column": %d}}`,
		url, what, line, column)
}

// lycheeReport is a made-up report: each page's faults, by the file.
func lycheeReport(pages map[string][]string) string {
	var entries []string
	for file, faults := range pages {
		entries = append(entries, fmt.Sprintf("%q: [%s]", file, strings.Join(faults, ",")))
	}
	return "{\n  \"total\": 1,\n  \"error_map\": {" + strings.Join(entries, ",") + "}\n}\n"
}

func links(t *testing.T, s *shell, pages ...string) []docscheck.Finding {
	t.Helper()
	f, err := docscheck.Links(context.Background(), "/repo", pages, s.make)
	require.NoError(t, err)
	return f
}

func TestNoPagesRunsNoLinkCheck(t *testing.T) {
	s := &shell{}
	assert.Empty(t, links(t, s))
	assert.Empty(t, s.ran)
}

func TestLycheeIsRunOutsideTheRepoOnNamesReadAsThemselves(t *testing.T) {
	command := toolset.Command(lychee + ` '/repo/it'\''s [[]1] [?] [*].md' '/repo/docs/b.md'`)
	s := &shell{results: map[toolset.Command]result{command: {output: lycheeReport(nil)}}}
	assert.Empty(t, links(t, s, "it's [1] ? *.md", "docs/b.md"))
	assert.Equal(t, []run{{"/repo", findLychee}, {"/", command}}, s.ran)
}

func TestBrokenLinksAreOneFindingSortedByPageAndPlace(t *testing.T) {
	gone := "File not found"
	out := "  [WARN] {odd}\n" + lycheeReport(map[string][]string{
		"/repo/b.md": {fault("file:///repo/gone.md", gone, 1, 1)},
		"/repo/a[1].md": {
			fault("error:", "Empty URL", 10, 1),
			fault("file:///repo/a%20b.md#no%20where", "Cannot find fragment", 2, 9),
			fault("file:///elsewhere/x.md", gone, 2, 1),
		},
	})
	command := toolset.Command(lychee + " '/repo/b.md' '/repo/a[[]1].md'")
	s := &shell{results: map[toolset.Command]result{command: {out, errExit}}}
	got := links(t, s, "b.md", "a[1].md")
	assert.Equal(t, []docscheck.Finding{{From: "links", Text: "" +
		"a[1].md:2: file:///elsewhere/x.md: File not found\n" +
		"a[1].md:2: a b.md#no where: Cannot find fragment\n" +
		"a[1].md:10: error:: Empty URL\n" +
		"b.md:1: gone.md: File not found\n"}}, got)
}

func TestSeveralRunsOfLycheeGiveOneFinding(t *testing.T) {
	var pages []string
	first, second := lychee, lychee
	for i := range 201 {
		page := fmt.Sprintf("p%03d.md", i)
		pages = append(pages, page)
		if i < 200 {
			first += " '/repo/" + page + "'"
		} else {
			second += " '/repo/" + page + "'"
		}
	}
	s := &shell{results: map[toolset.Command]result{
		toolset.Command(first): {lycheeReport(map[string][]string{
			"/repo/p000.md": {fault("file:///repo/x.md", "gone", 1, 1)},
		}), errExit},
		toolset.Command(second): {lycheeReport(map[string][]string{
			"/repo/p200.md": {fault("file:///repo/y.md", "gone", 1, 1)},
		}), errExit},
	}}
	got := links(t, s, pages...)
	assert.Equal(t, []docscheck.Finding{{From: "links", Text: "p000.md:1: x.md: gone\np200.md:1: y.md: gone\n"}}, got)
}

func TestAMissingLycheeFailsTheCheck(t *testing.T) {
	s := &shell{results: map[toolset.Command]result{findLychee: {err: errExit}}}
	got := links(t, s, "a.md")
	assert.Equal(t, []docscheck.Finding{{From: "links", Text: "lychee isn't installed, so the links weren't checked"}}, got)
	assert.Len(t, s.ran, 1)
}

func TestLycheeWithoutAReportLeavesTheLinksNotChecked(t *testing.T) {
	command := toolset.Command(lychee + " '/repo/a.md'")
	for name, c := range map[string]struct {
		result result
		said   string
	}{
		"it printed why":     {result{"error: bad flag\n", errExit}, "error: bad flag"},
		"it printed nothing": {result{err: errExit}, errExit.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			s := &shell{results: map[toolset.Command]result{command: c.result}}
			got := links(t, s, "a.md")
			assert.Equal(t, []docscheck.Finding{{From: "links", Text: "the links weren't checked: " + c.said}}, got)
		})
	}
}

func TestLinksNotCheckedSaysWhy(t *testing.T) {
	got := docscheck.LinksNotChecked(errors.New("git failed"))
	assert.Equal(t, []docscheck.Finding{{From: "links", Text: "the links weren't checked: git failed"}}, got)
}

func TestACancelledLinkCheckIsAnErrorAndNoFinding(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s := &shell{}
	got, err := docscheck.Links(ctx, "/repo", []string{"a.md"}, s.make)
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, got)
	assert.Empty(t, s.ran)
}

func TestALinkCheckCutShortIsAnErrorAndNoFinding(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	command := toolset.Command(lychee + " '/repo/a.md'")
	s := &shell{cancel: cancel, cancelOn: command}
	got, err := docscheck.Links(ctx, "/repo", []string{"a.md"}, s.make)
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, got)
	assert.Equal(t, []run{{"/repo", findLychee}, {"/", command}}, s.ran)
}
