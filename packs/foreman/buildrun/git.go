package buildrun

// Git is what a run asks of git. gitrepo asks the real one, and
// buildruntest holds a fake; buildruntest.Contract holds both to the same
// behaviour.
type Git interface {
	// AddWorktree adds a worktree of the repository holding repo at
	// worktree, on a new branch made at base.
	AddWorktree(repo, worktree Path, branch string, base Commit) error
	// RestoreWorktree puts a worktree that was removed back at worktree, on
	// the existing branch.
	RestoreWorktree(repo, worktree Path, branch string) error
	// Head returns the commit checked out in dir.
	Head(dir Path) (Commit, error)
	// CurrentBranch returns the branch checked out in dir, or "" when its
	// head is detached.
	CurrentBranch(dir Path) (string, error)
	// BranchExists reports whether the repository holding repo has branch.
	BranchExists(repo Path, branch string) (bool, error)
	// Discard throws away the uncommitted changes of the worktree at
	// worktree, untracked files included and ignored ones kept. It refuses a
	// folder that isn't the top of a worktree.
	Discard(worktree Path) error
}
