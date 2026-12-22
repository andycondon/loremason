package buildrun_test

import (
	"testing"

	"github.com/andycondon/loremason/packs/foreman/buildrun"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSaveTasksSavesThemWaitingInBuildOrder(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskB, taskA)
	got := f.reload(run)
	rep, err := got.Report(got.BlockersOf(f.ws.Load()))
	require.NoError(t, err)
	require.Len(t, rep.Tasks, 2)
	assert.Equal(t, taskA, rep.Tasks[0].Task)
	assert.Equal(t, "waiting", rep.Tasks[1].State)
	assert.Equal(t, taskA, rep.Next)
}

func TestSaveTasksKeepsTheStateOfATaskTheRunHas(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	f.begin(run, taskA)
	require.NoError(t, run.SaveTasks(f.ws.Load(), written(string(taskA), string(taskC))))
	got := f.reload(run)
	assert.Equal(t, buildrun.Planning, task(t, got, taskA).Status)
	assert.Equal(t, buildrun.Waiting, task(t, got, taskC).Status)
}

func TestSaveTasksRefuses(t *testing.T) {
	const (
		proposed = buildrun.RecordID("task_dddddd")
		circle1  = buildrun.RecordID("task_eeeeee")
		circle2  = buildrun.RecordID("task_ffffff")
		outside  = buildrun.RecordID("task_gggggg")
		done     = buildrun.RecordID("task_hhhhhh")
		after    = buildrun.RecordID("task_jjjjjj")
	)
	rec := func(id buildrun.RecordID) string { return "task/" + string(id) + ".md" }
	f := newFixture(t, map[string]string{
		rec(proposed): taskRecord(proposed, "proposed"),
		rec(circle1):  taskRecord(circle1, "accepted", "blocked_by: ["+string(circle2)+"]"),
		rec(circle2):  taskRecord(circle2, "accepted", "blocked_by: ["+string(circle1)+"]"),
		rec(outside):  taskRecord(outside, "accepted", "progress: todo"),
		rec(done):     taskRecord(done, "accepted", "progress: done"),
		rec(after):    taskRecord(after, "accepted", "blocked_by: ["+string(outside)+"]"),
	})
	run := f.start()
	for want, names := range map[string][]string{
		"task_dddddd is proposed":               {string(taskA), string(proposed)},
		"circle: task_eeeeee, task_ffffff":      {string(circle1), string(circle2)},
		"task_gggggg, which is outside the run": {string(after)},
		"prd_aaaaaa is a prd, not a task":       {prdID},
		"no record is called `task_zzzzzz`":     {"task_zzzzzz"},
		"no tasks to save":                      {},
	} {
		assert.ErrorContains(t, run.SaveTasks(f.ws.Load(), written(names...)), want)
		assert.Empty(t, run.Tasks)
		assert.Empty(t, f.reload(run).Tasks)
	}

	f.ws.Edit("task/"+string(after)+".md", string(outside), string(done))
	assert.NoError(t, run.SaveTasks(f.ws.Load(), written(string(after))))
}

func TestSaveTasksKeepsTheTestCommands(t *testing.T) {
	f := newFixture(t, nil)
	run := f.start()
	err := run.SaveTasks(f.ws.Load(), buildrun.Written{Tasks: []string{string(taskA)}})
	assert.ErrorContains(t, err, "no `suite`")
	require.NoError(t, run.SaveTasks(f.ws.Load(), buildrun.Written{Tasks: []string{string(taskA)}, Suite: "make test"}))
	got := f.reload(run)
	assert.Equal(t, buildrun.Command("make test"), got.Suite)
	assert.Empty(t, got.SlowTests)
}
