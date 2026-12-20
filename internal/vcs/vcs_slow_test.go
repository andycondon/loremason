//go:build slow

package vcs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/andycondon/loremason/internal/slowtest"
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
