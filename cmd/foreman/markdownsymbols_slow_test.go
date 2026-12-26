//go:build slow

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/andycondon/loremason/internal/slowtest"
	"github.com/andycondon/loremason/internal/symbols"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Not parallel: it changes the current folder.
func TestMarkdownSymbolsWritesTheHeadings(t *testing.T) {
	top := t.TempDir()
	slowtest.Git(t, top, "init", "-q")
	page := "---\nname: tidy\n---\n\n# Tidy a [page](x.md)\n\n## Steps\n\n```\n# not one\n```\n\n## `Steps`\n"
	require.NoError(t, os.MkdirAll(filepath.Join(top, "docs"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(top, "docs", "a b.md"), []byte(page), 0o644))
	t.Chdir(top)

	code, stdout, stderr := foreman("markdown-symbols")

	assert.Equal(t, 0, code, stderr)
	table, diagnostics := symbols.Parse("table.json", []byte(stdout))
	require.Empty(t, diagnostics)
	var got [][3]string
	for _, s := range table.Symbols {
		got = append(got, [3]string{s.Name, s.Kind, s.Signature})
	}
	assert.Equal(t, [][3]string{
		{"docs/a b.md#tidy-a-page", "heading", "# Tidy a [page](x.md)"},
		{"docs/a b.md#steps", "heading", "## Steps"},
		{"docs/a b.md#steps-1", "heading", "## `Steps`"},
	}, got)
}
