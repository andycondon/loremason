//go:build slow

package main

import (
	"os"
	"path/filepath"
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

// Not parallel: it changes the current folder.
func TestDocsCheckComparesAPageWithTheRepoAndItsProgram(t *testing.T) {
	top := repoWithPage(t, "# A page\n\n```sh\n"+
		"cat docs/guide.md docs/gone.md\n"+
		"tool build --all\n"+
		"tool nope\n"+
		"tool build --nope\n"+
		"```\n")
	profile := "docs:\n  programs:\n  - name: tool\n    run: sh tool.sh\n"
	script := "case \"$*\" in\n" +
		"--help) printf 'Commands:\\n  build  Build it\\n' ;;\n" +
		"'build --help') printf 'Flags:\\n  --all  Build all\\n' ;;\n" +
		"*) exit 1 ;;\n" +
		"esac\n"
	require.NoError(t, os.Mkdir(filepath.Join(top, "docs"), 0o755))
	for name, text := range map[string]string{".loremason.yaml": profile, "tool.sh": script, "docs/guide.md": "# A guide\n"} {
		require.NoError(t, os.WriteFile(filepath.Join(top, name), []byte(text), 0o644))
	}
	t.Chdir(top)

	code, stdout, stderr := foreman("docs", "check")

	assert.Equal(t, 1, code)
	assert.Empty(t, stderr)
	assert.Contains(t, stdout, "paths: failed\npage.md:4: `docs/gone.md` doesn't exist\n"+
		"commands: failed\n"+
		"page.md:6: `tool nope` isn't a command `tool --help` shows\n"+
		"page.md:7: `tool build --nope` isn't a flag `tool build --help` shows\n")
	assert.NotContains(t, stdout, "page.md:5:")
}
