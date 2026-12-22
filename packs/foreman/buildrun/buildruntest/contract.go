package buildruntest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/andycondon/loremason/packs/foreman/buildrun"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Repo is a buildrun.Git over a repository a test can work in.
type Repo interface {
	buildrun.Git
	Write(dir buildrun.Path, name, content string)
	Read(dir buildrun.Path, name string) (string, bool)
	Commit(dir buildrun.Path) buildrun.Commit
}

// Contract holds a buildrun.Git to the behaviour a run relies on. newRepo
// makes a repository with one commit, at root, that ignores ignored.log.
func Contract(t *testing.T, newRepo func(t *testing.T) (repo Repo, root buildrun.Path)) {
	setup := func(t *testing.T) (Repo, buildrun.Path, buildrun.Path) {
		t.Helper()
		repo, root := newRepo(t)
		base, err := repo.Head(root)
		require.NoError(t, err)
		worktree := buildrun.Path(filepath.Join(t.TempDir(), "wt"))
		require.NoError(t, repo.AddWorktree(root, worktree, "run-1", base))
		return repo, root, worktree
	}

	t.Run("a worktree is added on a new branch at the base", func(t *testing.T) {
		repo, root, worktree := setup(t)
		branch, err := repo.CurrentBranch(worktree)
		require.NoError(t, err)
		assert.Equal(t, "run-1", branch)
		base, err := repo.Head(root)
		require.NoError(t, err)
		head, err := repo.Head(worktree)
		require.NoError(t, err)
		assert.Equal(t, base, head)
		exists, err := repo.BranchExists(root, "run-1")
		require.NoError(t, err)
		assert.True(t, exists)
		exists, err = repo.BranchExists(root, "run-2")
		require.NoError(t, err)
		assert.False(t, exists)
	})

	t.Run("a removed worktree is put back on its branch", func(t *testing.T) {
		repo, root, worktree := setup(t)
		repo.Write(worktree, "a", "1")
		head := repo.Commit(worktree)
		require.NoError(t, os.RemoveAll(string(worktree)))
		require.NoError(t, repo.RestoreWorktree(root, worktree, "run-1"))
		branch, err := repo.CurrentBranch(worktree)
		require.NoError(t, err)
		assert.Equal(t, "run-1", branch)
		got, err := repo.Head(worktree)
		require.NoError(t, err)
		assert.Equal(t, head, got)
	})

	t.Run("discarding keeps commits and ignored files and nothing else", func(t *testing.T) {
		repo, _, worktree := setup(t)
		repo.Write(worktree, "tracked", "committed")
		head := repo.Commit(worktree)
		repo.Write(worktree, "tracked", "changed")
		repo.Write(worktree, "new", "1")
		repo.Write(worktree, "dir/new", "2")
		repo.Write(worktree, "ignored.log", "3")
		require.NoError(t, repo.Discard(worktree))
		got, err := repo.Head(worktree)
		require.NoError(t, err)
		assert.Equal(t, head, got)
		content, _ := repo.Read(worktree, "tracked")
		assert.Equal(t, "committed", content)
		for _, name := range []string{"new", "dir/new"} {
			_, there := repo.Read(worktree, name)
			assert.False(t, there, name)
		}
		_, there := repo.Read(worktree, "ignored.log")
		assert.True(t, there, "ignored.log")
	})
}
