package docscheck_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/andycondon/loremason/packs/foreman/docscheck"
	"github.com/andycondon/loremason/packs/foreman/repoprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var runbookDocs = repoprofile.Docs{Areas: []repoprofile.Area{{Kind: repoprofile.Runbook, Paths: []string{"runbooks"}}}}

func TestRunbooksReadsTheRecordOfBeingFollowed(t *testing.T) {
	const (
		never      = "nobody has recorded following it"
		unreadable = "can't be read"
	)
	for name, c := range map[string]struct {
		text string
		want []string // none when the record is good
	}{
		"no front matter":             {"# Restore\n", []string{never, "last_followed"}},
		"an empty front matter":       {"---\n---\n", []string{never, "last_followed"}},
		"no such field":               {"---\ntitle: Restore\n---\n", []string{never, "last_followed"}},
		"a blank field":               {"---\nlast_followed:\n---\n", []string{never, "last_followed"}},
		"a blank text":                {"---\nlast_followed: ' '\n---\n", []string{never, "last_followed"}},
		"a word":                      {"---\nlast_followed: soon\n---\n", []string{unreadable, `"soon"`}},
		"a day that is none":          {"---\nlast_followed: 2026-02-30\n---\n", []string{unreadable, `"2026-02-30"`}},
		"another form":                {"---\nlast_followed: 2026-3-1\n---\n", []string{unreadable, `"2026-3-1"`}},
		"a list":                      {"---\nlast_followed: [2026-03-01]\n---\n", []string{unreadable}},
		"front matter that's a list":  {"---\n- a\n---\n", []string{unreadable, "YAML mapping"}},
		"front matter that's no YAML": {"---\na: [\n---\n", []string{unreadable, "YAML mapping"}},
		"infinity":                    {"---\nlast_followed: .inf\n---\n", []string{unreadable, `".inf"`}},
		"an anchored day":             {"---\nlast_followed: &x 2026-03-01\n---\n", nil},
		"a day":                       {"---\nlast_followed: 2026-03-01\n---\n", nil},
		"a quoted day":                {"---\nlast_followed: \"2026-03-01\"\n---\n", nil},
		"a day long ago":              {"---\nlast_followed: 1999-01-01\n---\n", nil},
	} {
		t.Run(name, func(t *testing.T) {
			got := docscheck.Runbooks([]docscheck.Page{{Name: "runbooks/a.md", Text: c.text}}, runbookDocs)
			if c.want == nil {
				assert.Empty(t, got)
				return
			}
			require.Len(t, got, 1)
			assert.Equal(t, "runbooks", got[0].From)
			assert.True(t, got[0].Warning)
			assert.Regexp(t, "^runbooks/a.md: ", got[0].Text)
			for _, want := range c.want {
				assert.Contains(t, got[0].Text, want)
			}
		})
	}
}

func TestRunbooksGivesOneFindingWithALineForEachRunbookAtFault(t *testing.T) {
	docs := repoprofile.Docs{Areas: append(slices.Clone(runbookDocs.Areas),
		repoprofile.Area{Kind: "reference", Paths: []string{"reference"}})}

	got := docscheck.Runbooks([]docscheck.Page{
		{Name: "runbooks/b.md"},
		{Name: "reference/d.md"},
		{Name: "other.md"},
		{Name: "runbooks/c.md", Text: "---\nlast_followed: 2026-03-01\n---\n"},
		{Name: "runbooks/a.md"},
	}, docs)

	require.Len(t, got, 1)
	assert.Regexp(t, "^runbooks/b.md: [^\n]*\nrunbooks/a.md: [^\n]*\n$", got[0].Text)
}

func TestRunbooksNotChecked(t *testing.T) {
	got := docscheck.RunbooksNotChecked(errors.New("git can't list the pages"))

	require.Len(t, got, 1)
	assert.Equal(t, "runbooks", got[0].From)
	assert.True(t, got[0].Warning)
	assert.Contains(t, got[0].Text, "git can't list the pages")
}
