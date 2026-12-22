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

	run.Tasks[0].Status, run.Tasks[3].Status = buildrun.Finished, buildrun.Finished
	assert.Equal(t, taskB, next())
	held, err = run.HeldBack(blockers)
	require.NoError(t, err)
	assert.Empty(t, held)

	run.Tasks[1].Status, run.Tasks[2].Status = buildrun.Finished, buildrun.Finished
	assert.Empty(t, next())
}
