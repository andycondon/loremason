package foreman

import (
	"encoding/json"
	"io"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/foreman/buildrun"
	"github.com/andycondon/loremason/packs/foreman/buildrun/buildruntest"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

func TestRunStartHelpSaysHowToNameABranch(t *testing.T) {
	code, out, errOut := runWith(newStub(t, nil).mason(), "run", "start", "--help")
	require.Equal(t, 0, code, errOut)
	assert.Contains(t, out+errOut, "--from-branch <branch>")
	assert.Contains(t, out+errOut, "the branch a new run starts from, at its latest commit")
}

// Each step of `mason run` reaches the domain with its flags and standard
// input, and prints JSON. What the domain does is proven in buildrun.
func TestRunCommandIsWired(t *testing.T) {
	const prd, task = "prd_aaaaaa", "task_aaaaaa"
	s := newStub(t, map[string]string{
		"prd/" + prd + ".md":   "---\nid: " + prd + "\ntitle: P\nstatus: accepted\ncreated: 2026-11-22\n---\n\nText.\n",
		"task/" + task + ".md": "---\nid: " + task + "\ntitle: T\nstatus: accepted\ncreated: 2026-11-22\n---\n\n## Acceptance criteria\n\n```gherkin\nScenario: One\n```\n",
	})
	s.config(t, "products:\n  app: .\n")
	git := buildruntest.NewFake(buildrun.Path(s.ws.Root))
	run := func(stdin string, args ...string) (map[string]any, int, string) {
		t.Helper()
		m := s.mason()
		m.Now = func() time.Time { return time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC) }
		m.MainCheckout = func(string) (string, bool) { return "", false }
		m.Stdin = func() io.Reader { return strings.NewReader(stdin) }
		m.Git = git
		m.Toolsets = func() (toolset.Catalogue, error) { return toolset.Catalogue{}, nil }
		m.Shell = func(buildrun.Path, io.Writer) toolset.Runner { return s.runner }
		code, out, errOut := runWith(m, append([]string{"run"}, args...)...)
		var got map[string]any
		if code == 0 {
			require.NoError(t, json.Unmarshal([]byte(out), &got), out)
		}
		return got, code, errOut
	}
	ok := func(stdin string, args ...string) map[string]any {
		t.Helper()
		got, code, errOut := run(stdin, args...)
		require.Equal(t, 0, code, errOut)
		return got
	}

	root := buildrun.Path(s.ws.Root)
	git.SetDefaultBranch(root, "main")
	git.Switch(root, "release")
	released := git.Commit(root, "on release")
	_, code, refused := run("", "start", "--prd", prd, "--product", "app")
	assert.Equal(t, 1, code)
	assert.Contains(t, refused, "branch release checked out")
	assert.Contains(t, refused, "default branch is main")
	assert.Contains(t, refused, "--from-branch")
	git.Switch(root, "main")
	started := ok("", "start", "--prd", prd, "--product", "app", "--from-branch", "release")
	assert.EqualValues(t, released, started["baseCommit"])
	assert.Equal(t, "release", started["baseBranch"])
	assert.NotEqual(t, "release", started["branch"], "the run's own branch")
	folder, _ := started["runFolder"].(string)
	require.NotEmpty(t, folder)
	on := []string{"--run", folder, "--task", task}

	saved := ok(`{"tasks": ["`+task+`"], "suite": "make test"}`, "save-tasks", "--run", folder)
	assert.Equal(t, task, saved["next"])
	assert.Equal(t, "planning", ok("", append([]string{"begin-task"}, on...)...)["state"])
	plan := `{"tests": [{"scenario": "One", "test": "TestOne", "layer": "domain"}], "briefs": [{"id": "b1", "wave": 1, "test": "go test", "files": ["a.go"]}]}`
	building := ok(plan, append([]string{"save-plan"}, on...)...)
	// What the workflow reads of each brief to start its implementer.
	brief := building["remainingBriefs"].([]any)[0].(map[string]any)
	assert.ElementsMatch(t, []string{"id", "wave", "title", "model"}, slices.Collect(maps.Keys(brief)))
	assert.Equal(t, "planned", building["status"])
	assert.Len(t, building["remainingBriefs"], 1)
	wave := append([]string{"check-wave", "--wave", "1", "--try", "1"}, on...)
	_, code, errOut := run("", wave...)
	assert.Equal(t, 1, code, "a planned task's wave isn't checked")
	assert.Contains(t, errOut, "it can't check a wave")
	worktree := buildrun.Path(started["worktree"].(string))
	git.Write(worktree, "a.go", "changed")
	git.Commit(worktree, "another's work")
	waiting := ok("", append([]string{"begin-build"}, on...)...)
	assert.Equal(t, "planned", waiting["status"])
	assert.Equal(t, []any{"a.go"}, waiting["changed"])
	ok(plan, append([]string{"save-plan"}, on...)...)
	begun := ok("", append([]string{"begin-build"}, on...)...)
	assert.NotContains(t, begun, "changed")
	assert.Equal(t, "building", begun["status"])
	assert.NotEmpty(t, begun["buildCommit"])
	_, code, errOut = run("", append([]string{"check-wave", "--wave", "1"}, on...)...)
	assert.Equal(t, 2, code, "a usage error")
	assert.Contains(t, errOut, "--wave and --try")
	checked := ok("", wave...)
	assert.EqualValues(t, 1, checked["wave"])
	assert.Len(t, checked["results"], 1, "the brief has no commit")
	_, code, errOut = run("", append([]string{"check-task", "--slow-limit", "1m"}, on...)...)
	assert.Equal(t, 1, code)
	assert.Contains(t, errOut, "its briefs aren't all built")

	// A second try is the brief's last, so the task is built and can be tested.
	git.Write(worktree, "a", "1")
	git.Commit(worktree, "Brief: "+task+"/b1")
	assert.Equal(t, "in_review", ok(`[{"brief": "b1", "planMisfit": "none"}]`, append([]string{"check-wave", "--wave", "1", "--try", "2"}, on...)...)["status"])
	tested := ok("", append([]string{"check-task"}, on...)...)
	assert.Equal(t, true, tested["suite"].(map[string]any)["passed"])
	assert.Equal(t, false, tested["slowTests"].(map[string]any)["ran"])

	stopped := ok("", append([]string{"stop-task", "--reason", "code_broken", "--detail", "d"}, on...)...)
	assert.Equal(t, "stopped", stopped["status"])
	status := ok("", "status", "--run", folder)
	assert.Len(t, status["tasks"], 1)

	transcripts := t.TempDir()
	assert.Equal(t, []any{transcripts}, ok("", "log-pass", "--run", folder, "--transcripts", transcripts)["passes"])
	ended := ok("", "end", "--run", folder)
	assert.Equal(t, false, ended["finished"])
	assert.Contains(t, ended["list"], "end-of-run.md")
	assert.Contains(t, ended["stats"], "firstTimeShare")

	// A review is saved, and a task finished, only when it is in review.
	for step, stdin := range map[string]string{"save-review": `{"findings": 0}`, "finish-task": ""} {
		_, code, errOut := run(stdin, append([]string{step}, on...)...)
		assert.Equal(t, 1, code, step)
		assert.Contains(t, errOut, task+" is stopped: it can't ", step)
	}

	for name, c := range map[string]struct {
		stdin string
		args  []string
		code  int
		want  string
	}{
		"no step of that name": {args: []string{"begin"}, code: 2, want: "begin isn't a step of a run"},
		"a flag left out":      {args: []string{"status"}, code: 2, want: "run status needs --run"},
		"no task":              {args: []string{"begin-task", "--run", folder}, code: 2, want: "run begin-task needs --task"},
		"no input":             {args: append([]string{"save-plan"}, on...), code: 1, want: "give a plan as JSON"},
		"a misspelt field":     {stdin: `{"brief": []}`, args: append([]string{"save-plan"}, on...), code: 1, want: `unknown field "brief"`},
		"two values":           {stdin: `{} {}`, args: []string{"save-tasks", "--run", folder}, code: 1, want: "holds more than"},
		"no run there":         {args: []string{"status", "--run", s.ws.Root}, code: 1, want: "holds no run"},
		"an empty branch":      {args: []string{"start", "--prd", prd, "--product", "app", "--from-branch", ""}, code: 2, want: "--from-branch needs a branch"},
	} {
		_, code, errOut := run(c.stdin, c.args...)
		assert.Equal(t, c.code, code, name)
		assert.Contains(t, errOut, c.want, name)
	}
}
