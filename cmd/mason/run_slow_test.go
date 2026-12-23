//go:build slow

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/andycondon/loremason/internal/slowtest"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runChecked is what check-wave and check-task print, as far as this test
// reads it.
type runChecked struct {
	Status  string
	Results []struct {
		Brief   string
		Passed  bool
		Commits []string
		Failure string
	}
	Suite     struct{ Passed bool }
	SlowTests struct{ Ran, Passed, Stopped bool }
}

// The run's checks over the real git and shell, on a product in a subfolder of
// its repository.
func TestRunChecksARealRepository(t *testing.T) {
	const prd, task = "prd_aaaaaa", "task_aaaaaa"
	w := newWorkspace(t, map[string]string{
		"prd/" + prd + ".md":   "---\nid: " + prd + "\ntitle: P\nstatus: accepted\ncreated: 2026-11-22\n---\n\nText.\n",
		"task/" + task + ".md": "---\nid: " + task + "\ntitle: T\nstatus: accepted\ncreated: 2026-11-22\n---\n\n## Acceptance criteria\n\n```gherkin\nScenario: One\n```\n",
	})
	write := func(dir, name, content string) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o644))
	}
	// The go toolset with shell commands of the test's own: its fixer turns
	// "messy" into "tidy", and its format step refuses what is left messy.
	write(w.Root, ".loremason/config.yaml", "version: "+testws.Version+`
products:
  app: app
toolsets:
  app:
    - toolset: go
      paths: [.]
      commands:
        format: "! grep -l messy *.go"
        build: "true"
        check: "true"
        gofmt: 'for f in *.go; do sed s/messy/tidy/ "$f" > t && cp t "$f"; done; rm -f t'
        tidy: "true"
        mutate: echo "LIVED since $base"
`)
	write(w.Root, ".gitignore", ".worktrees/\n.loremason/runs/\n")
	write(w.Root, "app/keep.go", "package app\n")
	slowtest.Git(t, w.Root, "init", "-q")
	for k, v := range map[string]string{"user.name": "T", "user.email": "t@example.com", "commit.gpgsign": "false"} {
		slowtest.Git(t, w.Root, "config", k, v)
	}
	slowtest.Git(t, w.Root, "add", "-A")
	slowtest.Git(t, w.Root, "commit", "-q", "-m", "one")

	call := func(stdin string, args ...string) []byte {
		t.Helper()
		useStdin(t, stdin)
		code, out, errOut := mason(append([]string{"run"}, args...)...)
		require.Equal(t, 0, code, errOut)
		return []byte(out)
	}
	var run struct{ RunFolder, Worktree string }
	require.NoError(t, json.Unmarshal(call("", "start", "--prd", prd, "--product", "app"), &run))
	on := []string{"--run", run.RunFolder, "--task", task}
	call(`{"tasks": ["`+task+`"], "suite": "test -f ok.go", "slowTests": "sleep 30"}`, "save-tasks", "--run", run.RunFolder)
	call("", append([]string{"begin-task"}, on...)...)
	call(`{"tests": [{"scenario": "One", "test": "T", "layer": "domain"}], "briefs": [
		{"id": "ok", "wave": 1, "files": ["ok.go"], "test": "test -f ok.go"},
		{"id": "bad", "wave": 1, "files": ["bad.go"], "test": "echo boom; false"},
		{"id": "none", "wave": 1, "files": ["none.go"], "test": "true"}]}`, append([]string{"save-plan"}, on...)...)

	app := filepath.Join(run.Worktree, "app")
	for brief, content := range map[string]string{"ok": "package app // messy\n", "bad": "package app\n"} {
		write(app, brief+".go", content)
		slowtest.Git(t, run.Worktree, "add", "app/"+brief+".go")
		slowtest.Git(t, run.Worktree, "commit", "-q", "-m", "work\n\nBrief: "+task+"/"+brief, "--only", "app/"+brief+".go")
	}
	write(app, "keep.go", "package app // half done\n")

	var checked runChecked
	require.NoError(t, json.Unmarshal(call("", append([]string{"check-wave", "--wave", "1", "--try", "1"}, on...)...), &checked))
	require.Len(t, checked.Results, 3)
	byBrief := map[string]int{}
	for i, r := range checked.Results {
		byBrief[r.Brief] = i
	}
	passing, failing, empty := checked.Results[byBrief["ok"]], checked.Results[byBrief["bad"]], checked.Results[byBrief["none"]]
	assert.True(t, passing.Passed, passing.Failure)
	require.Len(t, passing.Commits, 2, "the implementer's and the fixer's")
	assert.False(t, failing.Passed)
	assert.Equal(t, "test failed:\nboom\n", failing.Failure)
	assert.Contains(t, empty.Failure, "it left no commit")

	assert.Equal(t, passing.Commits[1], slowtest.Git(t, run.Worktree, "rev-parse", "HEAD"))
	assert.Contains(t, slowtest.Git(t, run.Worktree, "log", "-1", "--format=%B"), "Brief: "+task+"/ok")
	fixed, err := os.ReadFile(filepath.Join(app, "ok.go"))
	require.NoError(t, err)
	assert.Equal(t, "package app // tidy\n", string(fixed))
	assert.Equal(t, "M app/keep.go", slowtest.Git(t, run.Worktree, "status", "--porcelain"), "only the unfinished work is left uncommitted")
	left, err := filepath.Glob(run.Worktree + "-check-*")
	require.NoError(t, err)
	assert.Empty(t, left)

	// The second try is the last, so the task is built.
	require.NoError(t, json.Unmarshal(call("", append([]string{"check-wave", "--wave", "1", "--try", "2"}, on...)...), &checked))
	assert.Equal(t, "in_review", checked.Status)
	require.NoError(t, json.Unmarshal(call("", append([]string{"check-task", "--suite-limit", "1m", "--slow-limit", "300ms"}, on...)...), &checked))
	assert.True(t, checked.Suite.Passed)
	assert.Equal(t, struct{ Ran, Passed, Stopped bool }{Ran: true, Stopped: true}, checked.SlowTests)

	state, err := os.ReadFile(filepath.Join(run.RunFolder, "tasks", task, "state.json"))
	require.NoError(t, err)
	var kept struct {
		StartCommit string
		Mutation    struct{ Uncaught, Failure string }
	}
	require.NoError(t, json.Unmarshal(state, &kept))
	assert.Empty(t, kept.Mutation.Failure)
	assert.Equal(t, "LIVED since "+kept.StartCommit, kept.Mutation.Uncaught, "the command is told where the task began")
}

// A run started from a linked worktree leaves its stats in the main checkout,
// where git ignores them.
func TestRunStatsAreIgnoredInTheMainCheckout(t *testing.T) {
	const prd = "prd_aaaaaa"
	w := newWorkspace(t, map[string]string{
		"prd/" + prd + ".md": "---\nid: " + prd + "\ntitle: P\nstatus: accepted\ncreated: 2026-11-22\n---\n\nText.\n",
	})
	require.NoError(t, os.WriteFile(filepath.Join(w.Root, ".loremason", "config.yaml"), []byte("version: "+testws.Version+"\nproducts:\n  app: .\n"), 0o644))
	slowtest.Git(t, w.Root, "init", "-q")
	slowtest.Git(t, w.Root, "add", "-A")
	slowtest.Git(t, w.Root, "commit", "-q", "-m", "one")
	linked := filepath.Join(t.TempDir(), "linked")
	slowtest.Git(t, w.Root, "worktree", "add", "-q", "-b", "other", linked)
	t.Chdir(linked)
	t.Setenv("LOREMASON_WORKSPACE", linked)

	code, out, errOut := mason("run", "start", "--prd", prd, "--product", "app")
	require.Equal(t, 0, code, errOut)
	var run struct{ RunFolder string }
	require.NoError(t, json.Unmarshal([]byte(out), &run))
	code, _, errOut = mason("run", "log-pass", "--run", run.RunFolder, "--transcripts", t.TempDir())
	require.Equal(t, 0, code, errOut)
	code, _, errOut = mason("run", "end", "--run", run.RunFolder)
	require.Equal(t, 0, code, errOut)

	assert.FileExists(t, filepath.Join(w.Root, ".loremason", "build-stats.jsonl"))
	assert.NoFileExists(t, filepath.Join(linked, ".loremason", "build-stats.jsonl"))
	slowtest.Git(t, w.Root, "check-ignore", "-q", ".loremason/build-stats.jsonl")
}
