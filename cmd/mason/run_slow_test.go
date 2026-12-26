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

// runPRD and runTask are the records startBuild's run builds.
const runPRD, runTask = "prd_aaaaaa", "task_aaaaaa"

// startedRun is a run whose one task is building its saved plan, ready for its
// briefs' commits.
type startedRun struct{ RunFolder, Worktree string }

// on names the run's task to mason run.
func (r startedRun) on() []string { return []string{"--run", r.RunFolder, "--task", runTask} }

// startBuild commits files, the workspace's config among them, in a new
// workspace's repository, then starts a run of the product "app", saves the
// plan of its one task and begins building it. checks are the suite members of save-tasks' input, and
// briefs the plan's list of briefs.
func startBuild(t *testing.T, files map[string]string, checks, briefs string) startedRun {
	t.Helper()
	w := newWorkspace(t, map[string]string{
		"prd/" + runPRD + ".md":   "---\nid: " + runPRD + "\ntitle: P\nstatus: accepted\ncreated: 2026-11-22\n---\n\nText.\n",
		"task/" + runTask + ".md": "---\nid: " + runTask + "\ntitle: T\nstatus: accepted\ncreated: 2026-11-22\n---\n\n## Acceptance criteria\n\n```gherkin\nScenario: One\n```\n",
	})
	writeFile(t, w.Root, ".gitignore", ".worktrees/\n.loremason/runs/\n")
	for name, content := range files {
		writeFile(t, w.Root, name, content)
	}
	slowtest.Git(t, w.Root, "init", "-q")
	for k, v := range map[string]string{"user.name": "T", "user.email": "t@example.com", "commit.gpgsign": "false"} {
		slowtest.Git(t, w.Root, "config", k, v)
	}
	slowtest.Git(t, w.Root, "add", "-A")
	slowtest.Git(t, w.Root, "commit", "-q", "-m", "one")

	var run startedRun
	require.NoError(t, json.Unmarshal(runMason(t, "", "start", "--prd", runPRD, "--product", "app"), &run))
	runMason(t, `{"tasks": ["`+runTask+`"], `+checks+`}`, "save-tasks", "--run", run.RunFolder)
	runMason(t, "", append([]string{"begin-task"}, run.on()...)...)
	runMason(t, `{"tests": [{"scenario": "One", "test": "T", "layer": "domain"}], "briefs": `+briefs+`}`,
		append([]string{"save-plan"}, run.on()...)...)
	runMason(t, "", append([]string{"begin-build"}, run.on()...)...)
	return run
}

// runMason runs mason run with args and stdin, and returns what it printed.
func runMason(t *testing.T, stdin string, args ...string) []byte {
	t.Helper()
	useStdin(t, stdin)
	code, out, errOut := mason(append([]string{"run"}, args...)...)
	require.Equal(t, 0, code, errOut)
	return []byte(out)
}

// writeFile writes a file at the slash-separated name under dir.
func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(t, os.WriteFile(p, []byte(content), 0o644))
}

// commitBrief writes a file of the run's worktree and commits it for the
// brief, as its implementer would.
func commitBrief(t *testing.T, worktree, brief, name, content string) {
	t.Helper()
	writeFile(t, worktree, name, content)
	slowtest.Git(t, worktree, "add", name)
	slowtest.Git(t, worktree, "commit", "-q", "-m", "work\n\nBrief: "+runTask+"/"+brief, "--only", name)
}

// The run's checks over the real git and shell, on a product in a subfolder of
// its repository.
func TestRunChecksARealRepository(t *testing.T) {
	// The go toolset with shell commands of the test's own: its fixer turns
	// "messy" into "tidy", and its format step refuses what is left messy.
	run := startBuild(t, map[string]string{
		".loremason/config.yaml": "version: " + testws.Version + `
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
`,
		"app/keep.go": "package app\n",
	}, `"suite": "test -f ok.go", "slowTests": "sleep 30"`, `[
		{"id": "ok", "wave": 1, "files": ["ok.go"], "test": "test -f ok.go"},
		{"id": "bad", "wave": 1, "files": ["bad.go"], "test": "echo boom; false"},
		{"id": "none", "wave": 1, "files": ["none.go"], "test": "true"}]`)
	call := func(stdin string, args ...string) []byte {
		t.Helper()
		return runMason(t, stdin, args...)
	}
	on := run.on()

	app := filepath.Join(run.Worktree, "app")
	for brief, content := range map[string]string{"ok": "package app // messy\n", "bad": "package app\n"} {
		commitBrief(t, run.Worktree, brief, "app/"+brief+".go", content)
	}
	writeFile(t, app, "keep.go", "package app // half done\n")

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
	assert.Contains(t, slowtest.Git(t, run.Worktree, "log", "-1", "--format=%B"), "Brief: "+runTask+"/ok")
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

	state, err := os.ReadFile(filepath.Join(run.RunFolder, "tasks", runTask, "state.json"))
	require.NoError(t, err)
	var kept struct {
		StartCommit string
		Mutation    struct{ Uncaught, Failure string }
	}
	require.NoError(t, json.Unmarshal(state, &kept))
	assert.Empty(t, kept.Mutation.Failure)
	assert.Equal(t, "LIVED since "+kept.StartCommit, kept.Mutation.Uncaught, "the command is told where the task began")
}

// The markdown toolset's shipped fixer over the real rumdl: each brief changes
// one page, and only that page's tables and spacing are corrected.
func TestTheMarkdownToolsetsFixersCorrectABriefsPages(t *testing.T) {
	slowtest.Rumdl(t)

	// A skill's settings and code block hold what the fixer would change
	// elsewhere.
	const skill = "---\nname: review   \ndescription: Reviews.\n\n\n\nmodel: small  \n---\n\n# Review\n\n" +
		"```text\ncode   \n\n\n\n| a | b |\n|---|---|\n| a longer one | 1 |\n```\n\n"
	const untidy = "# Old\n\nTrailing.   \n\n\n\n| name | n |\n|---|---|\n| a longer one | 1 |\n"
	// The line "A line break  " ends in exactly two spaces.
	const right = "# Right\n\nA line break  \nin a paragraph.\n\n| name | n   |\n| ---- | --- |\n| one  | 1   |\n"
	pages := []struct{ brief, name, written, want string }{
		{
			brief: "table", name: "table.md",
			written: "# Table\n\n| name | n |\n|---|---|\n| a longer one | 1 |\n",
			want:    "# Table\n\n| name         | n   |\n| ------------ | --- |\n| a longer one | 1   |\n",
		},
		{
			brief: "spacing", name: "spacing.md",
			written: "# Spacing\n\nOne.   \n\n\n\nTwo. \n",
			want:    "# Spacing\n\nOne.\n\nTwo.\n",
		},
		{
			brief: "only", name: "skills/review/SKILL.md",
			written: skill + "| step | does |\n|---|---|\n| read | the change |\n",
			want:    skill + "| step | does       |\n| ---- | ---------- |\n| read | the change |\n",
		},
		{brief: "right", name: "right.md", written: right, want: right},
	}

	briefs := make([]map[string]any, len(pages))
	for i, p := range pages {
		briefs[i] = map[string]any{"id": p.brief, "wave": 1, "files": []string{p.name}, "test": "true"}
	}
	plan, err := json.Marshal(briefs)
	require.NoError(t, err)
	// Only the check is the test's own, so the shipped fixer is what runs.
	run := startBuild(t, map[string]string{
		".loremason/config.yaml": "version: " + testws.Version + `
products:
  app: .
toolsets:
  app:
    - toolset: markdown
      paths: [.]
      commands:
        check: "true"
`,
		"old.md": untidy,
	}, `"suite": "true"`, string(plan))
	for _, p := range pages {
		commitBrief(t, run.Worktree, p.brief, p.name, p.written)
	}

	var checked runChecked
	require.NoError(t, json.Unmarshal(runMason(t, "", append([]string{"check-wave", "--wave", "1", "--try", "1"}, run.on()...)...), &checked))
	require.Len(t, checked.Results, len(pages))
	commits := map[string][]string{}
	for _, r := range checked.Results {
		assert.True(t, r.Passed, "%s: %s", r.Brief, r.Failure)
		commits[r.Brief] = r.Commits
	}
	for _, p := range pages {
		got, err := os.ReadFile(filepath.Join(run.Worktree, filepath.FromSlash(p.name)))
		require.NoError(t, err)
		assert.Equal(t, p.want, string(got), p.brief)
		if p.written == p.want {
			assert.Len(t, commits[p.brief], 1, "%s: only the implementer's", p.brief)
			continue
		}
		if !assert.Len(t, commits[p.brief], 2, "%s: the implementer's and the fixer's", p.brief) {
			continue
		}
		fix := commits[p.brief][1]
		assert.Contains(t, slowtest.Git(t, run.Worktree, "log", "-1", "--format=%B", fix), "Brief: "+runTask+"/"+p.brief)
		assert.Equal(t, p.name, slowtest.Git(t, run.Worktree, "show", "--name-only", "--format=", fix), p.brief)
	}
	old, err := os.ReadFile(filepath.Join(run.Worktree, "old.md"))
	require.NoError(t, err)
	assert.Equal(t, untidy, string(old), "no brief changed it")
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
