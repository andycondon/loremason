package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/foreman/buildrun"
	"github.com/andycondon/loremason/packs/foreman/buildrun/gitrepo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// useStdin gives mason text on its standard input for the rest of the test.
func useStdin(t *testing.T, text string) {
	t.Helper()
	old := stdin
	stdin = strings.NewReader(text)
	t.Cleanup(func() { stdin = old })
}

// TestRunStatusGolden pins what `mason run status` prints: with a task being
// built and the next one's plan ready, and with a stopped task holding another
// back. Run with -update to rewrite testdata/foreman.
func TestRunStatusGolden(t *testing.T) {
	status := func(golden string, tasks ...*buildrun.TaskState) {
		w := newWorkspace(t, map[string]string{
			"task/task_aaaaaa.md": "---\nid: task_aaaaaa\ntitle: A\nstatus: accepted\ncreated: 2026-11-22\n---\n\nDo it.\n",
			"task/task_bbbbbb.md": "---\nid: task_bbbbbb\ntitle: B\nstatus: accepted\nblocked_by: [task_aaaaaa]\ncreated: 2026-11-22\n---\n\nDo it.\n",
		})
		folder := filepath.Join(w.Root, ".loremason", "runs", "r")
		s := buildrun.Store{Folder: folder}
		require.NoError(t, s.SaveRun(&buildrun.Run{
			ID: "r", PRD: "prd_aaaaaa", Product: "app", ProductFolder: "/app",
			Workspace: buildrun.Path(w.Root), Worktree: "/wt", Branch: "r", BaseCommit: "c0", Loremason: testws.Version,
			Suite: "make test", SlowTests: "make slow",
		}))
		require.NoError(t, s.SaveNewTasks(tasks))
		var sb strings.Builder
		goldenRun(t, &sb, "run", "status", "--run", folder)
		checkGolden(t, filepath.Join("testdata", "foreman", golden), normalise(w, sb.String()))
	}
	plan := func() *buildrun.Plan {
		return &buildrun.Plan{Briefs: []buildrun.Brief{{ID: "b1", Wave: 1, Title: "Do it", Model: "sonnet"}}}
	}
	status("run-status.txt",
		&buildrun.TaskState{Task: "task_aaaaaa", Status: buildrun.Building, StartCommit: "c0", BuildCommit: "c0", Plan: plan()},
		&buildrun.TaskState{Task: "task_bbbbbb", Status: buildrun.Planned, StartCommit: "c0", Plan: plan()},
	)
	status("run-status-held.txt",
		&buildrun.TaskState{Task: "task_aaaaaa", Status: buildrun.Stopped, StartCommit: "c0", Stopped: &buildrun.Halt{Reason: buildrun.CodeBroken, During: buildrun.InReview}},
		&buildrun.TaskState{Task: "task_bbbbbb", Status: buildrun.Waiting},
	)
}

// run takes its input from mason's standard input, and is wired to git, the
// main checkout and the clock.
func TestForemanWiresTheRun(t *testing.T) {
	w := newWorkspace(t, nil)
	folder := t.TempDir()
	require.NoError(t, buildrun.Store{Folder: folder}.SaveRun(&buildrun.Run{ID: "r", Workspace: buildrun.Path(w.Root)}))
	useStdin(t, `{"tasks": []}`)
	code, _, errOut := mason("run", "save-tasks", "--run", folder)
	assert.Equal(t, 1, code, errOut)

	assert.Contains(t, errOut, "no tasks to save", "the command read the stub")
	assert.IsType(t, gitrepo.Repo{}, foremanMason.Git)
	assert.NotNil(t, foremanMason.MainCheckout)
	assert.False(t, foremanMason.Now().IsZero())
}
