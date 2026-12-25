//go:build slow

package main

import (
	"os"
	"path/filepath"
	"testing"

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
	below := filepath.Join(top, "docs")
	require.NoError(t, os.Mkdir(below, 0o755))
	t.Chdir(below)

	code, stdout, stderr := foreman("docs", "check")

	assert.Equal(t, 1, code)
	assert.Empty(t, stderr)
	assert.Equal(t, "made-up: failed\nin the top level\non standard output\non standard error\n", stdout)
}
