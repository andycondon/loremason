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

	// Prefix returns where dir is inside its work tree, "" at the top.
	Prefix(dir Path) (Path, error)
	// Log lists the commits of dir's head that since doesn't hold, the oldest
	// first.
	Log(dir Path, since Commit) ([]LogEntry, error)
	// AddCheckout adds a worktree of the repository holding repo at dir, an
	// empty folder or none, with commit checked out on no branch.
	AddCheckout(repo, dir Path, commit Commit) error
	// RemoveCheckout removes a checkout and its folder, whatever it holds.
	RemoveCheckout(repo, dir Path) error
	// Detach makes the checkout at dir hold commit and nothing else but
	// ignored files, on no branch.
	Detach(dir Path, commit Commit) error
	// Changed lists the files of the worktree at dir that differ from its
	// head, new ones included and ignored ones not, from the worktree's top.
	Changed(dir Path) ([]Path, error)
	// Files lists the tracked files under dir, from dir.
	Files(dir Path) ([]Path, error)
	// CommitFiles commits to the branch of the worktree at worktree each of
	// files as it is in the checkout at from, a file that isn't there as
	// removed, with message. Files are from the top. A file the worktree had
	// no uncommitted change to becomes what was committed, and every other
	// uncommitted change there stays as it is. It returns "" when the files
	// hold nothing to commit.
	CommitFiles(worktree, from Path, files []Path, message string) (Commit, error)
}

// LogEntry is a commit and its message.
type LogEntry struct {
	Commit  Commit
	Message string
}
