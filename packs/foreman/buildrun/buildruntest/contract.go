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
	Remove(dir buildrun.Path, name string)
	Commit(dir buildrun.Path, message string) buildrun.Commit
	// SetDefaultBranch records branch as the default of the remote of the
	// repository at root, giving it a remote when it has none.
	SetDefaultBranch(root buildrun.Path, branch string)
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

	t.Run("the default branch is the one recorded, or none", func(t *testing.T) {
		repo, root, worktree := setup(t)
		got, err := repo.DefaultBranch(root)
		require.NoError(t, err)
		assert.Empty(t, got)
		repo.SetDefaultBranch(root, "team/main")
		for _, dir := range []buildrun.Path{root, worktree} {
			got, err = repo.DefaultBranch(dir)
			require.NoError(t, err)
			assert.Equal(t, "team/main", got, dir)
		}
	})

	t.Run("a branch gives its own latest commit, and only a branch does", func(t *testing.T) {
		repo, root, worktree := setup(t)
		repo.Write(worktree, "a", "1")
		latest := repo.Commit(worktree, "more")
		got, err := repo.BranchHead(root, "run-1")
		require.NoError(t, err)
		assert.Equal(t, latest, got)
		for _, name := range []string{"run-2", "run-1~1", string(latest)} {
			got, err = repo.BranchHead(root, name)
			require.NoError(t, err, name)
			assert.Empty(t, got, name)
		}
	})

	t.Run("a removed worktree is put back on its branch", func(t *testing.T) {
		repo, root, worktree := setup(t)
		repo.Write(worktree, "a", "1")
		head := repo.Commit(worktree, "more")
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
		head := repo.Commit(worktree, "more")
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
	t.Run("the log lists the commits since one, oldest first", func(t *testing.T) {
		repo, root, worktree := setup(t)
		base, err := repo.Head(root)
		require.NoError(t, err)
		repo.Write(worktree, "a", "1")
		first := repo.Commit(worktree, "one\n\nBrief: t/b1\n")
		repo.Write(worktree, "a", "2")
		second := repo.Commit(worktree, "two")
		log, err := repo.Log(worktree, base)
		require.NoError(t, err)
		require.Len(t, log, 2)
		assert.Equal(t, first, log[0].Commit)
		assert.Contains(t, log[0].Message, "\nBrief: t/b1")
		assert.Equal(t, second, log[1].Commit)
		prefix, err := repo.Prefix(worktree)
		require.NoError(t, err)
		assert.Empty(t, prefix)
	})

	t.Run("what changed since a commit is what its files and the head's differ in", func(t *testing.T) {
		repo, _, worktree := setup(t)
		repo.Write(worktree, "same", "1")
		repo.Write(worktree, "edited", "1")
		repo.Write(worktree, "deleted", "2")
		repo.Write(worktree, "old", "3")
		since := repo.Commit(worktree, "one")
		repo.Write(worktree, "edited", "4")
		repo.Write(worktree, "dir/added", "5")
		repo.Remove(worktree, "deleted")
		repo.Remove(worktree, "old")
		repo.Write(worktree, "renamed", "3")
		repo.Commit(worktree, "two")
		repo.Write(worktree, "same", "uncommitted")
		repo.Write(worktree, "new", "uncommitted")
		changed, err := repo.ChangedSince(worktree, since)
		require.NoError(t, err)
		assert.ElementsMatch(t, []buildrun.Path{"edited", "dir/added", "deleted", "old", "renamed"}, changed)
	})

	t.Run("a checkout holds a commit and nothing of the worktree's", func(t *testing.T) {
		repo, root, worktree := setup(t)
		repo.Write(worktree, "a", "1")
		head := repo.Commit(worktree, "one")
		repo.Write(worktree, "a", "uncommitted")
		repo.Write(worktree, "new", "uncommitted")
		co := buildrun.Path(filepath.Join(t.TempDir(), "co"))
		require.NoError(t, repo.AddCheckout(root, co, head))
		content, _ := repo.Read(co, "a")
		assert.Equal(t, "1", content)
		_, there := repo.Read(co, "new")
		assert.False(t, there)
		files, err := repo.Files(co)
		require.NoError(t, err)
		assert.Contains(t, files, buildrun.Path("a"))

		repo.Write(co, "a", "changed")
		repo.Write(co, "dir/added", "x")
		repo.Write(co, "ignored.log", "x")
		changed, err := repo.Changed(co)
		require.NoError(t, err)
		assert.ElementsMatch(t, []buildrun.Path{"a", "dir/added"}, changed)
		require.NoError(t, repo.Detach(co, head))
		changed, err = repo.Changed(co)
		require.NoError(t, err)
		assert.Empty(t, changed)

		require.NoError(t, repo.RemoveCheckout(root, co))
		assert.NoDirExists(t, string(co))
	})

	t.Run("committing files leaves other uncommitted changes alone", func(t *testing.T) {
		repo, root, worktree := setup(t)
		for _, name := range []string{"clean", "dirty", "gone", "other"} {
			repo.Write(worktree, name, "1")
		}
		head := repo.Commit(worktree, "one")
		co := buildrun.Path(filepath.Join(t.TempDir(), "co"))
		require.NoError(t, repo.AddCheckout(root, co, head))
		repo.Write(co, "clean", "fixed")
		repo.Write(co, "dirty", "fixed")
		repo.Write(co, "added", "fixed")
		repo.Remove(co, "gone")
		repo.Write(worktree, "dirty", "uncommitted")
		repo.Write(worktree, "other", "uncommitted")

		made, err := repo.CommitFiles(worktree, co, []buildrun.Path{"clean", "dirty", "added", "gone"}, "fix\n\nBrief: t/b1\n")
		require.NoError(t, err)
		require.NotEmpty(t, made)
		got, err := repo.Head(worktree)
		require.NoError(t, err)
		assert.Equal(t, made, got)
		branch, err := repo.CurrentBranch(worktree)
		require.NoError(t, err)
		assert.Equal(t, "run-1", branch)
		for name, want := range map[string]string{"clean": "fixed", "added": "fixed", "dirty": "uncommitted", "other": "uncommitted"} {
			content, _ := repo.Read(worktree, name)
			assert.Equal(t, want, content, name)
		}
		_, there := repo.Read(worktree, "gone")
		assert.False(t, there)
		changed, err := repo.Changed(worktree)
		require.NoError(t, err)
		assert.ElementsMatch(t, []buildrun.Path{"dirty", "other"}, changed)
		require.NoError(t, repo.Discard(worktree))
		content, _ := repo.Read(worktree, "dirty")
		assert.Equal(t, "fixed", content)

		again, err := repo.CommitFiles(worktree, co, []buildrun.Path{"clean"}, "nothing")
		require.NoError(t, err)
		assert.Empty(t, again)
	})
}
