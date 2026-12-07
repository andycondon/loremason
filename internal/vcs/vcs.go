// Package vcs asks git about a workspace's files.
package vcs

import (
	"os/exec"
	"path/filepath"
	"strings"
)

// Commit returns the commit that holds a file exactly as it is now, or ""
// when there isn't one: git isn't there, the file isn't tracked, or it has
// changes not yet committed.
func Commit(root, rel string) string {
	git := func(args ...string) (string, error) {
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).Output()
		return strings.TrimSpace(string(out)), err
	}
	path := filepath.FromSlash(rel)
	if _, err := git("ls-files", "--error-unmatch", "--", path); err != nil {
		return "" // not tracked
	}
	if status, err := git("status", "--porcelain", "--", path); err != nil || status != "" {
		return ""
	}
	head, err := git("rev-parse", "HEAD")
	if err != nil {
		return ""
	}
	return head
}

// MainCheckout returns the folder in the repository's main checkout that
// corresponds to root, from
//
//	git -C root rev-parse --path-format=absolute --absolute-git-dir --git-common-dir --show-prefix
//
// and, only in a linked worktree, git -C root config --bool core.bare:
// In the main checkout (the git dir is the common dir) it is root itself.
// In a linked worktree it is the common dir's parent joined with root's
// prefix inside its worktree, so a workspace in a subfolder maps to the
// same subfolder. ok is false when git isn't there, root isn't in a
// repository, or a linked worktree's common dir isn't a folder named .git
// in a non-bare repository (core.bare), as with a separate git dir, a
// submodule or a bare repository: there is no main checkout to resolve from.
func MainCheckout(root string) (dir string, ok bool) {
	out, err := exec.Command("git", "-C", root, "rev-parse", "--path-format=absolute", "--absolute-git-dir", "--git-common-dir", "--show-prefix").Output()
	if err != nil {
		return "", false
	}
	lines := strings.Split(string(out), "\n")
	if len(lines) < 3 {
		return "", false
	}
	gitDir, commonDir, prefix := lines[0], lines[1], strings.TrimSuffix(lines[2], "/")
	if gitDir == commonDir {
		return root, true
	}
	if filepath.Base(commonDir) != ".git" {
		return "", false
	}
	// A non-zero exit means core.bare is unset, which is not bare.
	if bare, err := exec.Command("git", "-C", root, "config", "--bool", "core.bare").Output(); err == nil && strings.TrimSpace(string(bare)) == "true" {
		return "", false
	}
	return filepath.Join(filepath.Dir(commonDir), filepath.FromSlash(prefix)), true
}
