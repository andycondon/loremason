// Package buildruntest holds a fake of buildrun.Git and the contract it and
// the real adapter both meet. Only tests import it.
package buildruntest

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/andycondon/loremason/packs/foreman/buildrun"
)

// Fake is one repository, held in memory, but for its worktrees' folders,
// which it makes on disk so that whether one is there can be seen. Make it
// with NewFake.
type Fake struct {
	// Root is the repository's main checkout.
	Root buildrun.Path
	// Ignored names the files git ignores.
	Ignored []string
	// Within is where the product's folder is inside the repository, as
	// Prefix returns it.
	Within buildrun.Path

	defaultBranch string // "" until SetDefaultBranch

	branches  map[string][]commit
	checkouts map[buildrun.Path]*checkout
	commits   int
}

type commit struct {
	hash    buildrun.Commit
	message string
	files   map[string]string
}

type checkout struct {
	branch   string          // "" when detached
	detached buildrun.Commit // what a detached checkout has checked out
	files    map[string]string
}

var _ buildrun.Git = (*Fake)(nil)

// NewFake is a repository at root with one commit, on main.
func NewFake(root buildrun.Path) *Fake {
	f := &Fake{Root: root, branches: map[string][]commit{}, checkouts: map[buildrun.Path]*checkout{}}
	f.branches["main"] = []commit{{hash: f.newHash(), files: map[string]string{}}}
	f.checkouts[root] = &checkout{branch: "main", files: map[string]string{}}
	return f
}

func (f *Fake) newHash() buildrun.Commit {
	f.commits++
	return buildrun.Commit(fmt.Sprintf("%040d", f.commits))
}

func (f *Fake) checkout(dir buildrun.Path) (*checkout, error) {
	c := f.checkouts[dir]
	if c == nil {
		return nil, fmt.Errorf("%s isn't a checkout", dir)
	}
	if dir != f.Root {
		if _, err := os.Stat(string(dir)); err != nil {
			return nil, err
		}
	}
	return c, nil
}

func (f *Fake) head(branch string) commit {
	all := f.branches[branch]
	return all[len(all)-1]
}

// at returns the commit a checkout has checked out.
func (f *Fake) at(c *checkout) commit {
	if c.branch != "" {
		return f.head(c.branch)
	}
	found, _ := f.find(c.detached)
	return found[len(found)-1]
}

// find returns the history that ends at a commit.
func (f *Fake) find(hash buildrun.Commit) ([]commit, error) {
	for _, commits := range f.branches {
		if i := slices.IndexFunc(commits, func(c commit) bool { return c.hash == hash }); i >= 0 {
			return commits[:i+1], nil
		}
	}
	return nil, fmt.Errorf("no commit %s", hash)
}

func (f *Fake) add(worktree buildrun.Path, branch string) error {
	if err := os.MkdirAll(string(worktree), 0o755); err != nil {
		return err
	}
	f.checkouts[worktree] = &checkout{branch: branch, files: maps.Clone(f.head(branch).files)}
	return nil
}

// AddWorktree makes branch at base and checks it out at worktree.
func (f *Fake) AddWorktree(_, worktree buildrun.Path, branch string, base buildrun.Commit) error {
	if f.branches[branch] != nil {
		return fmt.Errorf("branch %s already exists", branch)
	}
	history, err := f.find(base)
	if err != nil {
		return err
	}
	f.branches[branch] = slices.Clone(history)
	return f.add(worktree, branch)
}

// RestoreWorktree checks branch out at worktree again.
func (f *Fake) RestoreWorktree(_, worktree buildrun.Path, branch string) error {
	if f.branches[branch] == nil {
		return fmt.Errorf("no branch %s", branch)
	}
	return f.add(worktree, branch)
}

// Head returns the commit checked out in dir.
func (f *Fake) Head(dir buildrun.Path) (buildrun.Commit, error) {
	c, err := f.checkout(dir)
	if err != nil {
		return "", err
	}
	return f.at(c).hash, nil
}

// CurrentBranch returns the branch checked out in dir.
func (f *Fake) CurrentBranch(dir buildrun.Path) (string, error) {
	c, err := f.checkout(dir)
	if err != nil {
		return "", err
	}
	return c.branch, nil
}

// DefaultBranch returns the branch SetDefaultBranch recorded, or "".
func (f *Fake) DefaultBranch(buildrun.Path) (string, error) {
	return f.defaultBranch, nil
}

// SetDefaultBranch records branch as the remote's default.
func (f *Fake) SetDefaultBranch(_ buildrun.Path, branch string) {
	f.defaultBranch = branch
}

// BranchExists reports whether the repository has branch.
func (f *Fake) BranchExists(_ buildrun.Path, branch string) (bool, error) {
	return f.branches[branch] != nil, nil
}

// BranchHead returns the latest commit of branch, or "".
func (f *Fake) BranchHead(_ buildrun.Path, branch string) (buildrun.Commit, error) {
	if f.branches[branch] == nil {
		return "", nil
	}
	return f.head(branch).hash, nil
}

// Discard puts the worktree's files back as its head has them, keeping the
// ignored ones.
func (f *Fake) Discard(worktree buildrun.Path) error {
	c, err := f.checkout(worktree)
	if err != nil {
		return err
	}
	files := maps.Clone(f.at(c).files)
	for name, content := range c.files {
		if slices.Contains(f.Ignored, name) {
			files[name] = content
		}
	}
	c.files = files
	return nil
}

// Write writes a file in a checkout, without committing it.
func (f *Fake) Write(dir buildrun.Path, name, content string) {
	f.checkouts[dir].files[name] = content
}

// Read returns a file of a checkout, and whether it is there.
func (f *Fake) Read(dir buildrun.Path, name string) (string, bool) {
	content, ok := f.checkouts[dir].files[name]
	return content, ok
}

// Commit commits every file of a checkout but the ignored ones, with message,
// and returns the commit.
func (f *Fake) Commit(dir buildrun.Path, message string) buildrun.Commit {
	c := f.checkouts[dir]
	files := maps.Clone(c.files)
	maps.DeleteFunc(files, func(name, _ string) bool { return slices.Contains(f.Ignored, name) })
	next := commit{hash: f.newHash(), message: message, files: files}
	f.branches[c.branch] = append(f.branches[c.branch], next)
	return next.hash
}

// Remove removes a file of a checkout, without committing it.
func (f *Fake) Remove(dir buildrun.Path, name string) {
	delete(f.checkouts[dir].files, name)
}

// Switch checks another branch out in a checkout, making it when there is
// none, and keeps the files.
func (f *Fake) Switch(dir buildrun.Path, branch string) {
	c := f.checkouts[dir]
	if f.branches[branch] == nil {
		f.branches[branch] = slices.Clone(f.branches[c.branch])
	}
	c.branch = branch
}

// DeleteBranch removes a branch.
func (f *Fake) DeleteBranch(branch string) { delete(f.branches, branch) }

// Checkouts lists the folders that have a checkout.
func (f *Fake) Checkouts() []buildrun.Path { return slices.Sorted(maps.Keys(f.checkouts)) }

// Prefix returns Within.
func (f *Fake) Prefix(buildrun.Path) (buildrun.Path, error) { return f.Within, nil }

// Log lists the commits of dir's head after since.
func (f *Fake) Log(dir buildrun.Path, since buildrun.Commit) ([]buildrun.LogEntry, error) {
	c, err := f.checkout(dir)
	if err != nil {
		return nil, err
	}
	history, err := f.find(f.at(c).hash)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(history, func(c commit) bool { return c.hash == since })
	if i < 0 {
		return nil, fmt.Errorf("no commit %s", since)
	}
	var log []buildrun.LogEntry
	for _, c := range history[i+1:] {
		log = append(log, buildrun.LogEntry{Commit: c.hash, Message: c.message})
	}
	return log, nil
}

// ChangedSince lists the files that differ between since and the commit dir
// has checked out.
func (f *Fake) ChangedSince(dir buildrun.Path, since buildrun.Commit) ([]buildrun.Path, error) {
	c, err := f.checkout(dir)
	if err != nil {
		return nil, err
	}
	history, err := f.find(since)
	if err != nil {
		return nil, err
	}
	was, now := history[len(history)-1].files, f.at(c).files
	var changed []buildrun.Path
	for name, content := range now {
		if before, ok := was[name]; !ok || before != content {
			changed = append(changed, buildrun.Path(name))
		}
	}
	for name := range was {
		if _, ok := now[name]; !ok {
			changed = append(changed, buildrun.Path(name))
		}
	}
	slices.Sort(changed)
	return changed, nil
}

// AddCheckout checks commit out at dir on no branch.
func (f *Fake) AddCheckout(_, dir buildrun.Path, commit buildrun.Commit) error {
	if err := os.MkdirAll(string(dir), 0o755); err != nil {
		return err
	}
	history, err := f.find(commit)
	if err != nil {
		return err
	}
	f.checkouts[dir] = &checkout{detached: commit, files: maps.Clone(history[len(history)-1].files)}
	return nil
}

// RemoveCheckout forgets the checkout and removes its folder.
func (f *Fake) RemoveCheckout(_, dir buildrun.Path) error {
	delete(f.checkouts, dir)
	return os.RemoveAll(string(dir))
}

// Detach checks commit out in the checkout and drops everything else but the
// ignored files.
func (f *Fake) Detach(dir buildrun.Path, commit buildrun.Commit) error {
	c, err := f.checkout(dir)
	if err != nil {
		return err
	}
	if _, err := f.find(commit); err != nil {
		return err
	}
	c.branch, c.detached = "", commit
	return f.Discard(dir)
}

// Changed lists the files that differ from the checkout's head.
func (f *Fake) Changed(dir buildrun.Path) ([]buildrun.Path, error) {
	c, err := f.checkout(dir)
	if err != nil {
		return nil, err
	}
	head := f.at(c).files
	var changed []buildrun.Path
	for _, name := range slices.Sorted(maps.Keys(c.files)) {
		if was, ok := head[name]; (!ok && !slices.Contains(f.Ignored, name)) || (ok && was != c.files[name]) {
			changed = append(changed, buildrun.Path(name))
		}
	}
	for name := range head {
		if _, ok := c.files[name]; !ok {
			changed = append(changed, buildrun.Path(name))
		}
	}
	slices.Sort(changed)
	return changed, nil
}

// Files lists the committed files under dir: a checkout's folder, or Within
// inside it.
func (f *Fake) Files(dir buildrun.Path) ([]buildrun.Path, error) {
	for root, c := range f.checkouts {
		within := ""
		if dir != root {
			if dir != buildrun.Path(filepath.Join(string(root), string(f.Within))) {
				continue
			}
			within = string(f.Within) + "/"
		}
		var files []buildrun.Path
		for _, name := range slices.Sorted(maps.Keys(f.at(c).files)) {
			if rest, ok := strings.CutPrefix(name, within); ok {
				files = append(files, buildrun.Path(rest))
			}
		}
		return files, nil
	}
	return nil, fmt.Errorf("%s isn't a checkout", dir)
}

// CommitFiles commits files, as from has them, to the worktree's branch.
func (f *Fake) CommitFiles(worktree, from buildrun.Path, files []buildrun.Path, message string) (buildrun.Commit, error) {
	w, err := f.checkout(worktree)
	if err != nil {
		return "", err
	}
	src, err := f.checkout(from)
	if err != nil {
		return "", err
	}
	old := f.at(w).files
	next := maps.Clone(old)
	for _, file := range files {
		name := string(file)
		if content, ok := src.files[name]; ok {
			next[name] = content
		} else {
			delete(next, name)
		}
	}
	if maps.Equal(old, next) {
		return "", nil
	}
	for _, file := range files {
		name := string(file)
		was, wasThere := old[name]
		is, isThere := w.files[name]
		if wasThere != isThere || was != is {
			continue // an uncommitted change stays
		}
		if content, ok := next[name]; ok {
			w.files[name] = content
		} else {
			delete(w.files, name)
		}
	}
	made := commit{hash: f.newHash(), message: message, files: next}
	f.branches[w.branch] = append(f.branches[w.branch], made)
	return made.hash, nil
}
