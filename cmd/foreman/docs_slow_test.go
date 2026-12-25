//go:build slow

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/slowtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Not parallel: it changes the current folder.
func TestDocsCheckRunsALinterWithSh(t *testing.T) {
	top := docsRepo(t, "  - name: made-up\n    run: sh lint.sh\n")
	// lint.sh is found, and sees .git, only when it runs in the top level.
	script := "test -d .git && echo 'in the top level'\n" +
		"echo 'on standard output'\n" +
		"echo 'on standard error' >&2\n" +
		"exit 1\n"
	require.NoError(t, os.WriteFile(filepath.Join(top, "lint.sh"), []byte(script), 0o644))
	slowtest.Git(t, top, "init", "-q")
	below := filepath.Join(top, "docs")
	require.NoError(t, os.Mkdir(below, 0o755))
	t.Chdir(below)

	code, stdout, stderr := foreman("docs", "check")

	assert.Equal(t, 1, code)
	assert.Empty(t, stderr)
	assert.Equal(t, "made-up: failed\nin the top level\non standard output\non standard error\n", stdout)
}

// repoWithPage makes a repository with no linters that holds one page.
func repoWithPage(t *testing.T, page string) string {
	t.Helper()
	top := docsRepo(t, "")
	slowtest.Git(t, top, "init", "-q")
	require.NoError(t, os.WriteFile(filepath.Join(top, "page.md"), []byte(page), 0o644))
	return top
}

// Not parallel: it changes the current folder and PATH.
func TestDocsCheckWarnsWhenAPageBreaksAStyleRule(t *testing.T) {
	slowtest.Vale(t)
	long := "This sentence goes on " + strings.Repeat("and on ", 20) + "until it ends.\n"
	t.Chdir(repoWithPage(t, "# A page\n\n"+long))

	code, stdout, stderr := foreman("docs", "check")

	assert.Equal(t, 0, code)
	assert.Empty(t, stderr)
	assert.Contains(t, stdout, "style: warning\n")
	assert.Contains(t, stdout, "page.md:3:")
	assert.Contains(t, stdout, "foreman.SentenceLength")
}

// Not parallel: it changes the current folder and PATH.
func TestDocsCheckPrintsNoStyleWarningWhenAPageKeepsEveryRule(t *testing.T) {
	slowtest.Vale(t)
	t.Chdir(repoWithPage(t, "# A page\n\nThis sentence is short.\n"))

	code, stdout, stderr := foreman("docs", "check")

	assert.Equal(t, 0, code)
	assert.Empty(t, stderr)
	assert.Empty(t, stdout)
}
