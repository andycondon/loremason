package buildrun_test

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/andycondon/loremason/packs/foreman/buildrun"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheStoreReadsWhatItWrote(t *testing.T) {
	s := buildrun.Store{Folder: t.TempDir()}
	run := &buildrun.Run{ID: "r", PRD: prdID, Product: "app", Branch: "r", Folder: buildrun.Path(s.Folder)}
	ts := stateIn(t, buildrun.Building)
	require.NoError(t, s.SaveRun(run))
	require.NoError(t, s.SaveNewTasks([]*buildrun.TaskState{ts}))
	got, err := s.Load()
	require.NoError(t, err)
	run.Tasks = []*buildrun.TaskState{ts}
	assert.Equal(t, run, got)
	assert.FileExists(t, filepath.Join(s.Folder, "tasks", string(taskA), "plan.json"))
}

// A run cut off while saving leaves a temporary file beside the last whole
// state, and nothing else.
func TestARunCutOffWhileSavingKeepsTheLastWholeState(t *testing.T) {
	s := buildrun.Store{Folder: t.TempDir()}
	require.NoError(t, s.SaveRun(&buildrun.Run{ID: "r"}))
	require.NoError(t, s.SaveNewTasks([]*buildrun.TaskState{{Task: taskA, Status: buildrun.Planning}}))
	dir := filepath.Join(s.Folder, "tasks", string(taskA))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".state.json.123.tmp"), []byte(`{"task": "task_a`), 0o644))
	got, err := s.Load()
	require.NoError(t, err)
	assert.Equal(t, buildrun.Planning, got.Tasks[0].Status)
}

func TestAStateIsReplacedRatherThanRewritten(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows won't replace a file that is open")
	}
	s := buildrun.Store{Folder: t.TempDir()}
	ts := &buildrun.TaskState{Task: taskA, Status: buildrun.Planning}
	require.NoError(t, s.SaveTask(ts))
	path := filepath.Join(s.Folder, "tasks", string(taskA), "state.json")
	before, err := os.ReadFile(path)
	require.NoError(t, err)
	open, err := os.Open(path)
	require.NoError(t, err)
	defer open.Close()
	ts.Status = buildrun.Building
	require.NoError(t, s.SaveTask(ts))
	old, err := io.ReadAll(open)
	require.NoError(t, err)
	assert.Equal(t, string(before), string(old), "the file that was there is left whole")
	left, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".*"))
	require.NoError(t, err)
	assert.Empty(t, left)
}

func TestTheFirstTasksCutOffAreNotSeen(t *testing.T) {
	s := buildrun.Store{Folder: t.TempDir()}
	require.NoError(t, s.SaveRun(&buildrun.Run{ID: "r"}))
	require.NoError(t, os.MkdirAll(filepath.Join(s.Folder, ".tasks.123.tmp", string(taskA)), 0o755))
	got, err := s.Load()
	require.NoError(t, err)
	assert.Empty(t, got.Tasks)
}

// Two commands for different tasks may run at once, each on its own loaded run.
func TestRunsLoadedFromOneFolderKeepEachOthersTasks(t *testing.T) {
	s := buildrun.Store{Folder: t.TempDir()}
	require.NoError(t, s.SaveRun(&buildrun.Run{ID: "r"}))
	require.NoError(t, s.SaveNewTasks([]*buildrun.TaskState{
		{Task: taskA, Status: buildrun.Waiting},
		{Task: taskC, Status: buildrun.Waiting},
	}))
	first, err := s.Load()
	require.NoError(t, err)
	second, err := s.Load()
	require.NoError(t, err)

	for run, id := range map[*buildrun.Run]buildrun.RecordID{first: taskA, second: taskC} {
		ts := task(t, run, id)
		require.NoError(t, ts.BeginPlanning("c0"))
		require.NoError(t, s.SaveTask(ts))
	}

	got, err := s.Load()
	require.NoError(t, err)
	assert.Equal(t, buildrun.Planning, task(t, got, taskA).Status)
	assert.Equal(t, buildrun.Planning, task(t, got, taskC).Status)
}
