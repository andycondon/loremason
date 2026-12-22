package foreman

import (
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/foreman/buildrun"
	"github.com/andycondon/loremason/packs/foreman/buildrun/buildruntest"
)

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

	started := ok("", "start", "--prd", prd, "--product", "app")
	folder, _ := started["runFolder"].(string)
	require.NotEmpty(t, folder)
	on := []string{"--run", folder, "--task", task}

	saved := ok(`{"tasks": ["`+task+`"], "suite": "make test"}`, "save-tasks", "--run", folder)
	assert.Equal(t, task, saved["next"])
	assert.Equal(t, "planning", ok("", append([]string{"begin-task"}, on...)...)["state"])
	plan := `{"tests": [{"scenario": "One", "test": "TestOne", "layer": "domain"}], "briefs": [{"id": "b1", "wave": 1, "test": "go test"}]}`
	building := ok(plan, append([]string{"save-plan"}, on...)...)
	assert.Equal(t, "building", building["status"])
	assert.Len(t, building["remainingBriefs"], 1)
	stopped := ok("", append([]string{"stop-task", "--reason", "code_broken", "--detail", "d"}, on...)...)
	assert.Equal(t, "stopped", stopped["status"])
	status := ok("", "status", "--run", folder)
	assert.Len(t, status["tasks"], 1)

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
	} {
		_, code, errOut := run(c.stdin, c.args...)
		assert.Equal(t, c.code, code, name)
		assert.Contains(t, errOut, c.want, name)
	}
}
