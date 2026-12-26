package buildrun_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/packs/foreman/buildrun"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---- starting ----

func TestStartMakesARunWithItsWorktree(t *testing.T) {
	f := newFixture(t, nil)
	run := f.start()
	id := "prd_aaaaaa-20261122T103000"
	assert.Equal(t, buildrun.RunID(id), run.ID)
	assert.Equal(t, id, run.Branch)
	assert.Equal(t, buildrun.Path(filepath.Join(f.ws.Root, ".worktrees", id)), run.Worktree)
	assert.Equal(t, buildrun.Path(filepath.Join(f.ws.Root, ".loremason", "runs", id)), run.Folder)
	assert.DirExists(t, string(run.Worktree))
	assert.Equal(t, run, f.reload(run))
}

func TestStartRefuses(t *testing.T) {
	f := newFixture(t, map[string]string{"prd/" + prdID + ".md": prdRecord("proposed")})
	_, err := buildrun.Start(f.request(), f.git)
	assert.EqualError(t, err, "prd_aaaaaa is proposed; a build run starts from an accepted PRD")

	f = newFixture(t, nil)
	req := f.request()
	req.PRD = string(taskA)
	_, err = buildrun.Start(req, f.git)
	assert.ErrorContains(t, err, "is a task")
	req = f.request()
	req.Product = "other"
	_, err = buildrun.Start(req, f.git)
	assert.ErrorContains(t, err, "lists no product other")
}

func TestStartRecordsTheBranchCheckedOut(t *testing.T) {
	f := newFixture(t, nil)
	head, err := f.git.Head(buildrun.Path(f.ws.Root))
	require.NoError(t, err)
	run := f.start()
	assert.Equal(t, "main", run.BaseBranch)
	assert.Equal(t, head, run.BaseCommit)
}

// The second start also stands for a run made before BaseBranch was recorded,
// whose run.json has no such field either.
func TestStartWithNoBranchCheckedOut(t *testing.T) {
	f := newFixture(t, nil)
	root := buildrun.Path(f.ws.Root)
	head, err := f.git.Head(root)
	require.NoError(t, err)
	require.NoError(t, f.git.Detach(root, head))

	run := f.start()
	assert.Empty(t, run.BaseBranch)
	assert.Equal(t, head, run.BaseCommit)

	req := f.request()
	req.Now = req.Now.Add(time.Hour)
	again, err := buildrun.Start(req, f.git)
	require.NoError(t, err)
	assert.Equal(t, run.ID, again.ID)
	assert.Empty(t, again.BaseBranch)
}

// refusesToStart checks a new run that names no branch is refused with the
// message, and that nothing was made.
func (f *fixture) refusesToStart(message string) {
	f.t.Helper()
	_, err := buildrun.Start(f.request(), f.git)
	assert.EqualError(f.t, err, message)
	assert.NoDirExists(f.t, filepath.Join(f.ws.Root, ".loremason", "runs"))
	assert.NoDirExists(f.t, filepath.Join(f.ws.Root, ".worktrees"))
	exists, err := f.git.BranchExists(buildrun.Path(f.ws.Root), "prd_aaaaaa-20261122T103000")
	require.NoError(f.t, err)
	assert.False(f.t, exists)
}

func TestStartRefusesAFolderOffTheDefaultBranch(t *testing.T) {
	t.Run("on another branch", func(t *testing.T) {
		f := newFixture(t, nil)
		root := buildrun.Path(f.ws.Root)
		f.git.SetDefaultBranch(root, "main")
		f.git.Switch(root, "release")
		f.refusesToStart("the product's folder has branch release checked out; the default branch is main")
	})
	t.Run("with no branch checked out", func(t *testing.T) {
		f := newFixture(t, nil)
		root := buildrun.Path(f.ws.Root)
		f.git.SetDefaultBranch(root, "main")
		head, err := f.git.Head(root) // the default branch's own commit
		require.NoError(t, err)
		require.NoError(t, f.git.Detach(root, head))
		f.refusesToStart("the product's folder has no branch checked out; the default branch is main")
	})
}

func TestStartOnTheDefaultBranch(t *testing.T) {
	f := newFixture(t, nil)
	root := buildrun.Path(f.ws.Root)
	f.git.SetDefaultBranch(root, "main")
	head, err := f.git.Head(root)
	require.NoError(t, err)
	run := f.start()
	assert.Equal(t, "main", run.BaseBranch)
	assert.Equal(t, head, run.BaseCommit)
}

func TestStartWhenGitKnowsNoDefaultBranch(t *testing.T) {
	f := newFixture(t, nil)
	latest := f.onTwoBranches()
	f.git.Switch(buildrun.Path(f.ws.Root), "release")
	run := f.start()
	assert.Equal(t, "release", run.BaseBranch)
	assert.Equal(t, latest, run.BaseCommit)
}

// onTwoBranches leaves the product's folder on main, with a branch "release"
// that has a commit main hasn't, and returns that commit.
func (f *fixture) onTwoBranches() buildrun.Commit {
	root := buildrun.Path(f.ws.Root)
	f.git.Switch(root, "release")
	latest := f.git.Commit(root, "on release")
	f.git.Switch(root, "main")
	return latest
}

func TestStartFromANamedBranch(t *testing.T) {
	for _, checkedOut := range []string{"main", "release"} {
		t.Run("with "+checkedOut+" checked out", func(t *testing.T) {
			f := newFixture(t, nil)
			root := buildrun.Path(f.ws.Root)
			latest := f.onTwoBranches()
			f.git.Switch(root, checkedOut)
			req := f.request()
			req.FromBranch = "release"
			run, err := buildrun.Start(req, f.git)
			require.NoError(t, err)

			assert.Equal(t, latest, run.BaseCommit)
			assert.Equal(t, "release", run.BaseBranch)
			head, err := f.git.Head(run.Worktree)
			require.NoError(t, err)
			assert.Equal(t, latest, head)
			branch, err := f.git.CurrentBranch(run.Worktree)
			require.NoError(t, err)
			assert.Equal(t, run.Branch, branch)
			assert.Equal(t, string(run.ID), run.Branch)
			branch, err = f.git.CurrentBranch(root)
			require.NoError(t, err)
			assert.Equal(t, checkedOut, branch)
		})
	}
}

func TestStartFromANamedBranchOffTheDefault(t *testing.T) {
	f := newFixture(t, nil)
	root := buildrun.Path(f.ws.Root)
	latest := f.onTwoBranches()
	f.git.SetDefaultBranch(root, "main")
	f.git.Switch(root, "release")
	req := f.request()
	req.FromBranch = "release"
	run, err := buildrun.Start(req, f.git)
	require.NoError(t, err)
	assert.Equal(t, "release", run.BaseBranch)
	assert.Equal(t, latest, run.BaseCommit)
}

func TestStartRefusesABranchTheRepositoryDoesntHave(t *testing.T) {
	f := newFixture(t, nil)
	req := f.request()
	req.FromBranch = "nowhere"
	_, err := buildrun.Start(req, f.git)
	assert.ErrorContains(t, err, "no branch nowhere")
	assert.NoDirExists(t, filepath.Join(f.ws.Root, ".loremason", "runs"))
	assert.NoDirExists(t, filepath.Join(f.ws.Root, ".worktrees"))
	exists, err := f.git.BranchExists(buildrun.Path(f.ws.Root), "prd_aaaaaa-20261122T103000")
	require.NoError(t, err)
	assert.False(t, exists)
}

func TestARunTakenUpKeepsItsBaseWhenABranchIsNamed(t *testing.T) {
	f := newFixture(t, nil)
	run := f.start()
	latest := f.onTwoBranches()
	require.NotEqual(t, latest, run.BaseCommit)
	for _, name := range []string{"release", "nowhere"} {
		req := f.request()
		req.Now = req.Now.Add(time.Hour)
		req.FromBranch = name
		again, err := buildrun.Start(req, f.git)
		require.NoError(t, err, name)
		assert.Equal(t, run.ID, again.ID, name)
		assert.Equal(t, run.BaseCommit, again.BaseCommit, name)
	}
}

func TestARunIsTakenUpOffTheDefaultBranch(t *testing.T) {
	f := newFixture(t, nil)
	root := buildrun.Path(f.ws.Root)
	f.git.SetDefaultBranch(root, "main")
	run := f.start()
	f.git.Switch(root, "release")
	req := f.request()
	req.Now = req.Now.Add(time.Hour)
	again, err := buildrun.Start(req, f.git)
	require.NoError(t, err)
	assert.Equal(t, run.ID, again.ID)
}

func TestARunStartedAgainKeepsFinishedWork(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA, taskB, taskC)
	f.begin(run, taskA)
	_, err := run.SavePlan(f.ws.Load(), taskA, plan())
	require.NoError(t, err)
	f.beginBuild(run, taskA)
	finished := task(t, run, taskA)
	require.NoError(t, finished.RecordBrief(passed("b1")))
	require.NoError(t, finished.RecordBrief(passed("b2")))
	head, err := f.git.Head(run.Worktree)
	require.NoError(t, err)
	require.NoError(t, finished.RecordSuite(buildrun.SuiteResult{Commit: head, Passed: true}))
	_, err = run.SaveReview(taskA, buildrun.CodeReview{})
	require.NoError(t, err)
	_, err = run.FinishTask(f.git, taskA, []buildrun.OpenItem{{From: buildrun.FromCodeReview, Severity: buildrun.Low, Text: "naming"}})
	require.NoError(t, err)

	f.begin(run, taskC)
	_, err = run.SavePlan(f.ws.Load(), taskC, plan())
	require.NoError(t, err)
	f.beginBuild(run, taskC)
	half := task(t, run, taskC)
	require.NoError(t, half.RecordBrief(passed("b1")))
	require.NoError(t, buildrun.Store{Folder: string(run.Folder)}.SaveTask(half))

	req := f.request()
	req.Now = req.Now.Add(time.Hour)
	again, err := buildrun.Start(req, f.git)
	require.NoError(t, err)
	assert.Equal(t, run.ID, again.ID, "the same run")
	assert.Equal(t, buildrun.Finished, task(t, again, taskA).Status)
	assert.Len(t, task(t, again, taskA).OpenItems, 1)
	kept := task(t, again, taskC)
	assert.Equal(t, buildrun.Building, kept.Status)
	assert.Equal(t, plan(), kept.Plan)
	assert.Equal(t, []buildrun.BriefResult{passed("b1")}, kept.Briefs)
	require.Len(t, kept.Remaining(), 1)
	assert.Equal(t, buildrun.BriefID("b2"), kept.Remaining()[0].ID)
	assert.Equal(t, buildrun.Waiting, task(t, again, taskB).Status)
}

func TestARunThatIsOverOrForAnotherProductIsntTakenUp(t *testing.T) {
	f := newFixture(t, nil)
	run := f.start()
	require.NoError(t, os.WriteFile(filepath.Join(string(run.Folder), "finished.json"), []byte("{}"), 0o644))
	req := f.request()
	req.Now = req.Now.Add(time.Hour)
	again, err := buildrun.Start(req, f.git)
	require.NoError(t, err)
	assert.NotEqual(t, run.ID, again.ID)
}

func TestARunStartedAgainPutsItsWorktreeBack(t *testing.T) {
	f := newFixture(t, nil)
	run := f.start()
	require.NoError(t, os.RemoveAll(string(run.Worktree)))
	again := f.start()
	assert.Equal(t, run.ID, again.ID)
	assert.DirExists(t, string(run.Worktree))
}

func TestARunThatCantBeTakenUp(t *testing.T) {
	cases := []struct {
		name   string
		break_ func(*testing.T, *fixture, *buildrun.Run)
		want   string
	}{
		{"its branch is gone", func(t *testing.T, f *fixture, run *buildrun.Run) {
			require.NoError(t, os.RemoveAll(string(run.Worktree)))
			f.git.DeleteBranch(run.Branch)
		}, "is gone; delete"},
		{"its worktree is on another branch", func(t *testing.T, f *fixture, run *buildrun.Run) {
			f.git.Switch(run.Worktree, "other")
		}, "is on branch other, not the run's branch"},
		{"its records are gone", func(t *testing.T, f *fixture, run *buildrun.Run) {
			run.Workspace = buildrun.Path(t.TempDir())
			require.NoError(t, buildrun.Store{Folder: string(run.Folder)}.SaveRun(run))
		}, "which no longer exists"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, nil)
			run := f.start()
			c.break_(t, f, run)
			_, err := buildrun.Start(f.request(), f.git)
			require.Error(t, err)
			assert.True(t, strings.Contains(err.Error(), c.want), err.Error())
		})
	}
}

// ---- stopping ----

func TestAStoppedTaskLeavesACleanWorktree(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	f.begin(run, taskA)
	f.git.Write(run.Worktree, "done.go", "committed")
	commit := f.git.Commit(run.Worktree, "more")
	f.git.Write(run.Worktree, "done.go", "changed")
	f.git.Write(run.Worktree, "new.go", "new")

	_, err := run.StopTask(f.git, taskA, buildrun.CodeBroken, "it broke", nil)
	require.NoError(t, err)

	head, err := f.git.Head(run.Worktree)
	require.NoError(t, err)
	assert.Equal(t, commit, head, "the commit stays on the branch")
	content, _ := f.git.Read(run.Worktree, "done.go")
	assert.Equal(t, "committed", content)
	_, there := f.git.Read(run.Worktree, "new.go")
	assert.False(t, there)
	assert.Equal(t, buildrun.Stopped, task(t, f.reload(run), taskA).Status)
}

func TestARefusedStopThrowsNothingAway(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	f.git.Write(run.Worktree, "new.go", "new")
	_, err := run.StopTask(f.git, taskA, buildrun.CodeBroken, "", nil)
	assert.ErrorContains(t, err, "is waiting: it can't stop")
	_, there := f.git.Read(run.Worktree, "new.go")
	assert.True(t, there)
}

func TestAStoppedTaskIsTriedAgainFromItsSavedPlan(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	f.begin(run, taskA)
	_, err := run.SavePlan(f.ws.Load(), taskA, plan())
	require.NoError(t, err)
	f.beginBuild(run, taskA)
	_, err = run.StopTask(f.git, taskA, buildrun.StepFailedTwice, "", nil)
	require.NoError(t, err)

	again := task(t, f.start(), taskA)
	assert.Equal(t, buildrun.Building, again.Status)
	assert.Equal(t, plan(), again.Plan)
	assert.Len(t, again.Remaining(), 2)
}

// ---- plans and products ----

func TestAPlanIsCheckedAgainstItsTasksScenarios(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	f.begin(run, taskA)
	p := plan()
	p.Tests = p.Tests[:1]
	_, err := run.SavePlan(f.ws.Load(), taskA, p)
	assert.ErrorContains(t, err, `scenario "Two" has no test`)
	assert.NoFileExists(t, filepath.Join(string(run.Folder), "tasks", string(taskA), "plan.json"))
}

func TestATaskThatNamesNoProductIsBuiltForTheRunsProduct(t *testing.T) {
	f := newFixture(t, nil) // no task record names a product
	run := f.started(taskA)
	f.begin(run, taskA)
	rep, err := f.reload(run).Report(nil)
	require.NoError(t, err)
	assert.Equal(t, buildrun.ProductID("app"), rep.Product)
	assert.Equal(t, buildrun.Path(f.ws.Root), rep.ProductFolder)
	assert.Equal(t, buildrun.Planning, rep.Tasks[0].Status)
}

// ---- the fixes around a task's start and end ----

func TestStartingAgainThrowsAwayOnlyWhatACutOffPassLeft(t *testing.T) {
	for _, c := range []struct {
		name    string
		stopped bool
		planned bool
		kept    bool
	}{{name: "cut off"}, {name: "stopped", stopped: true, kept: true}, {name: "planned", planned: true, kept: true}} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, nil)
			run := f.started(taskA)
			f.begin(run, taskA)
			if c.planned {
				_, err := run.SavePlan(f.ws.Load(), taskA, plan())
				require.NoError(t, err)
			}
			if c.stopped {
				_, err := run.StopTask(f.git, taskA, buildrun.CodeBroken, "", nil)
				require.NoError(t, err)
			}
			f.git.Write(run.Worktree, "left.go", "x")
			f.start()
			_, there := f.git.Read(run.Worktree, "left.go")
			assert.Equal(t, c.kept, there)
		})
	}
}

func TestATaskIsntBuiltWhileAnotherIs(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA, taskC)
	f.begin(run, taskA)
	_, err := run.SavePlan(f.ws.Load(), taskA, plan())
	require.NoError(t, err)
	f.beginBuild(run, taskA)
	f.begin(run, taskC)
	_, err = run.SavePlan(f.ws.Load(), taskC, plan())
	require.NoError(t, err)

	refused := func(blockers buildrun.Blockers, why string) {
		t.Helper()
		_, err := run.BeginBuild(f.git, blockers, taskC)
		assert.EqualError(t, err, "task_cccccc is planned, waiting to be built: it can't begin building: "+why)
		for _, got := range []*buildrun.TaskState{task(t, run, taskC), task(t, f.reload(run), taskC)} {
			assert.Equal(t, buildrun.Planned, got.Status)
			assert.Empty(t, got.BuildCommit)
		}
	}
	refused(nil, "task_aaaaaa is building")
	refused(buildrun.Blockers{taskC: {taskA}}, "it is blocked by task_aaaaaa, which is building")

	ts := task(t, run, taskA)
	require.NoError(t, ts.RecordBrief(passed("b1")))
	require.NoError(t, ts.RecordBrief(passed("b2")))
	refused(nil, "task_aaaaaa is built, in review")

	f.finish(run, taskA, buildrun.CodeReview{})
	f.beginBuild(run, taskC)
	assert.Equal(t, buildrun.Building, task(t, f.reload(run), taskC).Status)
}

func TestBeginningToBuildTwiceKeepsWhereTheTaskBegan(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	f.begin(run, taskA)
	_, err := run.SavePlan(f.ws.Load(), taskA, plan())
	require.NoError(t, err)
	head, err := f.git.Head(run.Worktree)
	require.NoError(t, err)
	f.beginBuild(run, taskA)

	f.git.Write(run.Worktree, "a.go", "x")
	f.git.Commit(run.Worktree, "work")
	f.beginBuild(run, taskA)
	got := task(t, f.reload(run), taskA)
	assert.Equal(t, buildrun.Building, got.Status)
	assert.Equal(t, head, got.BuildCommit)
	rep, err := f.reload(run).Report(nil)
	require.NoError(t, err)
	assert.Equal(t, head, rep.Tasks[0].BuildCommit)
}

func TestATaskIsntBegunWhileItsBlockerIsUnfinished(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA, taskB)
	_, err := run.BeginTask(f.git, run.BlockersOf(f.ws.Load()), taskB)
	assert.EqualError(t, err, "task_bbbbbb is waiting: it can't begin planning: it is blocked by task_aaaaaa, which is waiting")
	assert.Equal(t, buildrun.Waiting, task(t, f.reload(run), taskB).Status)
}

func TestFinishingThrowsAwayUncommittedChanges(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	f.begin(run, taskA)
	_, err := run.SavePlan(f.ws.Load(), taskA, plan())
	require.NoError(t, err)
	f.beginBuild(run, taskA)
	ts := task(t, run, taskA)
	require.NoError(t, ts.RecordBrief(passed("b1")))
	require.NoError(t, ts.RecordBrief(passed("b2")))
	f.git.Write(run.Worktree, "left.go", "x")
	_, err = run.FinishTask(f.git, taskA, nil)
	require.Error(t, err)
	_, there := f.git.Read(run.Worktree, "left.go")
	assert.True(t, there, "a task that may not finish throws nothing away")

	head, err := f.git.Head(run.Worktree)
	require.NoError(t, err)
	_, err = run.SaveReview(taskA, buildrun.CodeReview{})
	require.NoError(t, err)
	require.NoError(t, ts.RecordSuite(buildrun.SuiteResult{Commit: head, Passed: true}))
	_, err = run.FinishTask(f.git, taskA, nil)
	require.NoError(t, err)
	_, there = f.git.Read(run.Worktree, "left.go")
	assert.False(t, there)
}

// ---- additions ----

func TestBeginningATaskAlreadyPlanningChangesNothing(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	f.begin(run, taskA)
	start := task(t, run, taskA).StartCommit
	f.git.Write(run.Worktree, "a", "1")
	f.git.Commit(run.Worktree, "more")
	f.begin(run, taskA)
	assert.Equal(t, start, task(t, f.reload(run), taskA).StartCommit)
}

func TestStartingAgainRemovesTheCheckoutsAKilledCheckLeft(t *testing.T) {
	f := newFixture(t, nil)
	run := f.start()
	head, err := f.git.Head(run.Worktree)
	require.NoError(t, err)
	left := buildrun.Path(string(run.Worktree) + "-check-1")
	require.NoError(t, f.git.AddCheckout(run.ProductFolder, left, head))
	unknown := string(run.Worktree) + "-check-2"
	other := string(run.Worktree) + "0-check-1"
	require.NoError(t, os.MkdirAll(unknown, 0o755))
	require.NoError(t, os.MkdirAll(other, 0o755))
	f.start()
	assert.NoDirExists(t, string(left))
	assert.NoDirExists(t, unknown)
	assert.DirExists(t, other, "another run's")
}

func TestOpenItemsAreChecked(t *testing.T) {
	bad := []buildrun.OpenItem{{From: "rumour", Severity: buildrun.Low, Text: "x"}}
	p := plan()
	p.Open = bad
	assert.ErrorContains(t, stateIn(t, buildrun.Planning).SavePlan(p, scenarios), "`from` is \"rumour\"")
	assert.ErrorContains(t, stateIn(t, buildrun.InReview).SaveReview(buildrun.CodeReview{Open: bad}), "`from` is \"rumour\"")

	f := newFixture(t, nil)
	run := f.started(taskA)
	f.begin(run, taskA)
	_, err := run.StopTask(f.git, taskA, buildrun.CodeBroken, "", bad)
	assert.ErrorContains(t, err, "`from` is")
	assert.Equal(t, buildrun.Planning, task(t, run, taskA).Status)

	left := []buildrun.OpenItem{{From: buildrun.FromSlowTests, Severity: buildrun.High, Text: "slow broke"}}
	_, err = run.StopTask(f.git, taskA, buildrun.CodeBroken, "", left)
	require.NoError(t, err)
	assert.Equal(t, left, task(t, f.reload(run), taskA).OpenItems)
	assert.Empty(t, task(t, f.start(), taskA).OpenItems, "the task is taken up again")
}

// ---- two tasks under way ----

// planned takes a waiting task to planned.
func (f *fixture) planned(run *buildrun.Run, id buildrun.RecordID) {
	f.t.Helper()
	f.begin(run, id)
	_, err := run.SavePlan(f.ws.Load(), id, plan())
	require.NoError(f.t, err)
}

func TestATaskIsPlannedWhileItsBlockerIsBuilt(t *testing.T) {
	for _, inReview := range []bool{false, true} {
		f := newFixture(t, nil)
		run := f.started(taskA, taskB)
		blockers := run.BlockersOf(f.ws.Load())
		f.planned(run, taskA)
		f.beginBuild(run, taskA)
		if inReview {
			require.NoError(t, task(t, run, taskA).RecordBrief(passed("b1")))
			require.NoError(t, task(t, run, taskA).RecordBrief(passed("b2")))
		}

		f.planned(run, taskB)
		assert.Equal(t, buildrun.Planned, task(t, f.reload(run), taskB).Status)
		_, err := run.BeginBuild(f.git, blockers, taskB)
		assert.ErrorContains(t, err, "it is blocked by task_aaaaaa")

		if !inReview {
			require.NoError(t, task(t, run, taskA).RecordBrief(passed("b1")))
			require.NoError(t, task(t, run, taskA).RecordBrief(passed("b2")))
		}
		f.finish(run, taskA, buildrun.CodeReview{})
		f.beginBuild(run, taskB)
	}
}

func TestStoppingATaskPlannedAheadKeepsTheOthersChanges(t *testing.T) {
	for _, planned := range []bool{false, true} {
		f := newFixture(t, nil)
		run := f.started(taskA, taskC)
		f.planned(run, taskA)
		f.beginBuild(run, taskA)
		f.git.Write(run.Worktree, "done.go", "committed")
		f.git.Commit(run.Worktree, "work")
		if planned {
			f.planned(run, taskC)
		} else {
			f.begin(run, taskC)
		}
		f.git.Write(run.Worktree, "done.go", "changed")
		f.git.Write(run.Worktree, "new.go", "new")

		_, err := run.StopTask(f.git, taskC, buildrun.CodeBroken, "", nil)
		require.NoError(t, err)

		content, _ := f.git.Read(run.Worktree, "done.go")
		assert.Equal(t, "changed", content)
		_, there := f.git.Read(run.Worktree, "new.go")
		assert.True(t, there)
		assert.Equal(t, buildrun.Building, task(t, f.reload(run), taskA).Status)
	}
}

func TestStoppingTheTaskBeingBuiltClearsItsChanges(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA, taskB)
	f.planned(run, taskA)
	f.beginBuild(run, taskA)
	f.begin(run, taskB)
	f.git.Write(run.Worktree, "new.go", "new")

	_, err := run.StopTask(f.git, taskA, buildrun.CodeBroken, "", nil)
	require.NoError(t, err)

	_, there := f.git.Read(run.Worktree, "new.go")
	assert.False(t, there)
	assert.Equal(t, buildrun.Planning, task(t, f.reload(run), taskB).Status)
}

func TestStoppingOneOfTwoPartBuiltTasksLeavesACleanWorktree(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA, taskC)
	for _, id := range []buildrun.RecordID{taskA, taskC} {
		f.planned(run, id)
		f.beginBuild(run, id)
		_, err := run.StopTask(f.git, id, buildrun.StepFailedTwice, "", nil)
		require.NoError(t, err)
	}
	again := f.start()
	require.Equal(t, buildrun.Building, task(t, again, taskA).Status)
	require.Equal(t, buildrun.Building, task(t, again, taskC).Status)
	f.git.Write(again.Worktree, "done.go", "committed")
	f.git.Commit(again.Worktree, "work")
	f.git.Write(again.Worktree, "done.go", "changed")
	f.git.Write(again.Worktree, "new.go", "new")

	_, err := again.StopTask(f.git, taskA, buildrun.CodeBroken, "", nil)
	require.NoError(t, err)

	content, _ := f.git.Read(again.Worktree, "done.go")
	assert.Equal(t, "committed", content)
	_, there := f.git.Read(again.Worktree, "new.go")
	assert.False(t, there)
	assert.Equal(t, buildrun.Building, task(t, f.reload(again), taskC).Status)
}

func TestAWaitingPlanIsKeptWhenTheRunIsStartedAgain(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA, taskB)
	f.planned(run, taskA)
	f.beginBuild(run, taskA)
	f.planned(run, taskB)
	_, err := run.StopTask(f.git, taskA, buildrun.StepFailedTwice, "", nil)
	require.NoError(t, err)

	again := f.start()
	require.NoError(t, task(t, again, taskA).RecordBrief(passed("b1")))
	require.NoError(t, task(t, again, taskA).RecordBrief(passed("b2")))
	f.finish(again, taskA, buildrun.CodeReview{})

	rep, err := again.Report(again.BlockersOf(f.ws.Load()))
	require.NoError(t, err)
	assert.Equal(t, taskB, rep.Next)
	assert.Equal(t, buildrun.Planned, task(t, again, taskB).Status)
	assert.Equal(t, plan(), task(t, again, taskB).Plan)
	f.beginBuild(again, taskB)
}

// ---- a plan whose files have changed ----

// commit writes the files in the run's worktree and commits them.
func (f *fixture) commit(run *buildrun.Run, files ...string) buildrun.Commit {
	f.t.Helper()
	for _, name := range files {
		f.git.Write(run.Worktree, name, f.t.Name()+name+string(f.head(run)))
	}
	return f.git.Commit(run.Worktree, "work")
}

func (f *fixture) head(run *buildrun.Run) buildrun.Commit {
	f.t.Helper()
	head, err := f.git.Head(run.Worktree)
	require.NoError(f.t, err)
	return head
}

// tryBuild asks to begin building, and returns the task as it was saved.
func (f *fixture) tryBuild(run *buildrun.Run, id buildrun.RecordID) *buildrun.TaskState {
	f.t.Helper()
	_, err := run.BeginBuild(f.git, run.BlockersOf(f.ws.Load()), id)
	require.NoError(f.t, err)
	return task(f.t, f.reload(run), id)
}

func TestAPlanWhoseFilesChangedWaitsForItsCheck(t *testing.T) {
	cases := []struct {
		name string
		read []string // what b1 reads
		file string
	}{
		{name: "as one to change", file: "a.go"},
		{name: "only as one to read", read: []string{"c.go: Run"}, file: "c.go"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, nil)
			run := f.started(taskA)
			f.begin(run, taskA)
			p := plan()
			p.Briefs[0].ReadFirst = c.read
			_, err := run.SavePlan(f.ws.Load(), taskA, p)
			require.NoError(t, err)
			from := f.head(run)
			to := f.commit(run, c.file)

			got := f.tryBuild(run, taskA)
			assert.Equal(t, buildrun.Planned, got.Status)
			assert.Empty(t, got.BuildCommit)
			assert.Equal(t, &buildrun.PlanCheck{From: from, To: to, Files: []buildrun.Path{buildrun.Path(c.file)}}, got.Check)
			assert.Equal(t, buildrun.Planned, f.tryBuild(run, taskA).Status, "asked again")
			assert.Equal(t, got.Check.Files, got.Report().Changed)

			next := plan()
			next.Briefs[0].Test = "go test ./next"
			_, err = run.SavePlan(f.ws.Load(), taskA, next)
			require.NoError(t, err)
			assert.Empty(t, task(t, run, taskA).Report().Changed)
			f.beginBuild(run, taskA)
			assert.Equal(t, buildrun.Command("go test ./next"), task(t, f.reload(run), taskA).Plan.Briefs[0].Test)
		})
	}
}

func TestAChangeMadeWhileThePlanWasWrittenCounts(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA, taskB)
	f.planned(run, taskA)
	f.beginBuild(run, taskA)
	f.git.Write(run.Worktree, "a.go", "not committed yet")
	f.begin(run, taskB)
	f.git.Commit(run.Worktree, "work")
	require.NoError(t, task(t, run, taskA).RecordBrief(passed("b1")))
	require.NoError(t, task(t, run, taskA).RecordBrief(passed("b2")))
	f.finish(run, taskA, buildrun.CodeReview{})
	_, err := run.SavePlan(f.ws.Load(), taskB, plan())
	require.NoError(t, err)

	got := f.tryBuild(run, taskB)
	assert.Equal(t, buildrun.Planned, got.Status)
	assert.Equal(t, []buildrun.Path{"a.go"}, got.Check.Files)
}

func TestAPlanWhoseFilesStandIsBuiltAsSaved(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	f.planned(run, taskA)
	f.commit(run, "other.go", "x/a.go")
	f.git.Write(run.Worktree, "a.go", "not committed")
	f.beginBuild(run, taskA)
	assert.Nil(t, task(t, f.reload(run), taskA).Check)
}

func TestAPlanKeptOverARestartIsChecked(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA, taskB)
	f.planned(run, taskA)
	f.beginBuild(run, taskA)
	f.planned(run, taskB)
	_, err := run.StopTask(f.git, taskA, buildrun.CodeBroken, "", nil)
	require.NoError(t, err)

	again := f.start()
	require.Equal(t, run.ID, again.ID)
	f.commit(again, "b.go")
	require.NoError(t, task(t, again, taskA).RecordBrief(passed("b1")))
	require.NoError(t, task(t, again, taskA).RecordBrief(passed("b2")))
	f.finish(again, taskA, buildrun.CodeReview{})

	got := f.tryBuild(again, taskB)
	assert.Equal(t, buildrun.Planned, got.Status)
	assert.Equal(t, []buildrun.Path{"b.go"}, got.Check.Files)
}

func TestATaskStoppedWhilePlanningCountsChangesFromItsNewStart(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	f.begin(run, taskA)
	_, err := run.StopTask(f.git, taskA, buildrun.CodeBroken, "", nil)
	require.NoError(t, err)
	again := f.start()
	head := f.commit(again, "a.go")
	f.planned(again, taskA)
	assert.Equal(t, head, task(t, again, taskA).StartCommit)
	f.beginBuild(again, taskA)
}

func TestAPartBuiltTaskIsntChecked(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	f.planned(run, taskA)
	f.beginBuild(run, taskA)
	f.commit(run, "a.go")
	f.beginBuild(run, taskA)
	again := f.start()
	f.beginBuild(again, taskA)
	assert.Nil(t, task(t, again, taskA).Check)
}

func TestASecondChangeIsCheckedFromTheLastCheck(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	f.planned(run, taskA)
	first := f.commit(run, "a.go")
	f.tryBuild(run, taskA)
	_, err := run.SavePlan(f.ws.Load(), taskA, plan())
	require.NoError(t, err)
	second := f.commit(run, "b.go")

	got := f.tryBuild(run, taskA)
	assert.Equal(t, buildrun.Planned, got.Status)
	assert.Equal(t, &buildrun.PlanCheck{From: first, To: second, Files: []buildrun.Path{"b.go"}}, got.Check)
}

func TestAPlanOfAProductBelowTheRootIsChecked(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	f.git.Within = "app/"
	f.planned(run, taskA)
	f.commit(run, "a.go", "other/b.go")
	f.commit(run, "app/b.go")

	got := f.tryBuild(run, taskA)
	assert.Equal(t, []buildrun.Path{"b.go"}, got.Check.Files)
}
