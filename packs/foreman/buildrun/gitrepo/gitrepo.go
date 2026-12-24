// Package gitrepo is buildrun.Git over the git program.
package gitrepo

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/andycondon/loremason/packs/foreman/buildrun"
)

// Repo runs git for a build run.
type Repo struct {
	// Env is the environment git runs with, less what WithoutGitVars leaves
	// out.
	Env []string
}

var _ buildrun.Git = Repo{}

// WithoutGitVars returns env without the variables that would point git at a
// repository other than the folder it is run in: GIT_DIR and its kin, as
// inside a git hook.
func WithoutGitVars(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(v string) bool {
		name, _, _ := strings.Cut(v, "=")
		return slices.Contains([]string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE"}, name)
	})
}

// git runs git in dir and returns its output, trimmed.
func (r Repo) git(dir buildrun.Path, args ...string) (string, error) {
	out, err := r.output(dir, nil, args...)
	return strings.TrimSpace(out), err
}

// output runs git in dir, with vars added to its environment, and returns all
// it printed.
func (r Repo) output(dir buildrun.Path, vars []string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", string(dir), "--literal-pathspecs"}, args...)...)
	cmd.Env = append(WithoutGitVars(r.Env), vars...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s in %s: %w: %s", strings.Join(args, " "), dir, err, strings.TrimSpace(errOut.String()))
	}
	return out.String(), nil
}

// AddWorktree runs git worktree add with a new branch at base.
func (r Repo) AddWorktree(repo, worktree buildrun.Path, branch string, base buildrun.Commit) error {
	_, err := r.git(repo, "worktree", "add", "-q", "-b", branch, string(worktree), string(base))
	return err
}

// RestoreWorktree runs git worktree add on the existing branch, first
// dropping git's note of the worktree that was there.
func (r Repo) RestoreWorktree(repo, worktree buildrun.Path, branch string) error {
	// It fails when git has no such note, as after git worktree remove.
	_, _ = r.git(repo, "worktree", "remove", string(worktree))
	_, err := r.git(repo, "worktree", "add", "-q", string(worktree), branch)
	return err
}

// Head returns the commit checked out in dir.
func (r Repo) Head(dir buildrun.Path) (buildrun.Commit, error) {
	out, err := r.git(dir, "rev-parse", "--verify", "HEAD")
	return buildrun.Commit(out), err
}

// CurrentBranch returns the branch checked out in dir, or "".
func (r Repo) CurrentBranch(dir buildrun.Path) (string, error) {
	return r.git(dir, "branch", "--show-current")
}

// DefaultBranch reads the symbolic ref refs/remotes/<remote>/HEAD.
func (r Repo) DefaultBranch(repo buildrun.Path) (string, error) {
	out, err := r.git(repo, "remote")
	if err != nil {
		return "", err
	}
	remotes := strings.Fields(out)
	var remote string
	switch {
	case len(remotes) == 1:
		remote = remotes[0]
	case slices.Contains(remotes, "origin"):
		remote = "origin"
	default:
		return "", nil
	}
	prefix := "refs/remotes/" + remote + "/"
	ref, err := r.git(repo, "symbolic-ref", "--quiet", prefix+"HEAD")
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	name, ok := strings.CutPrefix(ref, prefix)
	if !ok {
		return "", nil
	}
	return name, nil
}

// BranchExists reports whether the repository has branch.
func (r Repo) BranchExists(repo buildrun.Path, branch string) (bool, error) {
	_, err := r.git(repo, "show-ref", "--verify", "--quiet", "refs/heads/"+branch)
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	return err == nil, err
}

// BranchHead returns the latest commit of branch, or "".
func (r Repo) BranchHead(repo buildrun.Path, branch string) (buildrun.Commit, error) {
	// Asked first, as rev-parse reads run-1~1 as a revision even behind
	// refs/heads/.
	ok, err := r.BranchExists(repo, branch)
	if !ok || err != nil {
		return "", err
	}
	out, err := r.git(repo, "rev-parse", "--verify", "refs/heads/"+branch)
	return buildrun.Commit(out), err
}

// Discard resets the worktree to its head and removes its untracked files,
// keeping ignored ones.
func (r Repo) Discard(worktree buildrun.Path) error {
	if err := r.isTop(worktree); err != nil {
		return err
	}
	if _, err := r.git(worktree, "reset", "-q", "--hard"); err != nil {
		return err
	}
	_, err := r.git(worktree, "clean", "-q", "-fd")
	return err
}

// isTop refuses a folder that isn't the top of a worktree, before something in
// it is thrown away: git would act on the checkout around it.
func (r Repo) isTop(dir buildrun.Path) error {
	top, err := r.git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	if !samePath(top, string(dir)) {
		return fmt.Errorf("%s isn't the top of a worktree, so nothing in it was thrown away", dir)
	}
	return nil
}

func samePath(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}
