package vcs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=T", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func setup(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	for _, k := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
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
	gitIn(t, dir, append([]string{"init", "-q"}, extra...)...)
	os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	os.WriteFile(filepath.Join(dir, "sub", "f"), []byte("x"), 0o644)
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-q", "-m", "one")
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
	gitIn(t, m, "worktree", "add", "-q", "--detach", wt)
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
	gitIn(t, tmp, "clone", "-q", "--bare", m, bare)
	bwt := filepath.Join(tmp, "bwt")
	gitIn(t, bare, "worktree", "add", "-q", "--detach", bwt)
	wantNot(t, bwt)

	s := filepath.Join(tmp, "s")
	repo(t, s, "--separate-git-dir", filepath.Join(tmp, "sep.git"))
	swt := filepath.Join(tmp, "swt")
	gitIn(t, s, "worktree", "add", "-q", "--detach", swt)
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
