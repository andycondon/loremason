package buildrun_test

import (
	"testing"

	"github.com/andycondon/loremason/packs/foreman/buildrun"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOrder(t *testing.T) {
	got, err := buildrun.Order([]buildrun.RecordID{taskC, taskB, taskA}, buildrun.Blockers{taskA: {taskC}, taskB: {"task_outside"}})
	require.NoError(t, err)
	assert.Equal(t, []buildrun.RecordID{taskC, taskA, taskB}, got)

	_, err = buildrun.Order([]buildrun.RecordID{taskA, taskB, taskC}, buildrun.Blockers{taskA: {taskB}, taskB: {taskA}})
	assert.EqualError(t, err, "these tasks block each other in a circle: task_aaaaaa, task_bbbbbb")
}

func TestNextAndHeldBack(t *testing.T) {
	state := func(id buildrun.RecordID, s buildrun.Status) *buildrun.TaskState {
		return &buildrun.TaskState{Task: id, Status: s}
	}
	const d = buildrun.RecordID("task_dddddd")
	blockers := buildrun.Blockers{taskB: {taskA}, taskC: {taskB}}
	run := &buildrun.Run{Tasks: []*buildrun.TaskState{state(taskA, buildrun.Waiting), state(taskB, buildrun.Waiting), state(taskC, buildrun.Waiting), state(d, buildrun.Waiting)}}
	next := func() buildrun.RecordID {
		n, err := run.Next(blockers)
		require.NoError(t, err)
		if n == nil {
			return ""
		}
		return n.Task
	}
	assert.Equal(t, taskA, next())

	run.Tasks[0].Status = buildrun.Stopped
	assert.Equal(t, d, next())
	held, err := run.HeldBack(blockers)
	require.NoError(t, err)
	assert.Equal(t, []buildrun.Held{{Task: taskB, By: []buildrun.RecordID{taskA}}, {Task: taskC, By: []buildrun.RecordID{taskA}}}, held)

	run.Tasks[1].Status = buildrun.Planning
	assert.Equal(t, d, next())
	held, err = run.HeldBack(blockers)
	require.NoError(t, err)
	assert.Equal(t, []buildrun.Held{{Task: taskB, By: []buildrun.RecordID{taskA}}, {Task: taskC, By: []buildrun.RecordID{taskA}}}, held)
	run.Tasks[1].Status = buildrun.Waiting

	run.Tasks[0].Status, run.Tasks[3].Status = buildrun.Finished, buildrun.Finished
	assert.Equal(t, taskB, next())
	held, err = run.HeldBack(blockers)
	require.NoError(t, err)
	assert.Empty(t, held)

	run.Tasks[1].Status, run.Tasks[2].Status = buildrun.Finished, buildrun.Finished
	assert.Empty(t, next())
}

func TestAhead(t *testing.T) {
	const d = buildrun.RecordID("task_dddddd")
	type states = []buildrun.Status
	ids := []buildrun.RecordID{taskA, taskB, taskC, d}
	for _, c := range []struct {
		name        string
		states      states
		blockers    buildrun.Blockers
		next, ahead buildrun.RecordID
	}{
		{name: "the first of three being built", states: states{buildrun.Building, buildrun.Waiting, buildrun.Waiting}, next: taskA, ahead: taskB},
		{name: "blocked by the one being built", states: states{buildrun.InReview, buildrun.Waiting}, blockers: buildrun.Blockers{taskB: {taskA}}, next: taskA, ahead: taskB},
		{name: "planning already begun", states: states{buildrun.Building, buildrun.Planning}, next: taskA, ahead: taskB},
		{name: "the second planned", states: states{buildrun.Building, buildrun.Planned, buildrun.Waiting}, next: taskA},
		{name: "the second being built", states: states{buildrun.Finished, buildrun.Building, buildrun.Waiting}, next: taskB, ahead: taskC},
		{name: "a plan waiting on a stopped task", states: states{buildrun.Stopped, buildrun.Planned, buildrun.Building, buildrun.Waiting}, blockers: buildrun.Blockers{taskB: {taskA}}, next: taskC, ahead: d},
		{name: "blocked by a stopped task", states: states{buildrun.Stopped, buildrun.Waiting, buildrun.Building}, blockers: buildrun.Blockers{taskB: {taskA}}, next: taskC},
		{name: "half built after one to plan", states: states{buildrun.Waiting, buildrun.Building, buildrun.Waiting}, next: taskB, ahead: taskA},
		{name: "two half built", states: states{buildrun.Building, buildrun.Building, buildrun.Waiting}, next: taskA},
		{name: "nothing left", states: states{buildrun.Finished}},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := &buildrun.Run{}
			for i, s := range c.states {
				run.Tasks = append(run.Tasks, &buildrun.TaskState{Task: ids[i], Status: s})
			}
			rep, err := run.Report(c.blockers)
			require.NoError(t, err)
			assert.Equal(t, c.next, rep.Next, "next")
			assert.Equal(t, c.ahead, rep.Ahead, "ahead")
			for i, s := range c.states {
				assert.Equal(t, s, run.Tasks[i].Status, "nothing changes")
			}
		})
	}
}
