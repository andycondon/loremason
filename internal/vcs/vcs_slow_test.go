//go:build slow

package vcs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/andycondon/loremason/internal/slowtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setup(t *testing.T) string {
	t.Helper()
	slowtest.Git(t, t.TempDir(), "--version") // skips without git; clears GIT_* variables
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return tmp
}

// repo makes a repository at dir with one commit holding sub/f.
func repo(t *testing.T, dir string, extra ...string) {
	t.Helper()
	os.MkdirAll(dir, 0o755)
	slowtest.Git(t, dir, append([]string{"init", "-q"}, extra...)...)
	os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	os.WriteFile(filepath.Join(dir, "sub", "f"), []byte("x"), 0o644)
	slowtest.Git(t, dir, "add", ".")
	slowtest.Git(t, dir, "commit", "-q", "-m", "one")
}

func want(t *testing.T, root, wantDir string) {
	t.Helper()
	got, ok := MainCheckout(root)
	if !ok {
		t.Fatalf("MainCheckout(%s) not ok", root)
	}
	if g, err := filepath.EvalSymlinks(got); err == nil {
		got = g
	}
	if got != wantDir {
		t.Errorf("MainCheckout(%s) = %s, want %s", root, got, wantDir)
	}
}

func wantNot(t *testing.T, root string) {
	t.Helper()
	if got, ok := MainCheckout(root); ok || got != "" {
		t.Errorf("MainCheckout(%s) = %q, %v; want false", root, got, ok)
	}
}

func TestMainCheckoutInTheMainCheckout(t *testing.T) {
	tmp := setup(t)
	m := filepath.Join(tmp, "m")
	repo(t, m)
	want(t, m, m)
	want(t, filepath.Join(m, "sub"), filepath.Join(m, "sub"))
}

func TestMainCheckoutFromALinkedWorktree(t *testing.T) {
	tmp := setup(t)
	m := filepath.Join(tmp, "m")
	repo(t, m)
	wt := filepath.Join(tmp, "wt")
	slowtest.Git(t, m, "worktree", "add", "-q", "--detach", wt)
	want(t, wt, m)
	want(t, filepath.Join(wt, "sub"), filepath.Join(m, "sub"))
	// A product folder written relative to the workspace resolves the same
	// from the linked worktree as from the main checkout.
	for _, rel := range []string{"", "sub"} {
		got, _ := MainCheckout(filepath.Join(wt, rel))
		inMain, _ := MainCheckout(filepath.Join(m, rel))
		if a, b := filepath.Join(got, "../iot"), filepath.Join(inMain, "../iot"); a != b {
			t.Errorf("from %q: ../iot is %s in the worktree, %s in main", rel, a, b)
		}
	}
}

func TestMainCheckoutRefusesBareAndSeparateGitDirs(t *testing.T) {
	tmp := setup(t)
	m := filepath.Join(tmp, "m")
	repo(t, m)
	bare := filepath.Join(tmp, "b", ".git")
	slowtest.Git(t, tmp, "clone", "-q", "--bare", m, bare)
	bwt := filepath.Join(tmp, "bwt")
	slowtest.Git(t, bare, "worktree", "add", "-q", "--detach", bwt)
	wantNot(t, bwt)

	s := filepath.Join(tmp, "s")
	repo(t, s, "--separate-git-dir", filepath.Join(tmp, "sep.git"))
	swt := filepath.Join(tmp, "swt")
	slowtest.Git(t, s, "worktree", "add", "-q", "--detach", swt)
	wantNot(t, swt)
	want(t, s, s)
}

func TestMainCheckoutNotInARepositoryOrWithoutGit(t *testing.T) {
	tmp := setup(t)
	plain := filepath.Join(tmp, "plain")
	os.MkdirAll(plain, 0o755)
	wantNot(t, plain)

	m := filepath.Join(tmp, "m")
	repo(t, m)
	t.Setenv("PATH", t.TempDir())
	wantNot(t, m)
}

// A workspace reached through a symlink resolves to the same folder as the
// real path, from the main checkout and from a linked worktree.
func TestMainCheckoutThroughASymlink(t *testing.T) {
	tmp := setup(t)
	m := filepath.Join(tmp, "m")
	repo(t, m)
	wt := filepath.Join(tmp, "wt")
	slowtest.Git(t, m, "worktree", "add", "-q", "--detach", wt)
	for _, c := range []struct{ real, wantDir string }{{m, m}, {wt, m}} {
		link := filepath.Join(tmp, "link-"+filepath.Base(c.real))
		if err := os.Symlink(c.real, link); err != nil {
			t.Skip("no symlinks")
		}
		want(t, link, c.wantDir)
		want(t, filepath.Join(link, "sub"), filepath.Join(c.wantDir, "sub"))
	}
}

func TestCommitHoldsAFileAsItIsNow(t *testing.T) {
	m := filepath.Join(setup(t), "m")
	repo(t, m)
	head := slowtest.Git(t, m, "rev-parse", "HEAD")
	if got := Commit(m, "sub/f"); got != head || got == "" {
		t.Errorf("clean tracked file: Commit = %q, want HEAD %q", got, head)
	}
	os.WriteFile(filepath.Join(m, "sub", "f"), []byte("changed"), 0o644)
	if got := Commit(m, "sub/f"); got != "" {
		t.Errorf("modified file: Commit = %q, want none", got)
	}
	os.WriteFile(filepath.Join(m, "new"), []byte("y"), 0o644)
	if got := Commit(m, "new"); got != "" {
		t.Errorf("untracked file: Commit = %q, want none", got)
	}
}

func TestFilesListsTrackedAndNewFilesThatMatch(t *testing.T) {
	m := filepath.Join(setup(t), "m")
	write := func(rel string) {
		t.Helper()
		path := filepath.Join(m, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte("x"), 0o644))
	}
	repo(t, m)
	write("tracked.md")
	write("sub/deep.md")
	write("deleted.md")
	write("other.txt")
	slowtest.Git(t, m, "add", ".")
	slowtest.Git(t, m, "commit", "-q", "-m", "two")
	require.NoError(t, os.Remove(filepath.Join(m, "deleted.md")))
	require.NoError(t, os.WriteFile(filepath.Join(m, ".gitignore"), []byte("ignored.md\n"), 0o644))
	write("ignored.md")
	write("untracked.md")
	write("a café page.md")

	got, err := Files(m, "*.md")

	require.NoError(t, err)
	assert.Equal(t, []string{"a café page.md", "sub/deep.md", "tracked.md", "untracked.md"}, got)
}

func TestFilesSaysWhatGitSaidWhenItFails(t *testing.T) {
	_, err := Files(setup(t), "*.md")

	assert.ErrorContains(t, err, "not a git repository")
}

func TestListedGivesEveryKindOfPathOnDisk(t *testing.T) {
	m := filepath.Join(setup(t), "m")
	repo(t, m)
	require.NoError(t, os.WriteFile(filepath.Join(m, "deleted.md"), []byte("x"), 0o644))
	slowtest.Git(t, m, "add", ".")
	slowtest.Git(t, m, "commit", "-q", "-m", "two")
	require.NoError(t, os.Remove(filepath.Join(m, "deleted.md")))
	require.NoError(t, os.Symlink("nowhere", filepath.Join(m, "dangling.md")))

	paths, said, err := Listed(m, "*.md")

	require.NoError(t, err)
	assert.Empty(t, said)
	assert.Equal(t, []string{"dangling.md"}, paths)
	files, err := Files(m, "*.md")
	require.NoError(t, err)
	assert.Empty(t, files)
}

func TestListedGivesGitsWarningWhenItSucceeds(t *testing.T) {
	m := filepath.Join(setup(t), "m")
	repo(t, m)
	require.NoError(t, os.Symlink(".gitignore", filepath.Join(m, ".gitignore")))

	paths, said, err := Listed(m, "sub/*")

	require.NoError(t, err)
	assert.Equal(t, []string{"sub/f"}, paths)
	assert.Contains(t, said, ".gitignore")
}

func TestLastCommittedReadsTheFileAsCommitted(t *testing.T) {
	root := setup(t)
	repo(t, root)
	path := filepath.Join(root, "sub", "board.yaml")
	commit := func(file, text, subject string) {
		require.NoError(t, os.WriteFile(file, []byte(text), 0o644))
		slowtest.Git(t, root, "add", file)
		slowtest.Git(t, root, "commit", "-q", "-m", subject)
	}
	commit(path, "first\n", "add the board")
	commit(path, "second\n\n\n", "change the board")
	changed := slowtest.Git(t, root, "log", "-1", "--format=%h %as")
	commit(filepath.Join(root, "other"), "x", "a later commit")
	require.NoError(t, os.WriteFile(path, []byte("staged\n"), 0o644))
	slowtest.Git(t, root, "add", path)
	require.NoError(t, os.WriteFile(path, []byte("on disk\n"), 0o644))

	got, err := LastCommitted(path)

	require.NoError(t, err)
	assert.Equal(t, "second\n\n\n", string(got.Text))
	assert.Equal(t, changed, got.Hash+" "+got.Date)
	assert.Equal(t, "T", got.Author)
	assert.Equal(t, "change the board", got.Subject)
}

func TestLastCommittedSaysWhyThereIsNone(t *testing.T) {
	root := setup(t)
	repo(t, root)
	staged := filepath.Join(root, "staged")
	require.NoError(t, os.WriteFile(staged, []byte("x"), 0o644))
	slowtest.Git(t, root, "add", staged)
	outside := filepath.Join(setup(t), "board.yaml")
	require.NoError(t, os.WriteFile(outside, []byte("x"), 0o644))

	_, err := LastCommitted(staged)
	assert.ErrorContains(t, err, "isn't committed")

	_, err = LastCommitted(outside)
	assert.ErrorContains(t, err, "isn't in a git repository")
}

// A git hook sets GIT_DIR and GIT_WORK_TREE, which would otherwise have git
// read another repository than the file's.
func TestLastCommittedReadsTheFilesOwnRepository(t *testing.T) {
	tmp := setup(t)
	commit := func(name, text, subject string) string {
		dir := filepath.Join(tmp, name)
		repo(t, dir)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "sub", "f"), []byte(text), 0o644))
		slowtest.Git(t, dir, "commit", "-q", "-a", "-m", subject)
		return dir
	}
	lamp := commit("lamp", "lamp board\n", "draw the lamp")
	fan := commit("fan", "fan board\n", "draw the fan")
	hash := slowtest.Git(t, lamp, "log", "-1", "--format=%h")
	// slowtest.Git clears these, so don't call it from here on.
	t.Setenv("GIT_DIR", filepath.Join(fan, ".git"))
	t.Setenv("GIT_WORK_TREE", fan)

	got, err := LastCommitted(filepath.Join(lamp, "sub", "f"))

	require.NoError(t, err)
	assert.Equal(t, "lamp board\n", string(got.Text))
	assert.Equal(t, hash, got.Hash)
	assert.Equal(t, "draw the lamp", got.Subject)
}
