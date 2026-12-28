//go:build slow

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/slowtest"
)

func TestHeldFindsCopiesThroughGit(t *testing.T) {
	slowtest.Git(t, t.TempDir(), "--version")
	w := newWorkspace(t, map[string]string{})
	root, err := filepath.EvalSymlinks(w.Root)
	require.NoError(t, err)
	slowtest.Git(t, root, "init", "-q")
	putFile(t, root, ".gitignore", "ignored/\n")
	putFile(t, root, "inbox/untracked.pdf", "sheet")
	putFile(t, root, "inbox/deep/upper.PDF", "sheet")
	putFile(t, root, "ignored/hidden.pdf", "sheet")
	putFile(t, root, "inbox/notes.txt", "sheet")

	code, out, errOut := mason("held", putFile(t, t.TempDir(), "a.pdf", "sheet"))

	assert.Equal(t, 0, code)
	assert.Equal(t, "no record holds it\n  copy: inbox/deep/upper.PDF\n  copy: inbox/untracked.pdf\n", out)
	assert.Empty(t, errOut)
}

// gitWorkspace is an empty workspace that is a git repository, and its root.
func gitWorkspace(t *testing.T) string {
	t.Helper()
	slowtest.Git(t, t.TempDir(), "--version")
	w := newWorkspace(t, map[string]string{})
	root, err := filepath.EvalSymlinks(w.Root)
	require.NoError(t, err)
	slowtest.Git(t, root, "init", "-q")
	return root
}

func TestHeldFindsASymlinkToAnIgnoredPDF(t *testing.T) {
	root := gitWorkspace(t)
	putFile(t, root, ".gitignore", "ignored/\n")
	putFile(t, root, "ignored/hidden.pdf", "sheet")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "inbox"), 0o755))
	require.NoError(t, os.Symlink("../ignored/hidden.pdf", filepath.Join(root, "inbox", "link.pdf")))

	code, out, errOut := mason("held", putFile(t, t.TempDir(), "a.pdf", "sheet"))

	assert.Equal(t, 0, code)
	assert.Equal(t, "no record holds it\n  copy: inbox/link.pdf\n", out)
	assert.Empty(t, errOut)
}

func TestHeldDoesNotSayNotHeldWhenGitWarns(t *testing.T) {
	root := gitWorkspace(t)
	require.NoError(t, os.Symlink(".gitignore", filepath.Join(root, ".gitignore")))

	code, out, errOut := mason("held", putFile(t, t.TempDir(), "a.pdf", "sheet"))

	assert.Equal(t, 0, code)
	assert.Equal(t, "no record holds it\n", out)
	assert.Contains(t, errOut, "git said: ")
	assert.Contains(t, errOut, ".gitignore")
}
