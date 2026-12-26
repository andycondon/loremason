package buildrun_test

import (
	"testing"

	"github.com/andycondon/loremason/packs/foreman/buildrun"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---- finished ----

func TestAFinishedTaskCantBeReopened(t *testing.T) {
	cases := map[string]func(*buildrun.TaskState) error{
		"plan":         func(ts *buildrun.TaskState) error { return ts.BeginPlanning("c2") },
		"save a plan":  func(ts *buildrun.TaskState) error { return ts.SavePlan(plan(), scenarios) },
		"begin":        func(ts *buildrun.TaskState) error { return ts.BeginBuilding("c2") },
		"build":        func(ts *buildrun.TaskState) error { return ts.RecordBrief(passed("b1")) },
		"test":         func(ts *buildrun.TaskState) error { return ts.RecordSuite(buildrun.SuiteResult{}) },
		"review":       func(ts *buildrun.TaskState) error { return ts.SaveReview(buildrun.CodeReview{}) },
		"finish again": func(ts *buildrun.TaskState) error { return ts.Finish("c1") },
		"stop":         func(ts *buildrun.TaskState) error { return ts.Stop(buildrun.CodeBroken, "") },
		"resume":       func(ts *buildrun.TaskState) error { return ts.Resume() },
	}
	for name, ask := range cases {
		t.Run(name, func(t *testing.T) {
			ts := stateIn(t, buildrun.Finished)
			err := ask(ts)
			assert.ErrorContains(t, err, "task_aaaaaa is finished: it can't ")
			assert.Equal(t, buildrun.Finished, ts.Status)
		})
	}
}

// ---- finishing ----

func TestATaskIsntFinishedWhileItsFullSuiteFails(t *testing.T) {
	ts := stateIn(t, buildrun.InReview)
	require.NoError(t, ts.SaveReview(buildrun.CodeReview{}))
	require.NoError(t, ts.RecordSuite(buildrun.SuiteResult{Commit: "c1", Failure: "TestX failed"}))
	err := ts.Finish("c1")
	assert.EqualError(t, err, "task_aaaaaa is built, in review: it can't finish: the last full test suite failed: TestX failed")
	assert.Equal(t, buildrun.InReview, ts.Status)
}

func TestATaskIsntFinishedBeforeItsCodeReview(t *testing.T) {
	ts := stateIn(t, buildrun.InReview)
	require.NoError(t, ts.RecordSuite(buildrun.SuiteResult{Commit: "c1", Passed: true}))
	assert.Equal(t, "built, in review", ts.Report().State)
	assert.ErrorContains(t, ts.Finish("c1"), "its code review isn't saved")

	fix := buildrun.Brief{ID: "f1", Test: "go test ./..."}
	require.NoError(t, ts.SaveReview(buildrun.CodeReview{Findings: 1, Fixes: []buildrun.Brief{fix}}))
	assert.Equal(t, "built, in review", ts.Report().State)
	assert.ErrorContains(t, ts.Finish("c1"), "fixes aren't all built")
	assert.Equal(t, []buildrun.Brief{fix}, ts.Remaining())

	require.NoError(t, ts.RecordBrief(buildrun.BriefResult{Brief: "f1", Tries: 2}))
	assert.NoError(t, ts.Finish("c1"))
	assert.Equal(t, buildrun.Finished, ts.Status)
}

func TestFinishingTakesASuiteThatPassedOnTheHead(t *testing.T) {
	ts := stateIn(t, buildrun.InReview)
	require.NoError(t, ts.SaveReview(buildrun.CodeReview{}))
	assert.ErrorContains(t, ts.Finish("c1"), "the full test suite hasn't run")
	require.NoError(t, ts.RecordSuite(buildrun.SuiteResult{Commit: "c1", Passed: true}))
	assert.ErrorContains(t, ts.Finish("c2"), "passed on c1, and the branch is now at c2")
}

// ---- building ----

func TestATaskGoesToReviewWhenEveryBriefHasAFinalResult(t *testing.T) {
	ts := stateIn(t, buildrun.Building)
	require.NoError(t, ts.RecordBrief(buildrun.BriefResult{Brief: "b1", Tries: 1, Failure: "no"}))
	require.NoError(t, ts.RecordBrief(passed("b2")))
	assert.Equal(t, buildrun.Building, ts.Status, "one failure isn't final")
	require.NoError(t, ts.RecordBrief(buildrun.BriefResult{Brief: "b1", Tries: 2, Failure: "no"}))
	assert.Equal(t, buildrun.InReview, ts.Status)
	assert.ErrorContains(t, ts.RecordBrief(passed("b1")), "record brief b1")
}

func TestABriefsFinalResultIsntReplaced(t *testing.T) {
	ts := stateIn(t, buildrun.Building)
	require.NoError(t, ts.RecordBrief(passed("b1")))
	assert.ErrorContains(t, ts.RecordBrief(buildrun.BriefResult{Brief: "b1", Tries: 1}), "already has its final result")
	assert.ErrorContains(t, ts.RecordBrief(passed("b9")), "no such brief")
}

// ---- stopping and resuming ----

func TestStopRecordsItsReasonAndWhereItStopped(t *testing.T) {
	ts := stateIn(t, buildrun.Building)
	require.NoError(t, ts.Stop(buildrun.PastScope, "too far"))
	assert.Equal(t, &buildrun.Halt{Reason: buildrun.PastScope, During: buildrun.Building, Detail: "too far"}, ts.Stopped)
	assert.ErrorContains(t, ts.Stop(buildrun.PastScope, ""), "task_aaaaaa is stopped: it can't stop")
	assert.ErrorContains(t, stateIn(t, buildrun.Waiting).Stop(buildrun.PastScope, ""), "is waiting: it can't stop")
	assert.ErrorContains(t, stateIn(t, buildrun.Planning).Stop("bored", ""), "isn't a stop reason")

	ts = stateIn(t, buildrun.Planned)
	require.NoError(t, ts.Stop(buildrun.CodeBroken, ""))
	assert.Equal(t, &buildrun.Halt{Reason: buildrun.CodeBroken, During: buildrun.Planned}, ts.Stopped)
}

func TestOnlyAPlannedTaskBeginsBuilding(t *testing.T) {
	for _, status := range []buildrun.Status{buildrun.Waiting, buildrun.Planning, buildrun.Building, buildrun.InReview} {
		ts := stateIn(t, status)
		before := ts.BuildCommit
		assert.ErrorContains(t, ts.BeginBuilding("c2"), "it can't begin building", status)
		assert.Equal(t, status, ts.Status)
		assert.Equal(t, before, ts.BuildCommit)
	}
	ts := stateIn(t, buildrun.Planned)
	require.NoError(t, ts.BeginBuilding("c2"))
	assert.Equal(t, buildrun.Building, ts.Status)
	assert.Equal(t, buildrun.Commit("c2"), ts.BuildCommit)
	assert.Equal(t, buildrun.Commit("c0"), ts.StartCommit)
}

func TestAPlanThatNeedsACheckIsSavedAgain(t *testing.T) {
	files := []buildrun.Path{"a.go"}
	ts := stateIn(t, buildrun.Planned)
	assert.Error(t, ts.SavePlan(plan(), scenarios), "it needs no check")

	require.NoError(t, ts.NeedCheck("c1", files))
	assert.Equal(t, buildrun.Planned, ts.Status)
	assert.Equal(t, &buildrun.PlanCheck{From: "c0", To: "c1", Files: files}, ts.Check)

	next := plan()
	next.Briefs[0].Test = "go test ./next"
	require.NoError(t, ts.SavePlan(next, scenarios))
	assert.Equal(t, buildrun.Planned, ts.Status)
	assert.Equal(t, next, ts.Plan)
	assert.True(t, ts.Check.Done)
	assert.Error(t, ts.SavePlan(plan(), scenarios), "its check is done")

	require.NoError(t, ts.NeedCheck("c2", files))
	assert.Equal(t, buildrun.Commit("c1"), ts.Check.From, "counted from the check that was done")
	require.NoError(t, ts.NeedCheck("c3", files))
	assert.Equal(t, buildrun.Commit("c1"), ts.Check.From, "a check that isn't done counts for nothing")
}

func TestARefusedPlanLeavesItsCheckToDo(t *testing.T) {
	ts := stateIn(t, buildrun.Planned)
	require.NoError(t, ts.NeedCheck("c1", []buildrun.Path{"a.go"}))
	before := ts.Plan
	assert.Error(t, ts.SavePlan(&buildrun.Plan{}, scenarios))
	assert.Same(t, before, ts.Plan)
	assert.False(t, ts.Check.Done)
}

func TestOnlyAPlannedTaskNeedsACheck(t *testing.T) {
	for _, status := range []buildrun.Status{buildrun.Waiting, buildrun.Planning, buildrun.Building, buildrun.InReview} {
		ts := stateIn(t, status)
		assert.Error(t, ts.NeedCheck("c1", nil), status)
		assert.Nil(t, ts.Check, status)
	}
}

func TestBeginningToBuildDropsACheckThatIsntDone(t *testing.T) {
	ts := stateIn(t, buildrun.Planned)
	require.NoError(t, ts.NeedCheck("c1", []buildrun.Path{"a.go"}))
	require.NoError(t, ts.BeginBuilding("c2"))
	assert.Nil(t, ts.Check)

	ts = stateIn(t, buildrun.Planned)
	require.NoError(t, ts.NeedCheck("c1", []buildrun.Path{"a.go"}))
	require.NoError(t, ts.SavePlan(plan(), scenarios))
	require.NoError(t, ts.BeginBuilding("c2"))
	assert.True(t, ts.Check.Done)
}

func TestAResumedPlannedTaskKeepsItsCheck(t *testing.T) {
	ts := stateIn(t, buildrun.Planned)
	require.NoError(t, ts.NeedCheck("c1", []buildrun.Path{"a.go"}))
	require.NoError(t, ts.Stop(buildrun.CodeBroken, ""))
	require.NoError(t, ts.Resume())
	assert.Equal(t, buildrun.Planned, ts.Status)
	assert.Equal(t, &buildrun.PlanCheck{From: "c0", To: "c1", Files: []buildrun.Path{"a.go"}}, ts.Check)
}

func TestATaskResumedWithNoPlanBeginsPlanningAfresh(t *testing.T) {
	ts := stateIn(t, buildrun.Planning)
	require.NoError(t, ts.Resume())
	require.NoError(t, ts.BeginPlanning("c5"))
	assert.Equal(t, buildrun.Commit("c5"), ts.StartCommit)
	assert.Error(t, ts.BeginPlanning("c6"))
}

func TestAPlanIsntSavedBeforePlanningHasBegun(t *testing.T) {
	ts := stateIn(t, buildrun.Planning)
	require.NoError(t, ts.Resume())

	assert.ErrorContains(t, ts.SavePlan(plan(), scenarios), "begin-task")
	assert.Equal(t, buildrun.Planning, ts.Status)
	assert.Nil(t, ts.Plan)

	require.NoError(t, ts.BeginPlanning("c5"))
	require.NoError(t, ts.SavePlan(plan(), scenarios))
	assert.Equal(t, buildrun.Planned, ts.Status)
}

func TestAResumedBuildKeepsWhereItBegan(t *testing.T) {
	ts := stateIn(t, buildrun.Building)
	require.NoError(t, ts.Stop(buildrun.CodeBroken, ""))
	require.NoError(t, ts.Resume())
	assert.Equal(t, buildrun.Commit("c0b"), ts.BuildCommit)
}

func TestResume(t *testing.T) {
	half := func(t *testing.T) *buildrun.TaskState {
		ts := stateIn(t, buildrun.Building)
		require.NoError(t, ts.RecordBrief(passed("b1")))
		require.NoError(t, ts.RecordBrief(buildrun.BriefResult{Brief: "b2", Tries: 1}))
		return ts
	}
	reviewed := func(t *testing.T) *buildrun.TaskState {
		ts := stateIn(t, buildrun.InReview)
		require.NoError(t, ts.SaveReview(buildrun.CodeReview{Findings: 1, Fixes: []buildrun.Brief{{ID: "f1", Test: "t"}}}))
		require.NoError(t, ts.RecordBrief(passed("f1")))
		require.NoError(t, ts.RecordSuite(buildrun.SuiteResult{Passed: true}))
		return ts
	}
	stopped := func(from func(*testing.T) *buildrun.TaskState) func(*testing.T) *buildrun.TaskState {
		return func(t *testing.T) *buildrun.TaskState {
			ts := from(t)
			require.NoError(t, ts.Stop(buildrun.CodeBroken, ""))
			return ts
		}
	}
	planning := func(t *testing.T) *buildrun.TaskState { return stateIn(t, buildrun.Planning) }
	planned := func(t *testing.T) *buildrun.TaskState { return stateIn(t, buildrun.Planned) }
	// the plan was saved and the status wasn't
	cutOff := func(t *testing.T) *buildrun.TaskState {
		ts := stateIn(t, buildrun.Planning)
		ts.Plan = plan()
		return ts
	}
	// b1 failed for good, b2 still to build
	failed := func(t *testing.T) *buildrun.TaskState {
		ts := stateIn(t, buildrun.Building)
		require.NoError(t, ts.RecordBrief(buildrun.BriefResult{Brief: "b1", Tries: 2}))
		return ts
	}
	// every brief final, b1 by failing
	builtWithAFailure := func(t *testing.T) *buildrun.TaskState {
		ts := failed(t)
		require.NoError(t, ts.RecordBrief(passed("b2")))
		return ts
	}
	cases := []struct {
		name      string
		from      func(*testing.T) *buildrun.TaskState
		want      buildrun.Status
		results   []buildrun.BriefResult
		remaining []buildrun.BriefID
		unstarted bool // planned from the start
	}{
		{name: "planning", from: planning, want: buildrun.Planning, unstarted: true},
		{name: "stopped with no plan", from: stopped(planning), want: buildrun.Planning, unstarted: true},
		{name: "planned", from: planned, want: buildrun.Planned, remaining: []buildrun.BriefID{"b1", "b2"}},
		{name: "stopped while planned", from: stopped(planned), want: buildrun.Planned, remaining: []buildrun.BriefID{"b1", "b2"}},
		{name: "planning with a plan", from: cutOff, want: buildrun.Planned, remaining: []buildrun.BriefID{"b1", "b2"}},
		{name: "building", from: half, want: buildrun.Building, results: []buildrun.BriefResult{passed("b1")}, remaining: []buildrun.BriefID{"b2"}},
		{name: "stopped with a saved plan", from: stopped(half), want: buildrun.Building, results: []buildrun.BriefResult{passed("b1")}, remaining: []buildrun.BriefID{"b2"}},
		{name: "building after a final failure", from: failed, want: buildrun.Building, remaining: []buildrun.BriefID{"b1", "b2"}},
		{name: "stopped building after a final failure", from: stopped(failed), want: buildrun.Building, remaining: []buildrun.BriefID{"b1", "b2"}},
		{name: "in review with a failed brief", from: builtWithAFailure, want: buildrun.InReview, results: []buildrun.BriefResult{{Brief: "b1", Tries: 2}, passed("b2")}},
		{name: "stopped in review with a failed brief", from: stopped(builtWithAFailure), want: buildrun.InReview, results: []buildrun.BriefResult{{Brief: "b1", Tries: 2}, passed("b2")}},
		{name: "in review", from: reviewed, want: buildrun.InReview, results: []buildrun.BriefResult{passed("b1"), passed("b2")}},
		{name: "stopped with every brief built", from: stopped(reviewed), want: buildrun.InReview, results: []buildrun.BriefResult{passed("b1"), passed("b2")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ts := c.from(t)
			require.NoError(t, ts.Resume())
			assert.Equal(t, c.want, ts.Status)
			assert.ElementsMatch(t, c.results, ts.Briefs)
			var left []buildrun.BriefID
			for _, b := range ts.Remaining() {
				left = append(left, b.ID)
			}
			assert.Equal(t, c.remaining, left)
			assert.Nil(t, ts.Stopped)
			assert.Nil(t, ts.Review)
			assert.Nil(t, ts.Suite)
			start := buildrun.Commit("c0")
			if c.unstarted {
				start = ""
			}
			assert.Equal(t, start, ts.StartCommit)
		})
	}
	assert.ErrorContains(t, stateIn(t, buildrun.Waiting).Resume(), "is waiting: it can't resume")
}

func TestStatusesInWords(t *testing.T) {
	for status, want := range map[buildrun.Status]string{
		buildrun.Waiting: "waiting", buildrun.Planning: "planning", buildrun.Building: "building",
		buildrun.Planned: "planned, waiting to be built", buildrun.InReview: "built, in review", buildrun.Finished: "finished", buildrun.Stopped: "stopped",
	} {
		assert.Equal(t, want, status.String())
	}
}
