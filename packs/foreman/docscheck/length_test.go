package docscheck_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/andycondon/loremason/packs/foreman/docscheck"
	"github.com/andycondon/loremason/packs/foreman/repoprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var shortDocs = repoprofile.Docs{Areas: []repoprofile.Area{
	{Kind: "reference", Paths: []string{"short"}, MaxWords: new(5)},
}}

func TestLengthWarnsOnlyOfAPageOverItsLimit(t *testing.T) {
	for name, c := range map[string]struct {
		page, text string
		want       string // none when the page isn't over its limit
	}{
		"one word under":     {"short/a.md", "a b c d", ""},
		"exactly at":         {"short/a.md", "a b c d e", ""},
		"one over":           {"short/a.md", "a b c d e f", "short/a.md: 6 words, over its limit of 5\n"},
		"all white space":    {"short/a.md", "a\tb\nc\r\n\n  d e\n", ""},
		"front matter, code": {"short/a.md", "---\na: b\n---\n```\nc\n", "short/a.md: 6 words, over its limit of 5\n"},
		"at the default":     {"a.md", strings.Repeat("w ", 2500), ""},
		"over the default":   {"a.md", strings.Repeat("w ", 2501), "a.md: 2501 words, over its limit of 2500\n"},
	} {
		t.Run(name, func(t *testing.T) {
			got := docscheck.Length([]docscheck.Page{{Name: c.page, Text: c.text}}, shortDocs)
			if c.want == "" {
				assert.Empty(t, got)
				return
			}
			assert.Equal(t, []docscheck.Finding{{From: "length", Warning: true, Text: c.want}}, got)
		})
	}
}

func TestLengthGivesOneFindingWithALineForEachPageOverItsLimit(t *testing.T) {
	long := "a b c d e f"

	got := docscheck.Length([]docscheck.Page{
		{Name: "short/b.md", Text: long},
		{Name: "short/c.md", Text: "a"},
		{Name: "short/a.md", Text: long},
	}, shortDocs)

	require.Len(t, got, 1)
	assert.Regexp(t, "^short/b.md: [^\n]*\nshort/a.md: [^\n]*\n$", got[0].Text)
}

func TestLengthNotChecked(t *testing.T) {
	got := docscheck.LengthNotChecked(errors.New("git can't list the pages"))

	require.Len(t, got, 1)
	assert.Equal(t, "length", got[0].From)
	assert.True(t, got[0].Warning)
	assert.Contains(t, got[0].Text, "git can't list the pages")
}
