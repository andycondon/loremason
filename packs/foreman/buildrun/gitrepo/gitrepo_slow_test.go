//go:build slow

package gitrepo_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/andycondon/loremason/internal/slowtest"
	"github.com/andycondon/loremason/packs/foreman/buildrun"
	"github.com/andycondon/loremason/packs/foreman/buildrun/buildruntest"
	"github.com/andycondon/loremason/packs/foreman/buildrun/gitrepo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// repo is the adapter over a real repository, with what the contract needs to
// work in it.
type repo struct {
	gitrepo.Repo
	t *testing.T
}

func (r repo) Write(dir buildrun.Path, name, content string) {
	p := filepath.Join(string(dir), filepath.FromSlash(name))
	require.NoError(r.t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(r.t, os.WriteFile(p, []byte(content), 0o644))
}

func (r repo) Read(dir buildrun.Path, name string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(string(dir), filepath.FromSlash(name)))
	return string(data), err == nil
}

func (r repo) Remove(dir buildrun.Path, name string) {
	require.NoError(r.t, os.Remove(filepath.Join(string(dir), filepath.FromSlash(name))))
}

func (r repo) Commit(dir buildrun.Path, message string) buildrun.Commit {
	slowtest.Git(r.t, string(dir), "add", "-A")
	slowtest.Git(r.t, string(dir), "commit", "-q", "-m", message)
	return buildrun.Commit(slowtest.Git(r.t, string(dir), "rev-parse", "HEAD"))
}

func (r repo) SetDefaultBranch(root buildrun.Path, branch string) {
	if slowtest.Git(r.t, string(root), "remote") == "" {
		slowtest.Git(r.t, string(root), "remote", "add", "origin", ".")
	}
	slowtest.Git(r.t, string(root), "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/"+branch)
}

func newRepo(t *testing.T) (repo, buildrun.Path) {
	t.Helper()
	dir := t.TempDir()
	slowtest.Git(t, dir, "init", "-q") // also clears the GIT_* variables
	// The adapter commits as whoever the repository says.
	slowtest.Git(t, dir, "config", "user.name", "T")
	slowtest.Git(t, dir, "config", "user.email", "t@example.com")
	slowtest.Git(t, dir, "config", "commit.gpgsign", "false")
	r := repo{Repo: gitrepo.Repo{Env: os.Environ()}, t: t}
	r.Write(buildrun.Path(dir), ".gitignore", "ignored.log\n")
	r.Commit(buildrun.Path(dir), "one")
	return r, buildrun.Path(dir)
}

func TestRepoMeetsTheContract(t *testing.T) {
	buildruntest.Contract(t, func(t *testing.T) (buildruntest.Repo, buildrun.Path) {
		return newRepo(t)
	})
}

// A plain folder inside a checkout must not have the checkout around it
// thrown away.
func TestDiscardRefusesAFolderThatIsNotAWorktreesTop(t *testing.T) {
	r, root := newRepo(t)
	r.Write(root, "inner/new", "1")
	err := r.Discard(buildrun.Path(filepath.Join(string(root), "inner")))
	assert.ErrorContains(t, err, "isn't the top of a worktree")
	_, there := r.Read(root, "inner/new")
	assert.True(t, there)
}

func TestGitDirInTheEnvironmentIsLeftOut(t *testing.T) {
	r, root := newRepo(t)
	r.Env = append(r.Env, "GIT_DIR="+t.TempDir())
	_, err := r.Head(root)
	assert.NoError(t, err)
}

func TestDefaultBranchReadsTheRemotesRecord(t *testing.T) {
	t.Parallel()
	r, root := newRepo(t)
	git := func(args ...string) { slowtest.Git(t, string(root), args...) }
	record := func(remote, branch string) {
		git("symbolic-ref", "refs/remotes/"+remote+"/HEAD", "refs/remotes/"+remote+"/"+branch)
	}
	want := func(branch, why string) {
		t.Helper()
		got, err := r.DefaultBranch(root)
		require.NoError(t, err, why)
		assert.Equal(t, branch, got, why)
	}

	git("remote", "add", "upstream", ".")
	want("", "a remote with no default recorded")
	record("upstream", "trunk")
	want("trunk", "a single remote not called origin")
	git("remote", "add", "fork", ".")
	record("fork", "other")
	want("", "several remotes and no origin")
	git("remote", "add", "origin", ".")
	want("", "origin with no default recorded")
	record("origin", "main")
	want("main", "several remotes and an origin")

	_, err := r.DefaultBranch(buildrun.Path(t.TempDir()))
	assert.Error(t, err, "not a repository")
}
