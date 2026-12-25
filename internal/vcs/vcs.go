// Package vcs asks git about a workspace's files.
package vcs

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Files returns the files under root that match one of the patterns, git
// pathspecs in which * also matches a slash, and that git tracks, or that are
// new and not ignored. The paths are relative to root, with slashes, sorted,
// each once. A path that is no longer on disk as a regular file is left out.
// No pattern matches no file.
func Files(root string, patterns ...string) ([]string, error) {
	if len(patterns) == 0 {
		return nil, nil // git would list every file
	}
	args := []string{"-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--"}
	out, err := exec.Command("git", append(args, patterns...)...).Output()
	if err != nil {
		var said []byte
		if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
			said = exit.Stderr
		}
		return nil, fmt.Errorf("git ls-files in %s: %w: %s", root, err, strings.TrimSpace(string(said)))
	}
	names := strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 })
	slices.Sort(names)
	var files []string
	for _, name := range slices.Compact(names) { // a conflicted file is listed once per side
		if info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name))); err == nil && info.Mode().IsRegular() {
			files = append(files, name)
		}
	}
	return files, nil
}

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
//	git -C root rev-parse --path-format=absolute --absolute-git-dir --git-common-dir --show-toplevel --show-prefix
//
// and, only in a linked worktree, git -C root config --bool core.bare.
// The result is built from git's own paths in both cases, so a workspace
// reached through a symlink resolves the same from the main checkout and
// from a worktree. In the main checkout (the git dir is the common dir) it
// is the top of the work tree joined with root's prefix inside it. In a
// linked worktree it is the common dir's parent joined with that prefix, so
// a workspace in a subfolder maps to the same subfolder. ok is false when
// git isn't there, root isn't in a work tree, or a linked worktree's common
// dir isn't a folder named .git in a non-bare repository (core.bare), as
// with a separate git dir, a submodule or a bare repository: there is no
// main checkout to resolve from. Git older than 2.31 has no --path-format,
// so it gives false too: the paths it prints aren't absolute.
func MainCheckout(root string) (dir string, ok bool) {
	out, err := exec.Command("git", "-C", root, "rev-parse", "--path-format=absolute", "--absolute-git-dir", "--git-common-dir", "--show-toplevel", "--show-prefix").Output()
	if err != nil {
		return "", false
	}
	lines := strings.Split(string(out), "\n")
	if len(lines) < 4 {
		return "", false
	}
	gitDir, commonDir, top := lines[0], lines[1], lines[2]
	prefix := filepath.FromSlash(strings.TrimSuffix(lines[3], "/")) // empty at the top of the work tree
	for _, p := range []string{gitDir, commonDir, top} {
		if !filepath.IsAbs(p) {
			return "", false
		}
	}
	if gitDir == commonDir {
		return filepath.Join(top, prefix), true
	}
	if filepath.Base(commonDir) != ".git" {
		return "", false
	}
	// A non-zero exit means core.bare is unset, which is not bare.
	if bare, err := exec.Command("git", "-C", root, "config", "--bool", "core.bare").Output(); err == nil && strings.TrimSpace(string(bare)) == "true" {
		return "", false
	}
	return filepath.Join(filepath.Dir(commonDir), prefix), true
}
