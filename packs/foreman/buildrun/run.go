package buildrun

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/workspace"
)

// runTime is how a run's ID writes the UTC time it was started.
const runTime = "20060102T150405"

// finishedFile marks a run folder whose run is over.
const finishedFile = "finished.json"

// StartRequest is what starting a run takes.
type StartRequest struct {
	PRD     string
	Product ProductID
	// FromBranch is the branch a new run starts from, "" when none is named:
	// it then starts from what is checked out in the product's folder, which
	// must be the default branch when git knows one.
	FromBranch string
	// Workspace is the workspace the run is started from.
	Workspace *workspace.Workspace
	// Types is what its records are read with.
	Types *registry.Registry
	// MainCheckout is the workspace's folder in the repository's main
	// checkout, or the workspace's root where git gives none: the run folder
	// and the worktree go under it.
	MainCheckout string
	Version      Version
	Now          time.Time
}

// OffDefaultBranchError says a new run that names no branch was refused: the
// product's folder isn't on the repository's default branch.
type OffDefaultBranchError struct {
	// CheckedOut is the branch checked out, "" when the head is detached.
	CheckedOut string
	// Default is the default branch.
	Default string
}

// Error says what is checked out and which branch is the default.
func (e *OffDefaultBranchError) Error() string {
	on := "branch " + e.CheckedOut + " checked out"
	if e.CheckedOut == "" {
		on = "no branch checked out"
	}
	return fmt.Sprintf("the product's folder has %s; the default branch is %s", on, e.Default)
}

// Start takes up the latest unfinished run of the PRD and product, or makes
// one when there is none. It refuses a PRD that isn't accepted and a product
// the workspace doesn't list. A run taken up gets its worktree back when the
// folder is missing, and each task it had begun is resumed
// (TaskState.Resume). When one of them was cut off, not stopped, the
// worktree's uncommitted changes are thrown away first. A new run gets a run folder, and a worktree on a new
// branch at the latest commit of FromBranch, or at the product folder's head
// when none is named. It records that commit, and the branch it came from
// when there is one. It refuses, before making anything, a FromBranch the
// product's repository has no branch for, and, when none is named, a product
// folder that isn't on the default branch git knows
// (*OffDefaultBranchError). A run taken up doesn't look at FromBranch or the
// default branch.
func Start(req StartRequest, git Git) (*Run, error) {
	g, _, err := graph.Load(req.Workspace.Root, req.Types, req.Workspace.Config.Allow)
	if err != nil {
		return nil, err
	}
	prd, err := acceptedPRD(g, req.PRD)
	if err != nil {
		return nil, err
	}
	product, ok := req.Workspace.Products(req.MainCheckout)[string(req.Product)]
	if !ok {
		return nil, fmt.Errorf("the workspace lists no product %s under `products` in its config", req.Product)
	}
	runs := filepath.Join(req.MainCheckout, ".loremason", "runs")
	run, err := unfinished(runs, prd, req.Product)
	if err != nil {
		return nil, err
	}
	if run != nil {
		return run, run.takeUp(git)
	}
	return newRun(req, prd, Path(product.Folder), git)
}

// acceptedPRD returns the ID of the accepted PRD that name names.
func acceptedPRD(g *graph.Graph, name string) (RecordID, error) {
	n, err := g.Lookup(name)
	if err != nil {
		return "", err
	}
	if n.Type().Name != "prd" {
		return "", fmt.Errorf("%s is a %s; a build run starts from an accepted PRD", n.ID, n.Type().Name)
	}
	if n.Status() != "accepted" {
		return "", fmt.Errorf("%s is %s; a build run starts from an accepted PRD", n.ID, n.Status())
	}
	return RecordID(n.ID), nil
}

// unfinished returns the latest run under runs, by folder name, that is of
// this PRD and product and isn't over, or nil.
func unfinished(runs string, prd RecordID, product ProductID) (*Run, error) {
	entries, err := os.ReadDir(runs)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range slices.Backward(entries) { // the name ends in the time
		if !strings.HasPrefix(e.Name(), string(prd)+"-") {
			continue
		}
		folder := filepath.Join(runs, e.Name())
		if _, err := os.Stat(filepath.Join(folder, finishedFile)); err == nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(folder, runFile)); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		run, err := Store{Folder: folder}.Load()
		if err != nil {
			return nil, err
		}
		// A run.json with no id is one this code didn't write.
		if run.ID != "" && run.Product == product {
			return run, nil
		}
	}
	return nil, nil
}

func newRun(req StartRequest, prd RecordID, productFolder Path, git Git) (*Run, error) {
	id := RunID(string(prd) + "-" + req.Now.UTC().Format(runTime))
	from, base, err := startingCommit(req.FromBranch, productFolder, git)
	if err != nil {
		return nil, err
	}
	run := &Run{
		ID:            id,
		PRD:           prd,
		Product:       req.Product,
		ProductFolder: productFolder,
		Workspace:     Path(req.Workspace.Root),
		Worktree:      Path(filepath.Join(req.MainCheckout, ".worktrees", string(id))),
		Branch:        string(id),
		BaseCommit:    base,
		BaseBranch:    from,
		Loremason:     req.Version,
		Folder:        Path(filepath.Join(req.MainCheckout, ".loremason", "runs", string(id))),
	}
	if err := git.AddWorktree(productFolder, run.Worktree, run.Branch, base); err != nil {
		return nil, err
	}
	return run, run.store().SaveRun(run)
}

// startingCommit is the branch and commit a new run starts from (see Start).
// The branch is "" when none is named, the head is detached and git knows no
// default branch.
func startingCommit(branch string, productFolder Path, git Git) (string, Commit, error) {
	if branch == "" {
		current, err := git.CurrentBranch(productFolder)
		if err != nil {
			return "", "", err
		}
		def, err := git.DefaultBranch(productFolder)
		if err != nil {
			return "", "", err
		}
		if def != "" && current != def {
			return "", "", &OffDefaultBranchError{CheckedOut: current, Default: def}
		}
		head, err := git.Head(productFolder)
		return current, head, err
	}
	base, err := git.BranchHead(productFolder, branch)
	if err == nil && base == "" {
		err = fmt.Errorf("the product's repository has no branch %s", branch)
	}
	return branch, base, err
}

// takeUp readies a run that was started before: it checks its records and
// worktree are there, putting the worktree back when its folder is missing,
// then resumes its tasks.
func (r *Run) takeUp(git Git) error {
	if _, err := r.records(); err != nil {
		return err
	}
	if err := r.removeCheckouts(git); err != nil {
		return err
	}
	if _, err := os.Stat(string(r.Worktree)); errors.Is(err, fs.ErrNotExist) {
		ok, err := git.BranchExists(r.ProductFolder, r.Branch)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("the run's branch %s is gone; delete %s to start a new run", r.Branch, r.Folder)
		}
		if err := git.RestoreWorktree(r.ProductFolder, r.Worktree, r.Branch); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if err := r.onBranch(git); err != nil {
		return err
	}
	// A person may be working in the worktree after a stop, so only what a
	// cut-off pass left is thrown away.
	if slices.ContainsFunc(r.Tasks, (*TaskState).underWay) {
		if err := git.Discard(r.Worktree); err != nil {
			return err
		}
	}
	for _, t := range r.Tasks {
		if t.Status == Waiting || t.Status == Finished {
			continue
		}
		if err := t.Resume(); err != nil {
			return err
		}
		if err := r.store().SaveTask(t); err != nil {
			return err
		}
	}
	return nil
}

func (r *Run) store() Store { return Store{Folder: string(r.Folder)} }

// onBranch refuses a worktree that isn't on the run's branch.
func (r *Run) onBranch(git Git) error {
	branch, err := git.CurrentBranch(r.Worktree)
	if err != nil {
		return err
	}
	if branch != r.Branch {
		on := "branch " + branch
		if branch == "" {
			on = "a detached head"
		}
		return fmt.Errorf("the run's worktree %s is on %s, not the run's branch %s", r.Worktree, on, r.Branch)
	}
	return nil
}

// head returns the head commit of the run's branch, in its worktree.
func (r *Run) head(git Git) (Commit, error) {
	if err := r.onBranch(git); err != nil {
		return "", err
	}
	return git.Head(r.Worktree)
}

// BeginTask moves a waiting task to planning, from the branch's head, and
// saves it. It refuses while a task of the run that blocks it isn't finished,
// building or in review: a task may be planned while its blocker is built.
// A task already planning is left as it is, so a planner that died can be
// started again, unless it was resumed with no plan: it takes the head.
func (r *Run) BeginTask(git Git, blockers Blockers, id RecordID) (*TaskState, error) {
	t, err := r.Task(id)
	if err != nil {
		return nil, err
	}
	if t.Status == Planning && t.StartCommit != "" {
		return t, nil
	}
	for _, b := range blockers[id] {
		o, err := r.Task(b)
		if err == nil && t.Status == Waiting && o.Status != Finished && !o.beingBuilt() {
			return nil, t.refuse("begin planning", fmt.Sprintf("it is blocked by %s, which is %s", o.Task, o.Status))
		}
	}
	head, err := r.head(git)
	if err != nil {
		return nil, err
	}
	if err := t.BeginPlanning(head); err != nil {
		return nil, err
	}
	return t, r.store().SaveTask(t)
}

// BeginBuild moves a planned task to building, from the branch's head, and
// saves it. It refuses while a task of the run that blocks it isn't finished,
// and while another task of the run is building or in review. When a file the
// plan names has changed since it was last current, the task stays planned,
// with a check for the planner to do (TaskState.NeedCheck), and there is no
// error. A task already building is left as it is, so the step can be run
// twice.
func (r *Run) BeginBuild(git Git, blockers Blockers, id RecordID) (*TaskState, error) {
	t, err := r.Task(id)
	if err != nil {
		return nil, err
	}
	if t.Status == Building {
		return t, nil
	}
	if t.Status == Planned {
		if b := r.unfinishedBlocker(blockers, id); b != nil {
			return nil, t.refuse("begin building", fmt.Sprintf("it is blocked by %s, which is %s", b.Task, b.Status))
		}
		if i := slices.IndexFunc(r.Tasks, (*TaskState).beingBuilt); i >= 0 {
			other := r.Tasks[i]
			return nil, t.refuse("begin building", fmt.Sprintf("%s is %s", other.Task, other.Status))
		}
	}
	head, err := r.head(git)
	if err != nil {
		return nil, err
	}
	if t.Status == Planned {
		changed, err := r.changedInPlan(git, t)
		if err != nil {
			return nil, err
		}
		if len(changed) > 0 {
			if err := t.NeedCheck(head, changed); err != nil {
				return nil, err
			}
			return t, r.store().SaveTask(t)
		}
	}
	if err := t.BeginBuilding(head); err != nil {
		return nil, err
	}
	return t, r.store().SaveTask(t)
}

// changedInPlan lists the files the task's plan names that have changed in the
// run's worktree since the plan was last current, from the product's folder.
func (r *Run) changedInPlan(git Git, t *TaskState) ([]Path, error) {
	changed, err := git.ChangedSince(r.Worktree, t.checkFrom())
	if err != nil {
		return nil, err
	}
	prefix, err := git.Prefix(r.ProductFolder)
	if err != nil {
		return nil, err
	}
	within := string(prefix)
	var named []Path
	for _, f := range changed {
		if within != "" {
			rest, ok := strings.CutPrefix(string(f), within+"/")
			if !ok {
				continue
			}
			f = Path(rest)
		}
		if t.Plan.Names(f) {
			named = append(named, f)
		}
	}
	return named, nil
}

// SavePlan saves a task's reviewed plan in the run folder and moves it to
// planned. It also takes the corrected plan of a planned task whose check is
// due (TaskState.SavePlan). The plan is checked against the scenarios of the task's record,
// read from records.
func (r *Run) SavePlan(records *graph.Graph, id RecordID, p *Plan) (*TaskState, error) {
	t, err := r.Task(id)
	if err != nil {
		return nil, err
	}
	n := records.Node(string(id))
	if n == nil {
		return nil, fmt.Errorf("%s has no record in %s", id, r.Workspace)
	}
	criteria, _ := n.Section("Acceptance criteria")
	if err := t.SavePlan(p, Scenarios(criteria)); err != nil {
		return nil, err
	}
	return t, r.store().SaveTask(t)
}

// SaveReview records a task's code review and saves it.
func (r *Run) SaveReview(id RecordID, review CodeReview) (*TaskState, error) {
	t, err := r.Task(id)
	if err != nil {
		return nil, err
	}
	if err := t.SaveReview(review); err != nil {
		return nil, err
	}
	return t, r.store().SaveTask(t)
}

// FinishTask finishes a task on the branch's head (TaskState.Finish), adding
// the items it leaves open, throws away the worktree's uncommitted changes so
// the next task starts clean, and saves it.
func (r *Run) FinishTask(git Git, id RecordID, open []OpenItem) (*TaskState, error) {
	t, err := r.Task(id)
	if err != nil {
		return nil, err
	}
	if err := checkItems(open); err != nil {
		return nil, err
	}
	// A slow-test failure the code review already left open isn't listed
	// again.
	slow := func(o OpenItem) bool { return o.From == FromSlowTests }
	if t.Review != nil && slices.ContainsFunc(t.Review.Open, slow) {
		open = slices.DeleteFunc(slices.Clone(open), slow)
	}
	head, err := r.head(git)
	if err != nil {
		return nil, err
	}
	if err := t.Finish(head); err != nil {
		return nil, err
	}
	t.OpenItems = append(t.OpenItems, open...)
	if err := git.Discard(r.Worktree); err != nil {
		return nil, err
	}
	return t, r.store().SaveTask(t)
}

// checkItems refuses open items with problems, naming each.
func checkItems(items []OpenItem) error {
	if problems := itemProblems(items); len(problems) > 0 {
		return errors.New("open items:" + list(problems))
	}
	return nil
}

// StopTask stops a task, adding the items it leaves open, and saves it. Its
// commits stay on the run's branch. The worktree's uncommitted changes are
// thrown away when the task was building or in review, whatever the other
// tasks are doing. A task stopped while planning or planned leaves them when
// another task is building or in review, since they are that task's, and
// otherwise throws them away too. They go before the state is saved, so a run
// cut off between the two stops the task again.
func (r *Run) StopTask(git Git, id RecordID, reason StopReason, detail string, open []OpenItem) (*TaskState, error) {
	t, err := r.Task(id)
	if err != nil {
		return nil, err
	}
	if err := checkItems(open); err != nil {
		return nil, err
	}
	if err := r.onBranch(git); err != nil {
		return nil, err
	}
	wasBuilt := t.beingBuilt()
	if err := t.Stop(reason, detail); err != nil {
		return nil, err
	}
	t.OpenItems = append(t.OpenItems, open...)
	if wasBuilt || !slices.ContainsFunc(r.Tasks, (*TaskState).beingBuilt) {
		if err := git.Discard(r.Worktree); err != nil {
			return nil, err
		}
	}
	return t, r.store().SaveTask(t)
}
