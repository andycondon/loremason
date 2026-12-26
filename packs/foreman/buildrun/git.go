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
	// DefaultBranch returns the local name of the branch that the repository
	// holding repo has recorded as its remote's default, or "" when it has no
	// remote or none is recorded. The remote is the only one, or origin when
	// there are several. Nothing asks the remote.
	DefaultBranch(repo Path) (string, error)
	// BranchExists reports whether the repository holding repo has branch.
	BranchExists(repo Path, branch string) (bool, error)
	// BranchHead returns the latest commit of the local branch of that exact
	// name in the repository holding repo, or "" when it has none: a tag, a
	// commit, a remote's branch or a revision expression is no branch.
	BranchHead(repo Path, branch string) (Commit, error)
	// Discard throws away the uncommitted changes of the worktree at
	// worktree, untracked files included and ignored ones kept. It refuses a
	// folder that isn't the top of a worktree.
	Discard(worktree Path) error

	// Prefix returns where dir is inside its work tree, "" at the top, with no
	// slash at its end.
	Prefix(dir Path) (Path, error)
	// Log lists the commits of dir's head that since doesn't hold, the oldest
	// first.
	Log(dir Path, since Commit) ([]LogEntry, error)
	// ChangedSince lists the files that differ between since and the head of
	// the checkout at dir, from the worktree's top: one added or deleted is
	// listed, and a renamed one under both its names. Uncommitted changes don't
	// count, and the user's git settings don't alter the list.
	ChangedSince(dir Path, since Commit) ([]Path, error)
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
