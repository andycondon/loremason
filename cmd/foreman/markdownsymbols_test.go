package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/andycondon/loremason/internal/symbols"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakePages replaces docsPages with one that lists names, and returns the
// folders it was asked for.
func fakePages(t *testing.T, names ...string) *[]string {
	t.Helper()
	var dirs []string
	real := docsPages
	t.Cleanup(func() { docsPages = real })
	docsPages = func(top string) ([]string, error) {
		dirs = append(dirs, top)
		return names, nil
	}
	return &dirs
}

func TestMarkdownSymbolsWritesTheTable(t *testing.T) {
	pages := []struct{ name, text string }{
		{"agents/helper.md", "---\nname: helper\ndescription: Helps when asked.\n---\n\nHelp.\n"},
		{"agents/reviewer.md", "---\nname: reviewer\ntools: Read, Grep\ndescription: Reviews a change.\n---\n\n## Report\n"},
		{"docs/guide.md", "# Guide\n\n## Steps\n\nDo them.\n"},
		{"skills/tidy/SKILL.md", "---\nname: tidy\nallowed-tools: [Read, Edit]\ndescription: Tidy a page.\n---\n\n# Tidy\n"},
	}
	golden, err := filepath.Abs(filepath.Join("testdata", "markdown-symbols", "table.json"))
	require.NoError(t, err)
	t.Chdir(t.TempDir())
	var names []string
	for _, p := range pages {
		require.NoError(t, os.MkdirAll(filepath.Dir(p.name), 0o755))
		require.NoError(t, os.WriteFile(p.name, []byte(p.text), 0o644))
		names = append(names, p.name)
	}
	dirs := fakePages(t, names...)

	code, stdout, stderr := foreman("markdown-symbols")

	assert.Equal(t, 0, code)
	assert.Empty(t, stderr)
	assert.Equal(t, []string{"."}, *dirs)
	if *update {
		require.NoError(t, os.MkdirAll(filepath.Dir(golden), 0o755))
		require.NoError(t, os.WriteFile(golden, []byte(stdout), 0o644))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err)
	assert.Equal(t, string(want), stdout)
	_, diagnostics := symbols.Parse("table.json", []byte(stdout))
	assert.Empty(t, diagnostics)
}

func TestMarkdownSymbolsFailsWhenAListedPageCantBeRead(t *testing.T) {
	t.Chdir(t.TempDir())
	fakePages(t, "gone.md")

	code, stdout, stderr := foreman("markdown-symbols")

	assert.Equal(t, 1, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "gone.md")
}
