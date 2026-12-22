//go:build slow

// The build skill's main-checkout.sh must agree with MainCheckout.

package vcs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/slowtest"
)

// runScript runs main-checkout.sh on root, with env added to the test's own
// environment, and returns the line it prints.
func runScript(t *testing.T, path, root string, env ...string) string {
	t.Helper()
	script, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	cmd := exec.Command(sh, script, root)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s %s: %v", path, root, err)
	}
	return strings.TrimSuffix(string(out), "\n")
}

const mainCheckoutScript = "../../plugins/foreman/skills/build/main-checkout.sh"

// resolved returns path with its symlinks followed, or as it is when it
// doesn't exist.
func resolved(path string) string {
	if r, err := filepath.EvalSymlinks(path); err == nil {
		return r
	}
	return path
}

// agrees fails the test unless the script prints MainCheckout's folder for
// root, or root when there is none. It returns what the script printed.
func agrees(t *testing.T, root string) string {
	t.Helper()
	got := resolved(runScript(t, mainCheckoutScript, root))
	wantDir, ok := MainCheckout(root)
	if !ok {
		wantDir = root
	}
	if wantDir = resolved(wantDir); got != wantDir {
		t.Errorf("main-checkout.sh %s = %s, want %s", root, got, wantDir)
	}
	return got
}

func TestMainCheckoutScriptAgreesWithMainCheckout(t *testing.T) {
	tmp := setup(t)
	m := filepath.Join(tmp, "m")
	repo(t, m)
	agrees(t, m)
	agrees(t, filepath.Join(m, "sub"))

	// A run started from a worktree lands under the main checkout.
	wt := filepath.Join(tmp, "wt")
	slowtest.Git(t, m, "worktree", "add", "-q", "--detach", wt)
	for _, rel := range []string{"", "sub"} {
		if got, wantDir := agrees(t, filepath.Join(wt, rel)), filepath.Join(m, rel); got != wantDir {
			t.Errorf("from the worktree's %q: %s, want %s", rel, got, wantDir)
		}
	}

	bare := filepath.Join(tmp, "b", ".git")
	slowtest.Git(t, tmp, "clone", "-q", "--bare", m, bare)
	bwt := filepath.Join(tmp, "bwt")
	slowtest.Git(t, bare, "worktree", "add", "-q", "--detach", bwt)
	agrees(t, bwt)

	s := filepath.Join(tmp, "s")
	repo(t, s, "--separate-git-dir", filepath.Join(tmp, "sep.git"))
	swt := filepath.Join(tmp, "swt")
	slowtest.Git(t, s, "worktree", "add", "-q", "--detach", swt)
	agrees(t, s)
	agrees(t, swt)

	super := filepath.Join(tmp, "super")
	repo(t, super)
	slowtest.Git(t, super, "-c", "protocol.file.allow=always", "submodule", "add", "-q", m, "ws")
	if got := agrees(t, filepath.Join(super, "ws")); strings.HasPrefix(got, filepath.Join(super, ".git")) {
		t.Errorf("a submodule workspace resolves inside the git dir: %s", got)
	}

	plain := filepath.Join(tmp, "plain")
	if err := os.MkdirAll(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := agrees(t, plain); got != plain {
		t.Errorf("outside a repository: %s, want %s", got, plain)
	}
}

func TestRunFolderOutlivesItsStartingWorktree(t *testing.T) {
	tmp := setup(t)
	m := filepath.Join(tmp, "m")
	repo(t, m)
	wt1 := filepath.Join(tmp, "wt1")
	wt2 := filepath.Join(tmp, "wt2")
	slowtest.Git(t, m, "worktree", "add", "-q", "--detach", wt1)
	slowtest.Git(t, m, "worktree", "add", "-q", "--detach", wt2)

	dir := runScript(t, mainCheckoutScript, wt1)
	// A run started from a workspace worktree: its folder goes under the main checkout.
	if got := resolved(dir); got != m {
		t.Fatalf("from wt1: %s, want %s", got, m)
	}
	run := filepath.Join(dir, ".loremason", "runs", "prd_x-20260101T000000")
	if err := os.MkdirAll(run, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"run.json":      `{"runID":"prd_x-20260101T000000","product":"p"}`,
		"run-log.jsonl": `{"event":"started"}` + "\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(run, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	slowtest.Git(t, m, "worktree", "remove", wt1)
	// The starting worktree is removed: it is gone.
	if _, err := os.Stat(wt1); !os.IsNotExist(err) {
		t.Fatalf("wt1 still there: %v", err)
	}
	// The starting worktree is removed: the run folder keeps its saved outputs and run log.
	for name, content := range files {
		got, err := os.ReadFile(filepath.Join(run, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != content {
			t.Errorf("%s = %q, want %q", name, got, content)
		}
	}

	again := runScript(t, mainCheckoutScript, wt2)
	// A run is started again: another worktree gives the same main checkout.
	if got := resolved(again); got != m {
		t.Fatalf("from wt2: %s, want %s", got, m)
	}
	// A run is started again: the run folder is found there.
	found, err := filepath.Glob(filepath.Join(again, ".loremason", "runs", "prd_x-*", "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(run, "run.json"); len(found) != 1 || resolved(found[0]) != resolved(want) {
		t.Errorf("found %q, want only %s", found, want)
	}
	// A run started from a workspace worktree: the second worktree holds no run folder.
	if _, err := os.Stat(filepath.Join(wt2, ".loremason")); !os.IsNotExist(err) {
		t.Errorf("wt2 holds .loremason: %v", err)
	}
}

func TestMainCheckoutScriptFallsBackWithOldOrNoGit(t *testing.T) {
	tmp := setup(t)
	m := filepath.Join(tmp, "m")
	repo(t, m)

	if got := runScript(t, mainCheckoutScript, m, "PATH="+t.TempDir()); got != m {
		t.Errorf("without git: %s, want %s", got, m)
	}

	// Git before 2.31 echoes the flag it doesn't know and exits 0.
	old := t.TempDir()
	stub := "#!/bin/sh\nprintf '%s\\n' --path-format=absolute /x/.git .git /x ''\n"
	if err := os.WriteFile(filepath.Join(old, "git"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := runScript(t, mainCheckoutScript, m, "PATH="+old); got != m {
		t.Errorf("with old git: %s, want %s", got, m)
	}
}
