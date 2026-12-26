package gitrepo

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/andycondon/loremason/packs/foreman/buildrun"
)

// Prefix returns where dir is inside its work tree.
func (r Repo) Prefix(dir buildrun.Path) (buildrun.Path, error) {
	out, err := r.git(dir, "rev-parse", "--show-prefix")
	return buildrun.Path(strings.TrimSuffix(out, "/")), err
}

// Log lists the commits since since, the oldest first.
func (r Repo) Log(dir buildrun.Path, since buildrun.Commit) ([]buildrun.LogEntry, error) {
	out, err := r.output(dir, nil, "log", "--reverse", "-z", "--format=%H%n%B", string(since)+"..HEAD")
	if err != nil {
		return nil, err
	}
	var log []buildrun.LogEntry
	for _, entry := range zeroes(out) {
		hash, message, _ := strings.Cut(entry, "\n")
		log = append(log, buildrun.LogEntry{Commit: buildrun.Commit(hash), Message: message})
	}
	return log, nil
}

// AddCheckout runs git worktree add --detach.
func (r Repo) AddCheckout(repo, dir buildrun.Path, commit buildrun.Commit) error {
	_, err := r.git(repo, "worktree", "add", "-q", "--detach", string(dir), string(commit))
	return err
}

// RemoveCheckout runs git worktree remove --force.
func (r Repo) RemoveCheckout(repo, dir buildrun.Path) error {
	_, err := r.git(repo, "worktree", "remove", "--force", string(dir))
	return errors.Join(err, os.RemoveAll(string(dir)))
}

// Detach checks commit out over whatever the checkout holds, and removes its
// untracked files.
func (r Repo) Detach(dir buildrun.Path, commit buildrun.Commit) error {
	if err := r.isTop(dir); err != nil {
		return err
	}
	if _, err := r.git(dir, "checkout", "-q", "--force", "--detach", string(commit)); err != nil {
		return err
	}
	_, err := r.git(dir, "clean", "-q", "-fd")
	return err
}

// Changed lists what git status shows.
func (r Repo) Changed(dir buildrun.Path) ([]buildrun.Path, error) {
	out, err := r.output(dir, nil, "status", "--porcelain", "-z", "--no-renames", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	var files []buildrun.Path
	for _, entry := range zeroes(out) {
		files = append(files, buildrun.Path(entry[3:])) // after the two status letters and a space
	}
	return files, nil
}

// ChangedSince compares the two trees with diff-tree, which reads none of the
// settings that shape what git diff shows.
func (r Repo) ChangedSince(dir buildrun.Path, since buildrun.Commit) ([]buildrun.Path, error) {
	out, err := r.output(dir, nil, "diff-tree", "-r", "-z", "--name-only", "--no-renames", "--ignore-submodules=none", string(since), "HEAD", "--")
	if err != nil {
		return nil, err
	}
	var files []buildrun.Path
	for _, f := range zeroes(out) {
		files = append(files, buildrun.Path(f))
	}
	return files, nil
}

// Files lists what git ls-files shows under dir.
func (r Repo) Files(dir buildrun.Path) ([]buildrun.Path, error) {
	out, err := r.output(dir, nil, "ls-files", "-z")
	if err != nil {
		return nil, err
	}
	var files []buildrun.Path
	for _, f := range zeroes(out) {
		files = append(files, buildrun.Path(f))
	}
	return files, nil
}

// zeroes splits git's -z output into its entries.
func zeroes(out string) []string {
	return strings.FieldsFunc(out, func(r rune) bool { return r == 0 })
}

// CommitFiles builds the commit on an index of its own, so neither the
// worktree's index nor its files decide what is committed, then brings the
// committed files up to date in the worktree.
func (r Repo) CommitFiles(worktree, from buildrun.Path, files []buildrun.Path, message string) (buildrun.Commit, error) {
	head, err := r.Head(worktree)
	if err != nil {
		return "", err
	}
	// Which files have no uncommitted change, asked before the branch moves.
	var clean []buildrun.Path
	for _, f := range files {
		status, err := r.git(worktree, "status", "--porcelain", "--", string(f))
		if err != nil {
			return "", err
		}
		if status == "" {
			clean = append(clean, f)
		}
	}
	commit, err := r.commitTree(worktree, from, head, files, message)
	if err != nil || commit == "" {
		return "", err
	}
	if _, err := r.git(worktree, "update-ref", "-m", "apply fixers", "HEAD", string(commit), string(head)); err != nil {
		return "", err
	}
	for _, f := range files {
		if _, err := r.git(worktree, "reset", "-q", string(commit), "--", string(f)); err != nil {
			return "", err
		}
	}
	for _, f := range clean {
		if _, err := r.git(worktree, "ls-files", "--error-unmatch", "--", string(f)); err != nil {
			// The commit removed it.
			if err := os.Remove(filepath.Join(string(worktree), filepath.FromSlash(string(f)))); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return "", err
			}
			continue
		}
		if _, err := r.git(worktree, "checkout", "-q", "--", string(f)); err != nil {
			return "", err
		}
	}
	return commit, nil
}

// commitTree makes a commit on head holding files as they are in from, and
// returns "" when that is what head holds. No branch moves.
func (r Repo) commitTree(worktree, from buildrun.Path, head buildrun.Commit, files []buildrun.Path, message string) (buildrun.Commit, error) {
	tmp, err := os.MkdirTemp("", "mason-index-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	index := []string{"GIT_INDEX_FILE=" + filepath.Join(tmp, "index")}
	git := func(args ...string) (string, error) {
		out, err := r.output(worktree, index, args...)
		return strings.TrimSpace(out), err
	}
	if _, err := git("read-tree", string(head)); err != nil {
		return "", err
	}
	for _, f := range files {
		full := filepath.Join(string(from), filepath.FromSlash(string(f)))
		info, err := os.Stat(full)
		if errors.Is(err, fs.ErrNotExist) {
			if _, err := git("update-index", "--force-remove", "--", string(f)); err != nil {
				return "", err
			}
			continue
		}
		if err != nil {
			return "", err
		}
		entry, err := git("ls-files", "-s", "--", string(f))
		if err != nil {
			return "", err
		}
		mode, _, _ := strings.Cut(entry, " ")
		if mode == "" {
			mode = "100644"
			if info.Mode()&0o111 != 0 {
				mode = "100755"
			}
		}
		blob, err := git("hash-object", "-w", "--path="+string(f), full)
		if err != nil {
			return "", err
		}
		if _, err := git("update-index", "--add", "--cacheinfo", mode+","+blob+","+string(f)); err != nil {
			return "", err
		}
	}
	tree, err := git("write-tree")
	if err != nil {
		return "", err
	}
	before, err := git("rev-parse", string(head)+"^{tree}")
	if err != nil || tree == before {
		return "", err
	}
	commit, err := git("commit-tree", tree, "-p", string(head), "-m", message)
	return buildrun.Commit(commit), err
}
