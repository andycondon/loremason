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

func TestARunStartedAgainKeepsFinishedWork(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA, taskB, taskC)
	f.begin(run, taskA)
	_, err := run.SavePlan(f.ws.Load(), taskA, plan())
	require.NoError(t, err)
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
	}{{"cut off", false}, {"stopped", true}} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, nil)
			run := f.started(taskA)
			f.begin(run, taskA)
			if c.stopped {
				_, err := run.StopTask(f.git, taskA, buildrun.CodeBroken, "", nil)
				require.NoError(t, err)
			}
			f.git.Write(run.Worktree, "left.go", "x")
			f.start()
			_, there := f.git.Read(run.Worktree, "left.go")
			assert.Equal(t, c.stopped, there)
		})
	}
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
