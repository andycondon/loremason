// Package buildruntest holds a fake of buildrun.Git and the contract it and
// the real adapter both meet. Only tests import it.
package buildruntest

import (
	"fmt"
	"maps"
	"os"
	"slices"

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

	branches  map[string][]commit
	checkouts map[buildrun.Path]*checkout
	commits   int
}

type commit struct {
	hash  buildrun.Commit
	files map[string]string
}

type checkout struct {
	branch string
	files  map[string]string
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
	for _, commits := range f.branches {
		if i := slices.IndexFunc(commits, func(c commit) bool { return c.hash == base }); i >= 0 {
			f.branches[branch] = slices.Clone(commits[:i+1])
			return f.add(worktree, branch)
		}
	}
	return fmt.Errorf("no commit %s", base)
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
	return f.head(c.branch).hash, nil
}

// CurrentBranch returns the branch checked out in dir.
func (f *Fake) CurrentBranch(dir buildrun.Path) (string, error) {
	c, err := f.checkout(dir)
	if err != nil {
		return "", err
	}
	return c.branch, nil
}

// BranchExists reports whether the repository has branch.
func (f *Fake) BranchExists(_ buildrun.Path, branch string) (bool, error) {
	return f.branches[branch] != nil, nil
}

// Discard puts the worktree's files back as its head has them, keeping the
// ignored ones.
func (f *Fake) Discard(worktree buildrun.Path) error {
	c, err := f.checkout(worktree)
	if err != nil {
		return err
	}
	files := maps.Clone(f.head(c.branch).files)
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

// Commit commits every file of a checkout but the ignored ones, and returns
// the commit.
func (f *Fake) Commit(dir buildrun.Path) buildrun.Commit {
	c := f.checkouts[dir]
	files := maps.Clone(c.files)
	maps.DeleteFunc(files, func(name, _ string) bool { return slices.Contains(f.Ignored, name) })
	next := commit{hash: f.newHash(), files: files}
	f.branches[c.branch] = append(f.branches[c.branch], next)
	return next.hash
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
