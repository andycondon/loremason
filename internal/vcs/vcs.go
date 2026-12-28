// Package vcs asks git about a workspace's files, and about a board's file in
// whichever repository that file is in.
package vcs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// Files returns the files under root that match one of the patterns, git
// pathspecs in which * also matches a slash, and that git tracks, or that are
// new and not ignored. The paths are relative to root, with slashes, sorted,
// each once. A path that is no longer on disk as a regular file is left out.
// No pattern matches no file. Listed also gives the other kinds of path, and
// git's warnings.
func Files(root string, patterns ...string) ([]string, error) {
	paths, _, err := Listed(root, patterns...)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, name := range paths {
		if info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name))); err == nil && info.Mode().IsRegular() {
			files = append(files, name)
		}
	}
	return files, nil
}

// Listed is the listing Files rests on. paths holds every path git names, as
// Files describes, that is on disk, whatever kind of file it is: a symlink is
// in it, a dangling one too, and so is a path whose kind can't be told. A path
// no longer on disk is left out. said is what git wrote on stderr although it
// succeeded, trimmed, or "": git may then have listed less than there is. When
// git fails, the error carries its words.
func Listed(root string, patterns ...string) (paths []string, said string, err error) {
	if len(patterns) == 0 {
		return nil, "", nil // git would list every file
	}
	args := []string{"-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--"}
	cmd := exec.Command("git", append(args, patterns...)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	said = strings.TrimSpace(stderr.String())
	if err != nil {
		return nil, "", fmt.Errorf("git ls-files in %s: %w: %s", root, err, said)
	}
	names := strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 })
	slices.Sort(names)
	for _, name := range slices.Compact(names) { // a conflicted file is listed once per side
		_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name)))
		// ENOTDIR: a folder on the way is now a file.
		if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
			paths = append(paths, name)
		}
	}
	return paths, said, nil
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

// Committed is a file's text as the commit at HEAD holds it, and the commit
// that last changed the file.
type Committed struct {
	Text    []byte
	Hash    string // short
	Date    string // the author's date, YYYY-MM-DD
	Author  string
	Subject string
}

// LastCommitted reads the file at path as last committed, byte for byte, in the
// repository that the file is in. What is staged or only on disk doesn't
// count. It changes nothing in the repository.
func LastCommitted(path string) (Committed, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return Committed{}, errors.New("git isn't installed, or isn't on the PATH")
	}
	dir, name := filepath.Dir(path), filepath.Base(path)
	git := func(args ...string) ([]byte, error) {
		cmd := exec.Command("git", append([]string{"-C", dir, "--literal-pathspecs"}, args...)...)
		// GIT_DIR and the like, which a git hook sets, would have git ask
		// another repository than the file's.
		cmd.Env = slices.DeleteFunc(cmd.Environ(), func(v string) bool {
			key, _, _ := strings.Cut(v, "=")
			switch key {
			case "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_NAMESPACE":
				return true
			}
			return false
		})
		out, err := cmd.Output()
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			err = errors.New(strings.TrimSpace(string(exit.Stderr)))
		}
		return out, err
	}
	if _, err := git("rev-parse", "--git-dir"); err != nil {
		return Committed{}, fmt.Errorf("%s isn't in a git repository: %w", path, err)
	}
	text, err := git("cat-file", "blob", "HEAD:./"+name)
	if err != nil {
		return Committed{}, fmt.Errorf("%s isn't committed: %w", path, err)
	}
	log, err := git("log", "-1", "--no-show-signature", "--date=short", "--format=%h%x00%ad%x00%an%x00%s", "HEAD", "--", name)
	if err != nil {
		return Committed{}, fmt.Errorf("read the commit that last changed %s: %w", path, err)
	}
	fields := strings.Split(strings.TrimSuffix(string(log), "\n"), "\x00")
	if len(fields) != 4 {
		return Committed{}, fmt.Errorf("read the commit that last changed %s: git gave %q", path, log)
	}
	return Committed{Text: text, Hash: fields[0], Date: fields[1], Author: fields[2], Subject: fields[3]}, nil
}
