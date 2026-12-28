package buildrun_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/testws/coretypes"
	"github.com/andycondon/loremason/internal/workspace"
	"github.com/andycondon/loremason/packs/foreman/buildrun"
	"github.com/andycondon/loremason/packs/foreman/buildrun/buildruntest"
	"github.com/stretchr/testify/require"
)

const (
	prdID = "prd_aaaaaa"
	taskA = buildrun.RecordID("task_aaaaaa")
	taskB = buildrun.RecordID("task_bbbbbb")
	taskC = buildrun.RecordID("task_cccccc")
)

func prdRecord(status string) string {
	return "---\nid: " + prdID + "\ntitle: A PRD\nstatus: " + status + "\ncreated: 2026-11-22\n---\n\nText.\n"
}

// taskRecord is a task with two scenarios, "One" and "Two"; more are header
// lines, such as blocked_by.
func taskRecord(id buildrun.RecordID, status string, more ...string) string {
	header := strings.Join(append([]string{"id: " + string(id), "title: " + string(id), "status: " + status, "created: 2026-11-22"}, more...), "\n")
	return "---\n" + header + "\n---\n\n## Intent\n\nDo it.\n\n## Acceptance criteria\n\n```gherkin\nFeature: it\n\n  Scenario: One\n    Then it does\n\n  Scenario: Two\n    Then it does\n```\n"
}

// fixture is a workspace in a fake repository, holding an accepted PRD and
// the accepted tasks A, B (blocked by A) and C, none of which names a
// product.
type fixture struct {
	t   *testing.T
	ws  *testws.Workspace
	git *buildruntest.Fake
}

func newFixture(t *testing.T, more map[string]string) *fixture {
	t.Helper()
	records := map[string]string{
		"prd/" + prdID + ".md":          prdRecord("accepted"),
		"task/" + string(taskA) + ".md": taskRecord(taskA, "accepted"),
		"task/" + string(taskB) + ".md": taskRecord(taskB, "accepted", "blocked_by: ["+string(taskA)+"]"),
		"task/" + string(taskC) + ".md": taskRecord(taskC, "accepted"),
	}
	for k, v := range more {
		records[k] = v
	}
	ws := testws.New(t, records)
	require.NoError(t, os.WriteFile(filepath.Join(ws.Root, ".loremason", "config.yaml"), []byte("version: "+testws.Version+"\nproducts:\n  app: .\n"), 0o644))
	return &fixture{t: t, ws: ws, git: buildruntest.NewFake(buildrun.Path(ws.Root))}
}

func (f *fixture) request() buildrun.StartRequest {
	f.t.Helper()
	w, err := workspace.Find(f.ws.Root, "")
	require.NoError(f.t, err)
	return buildrun.StartRequest{
		PRD: prdID, Product: "app", Workspace: w, Types: coretypes.Registry(),
		MainCheckout: f.ws.Root, Version: "test",
		Now: time.Date(2026, 11, 22, 10, 30, 0, 0, time.UTC),
	}
}

func (f *fixture) start() *buildrun.Run {
	f.t.Helper()
	run, err := buildrun.Start(f.request(), f.git)
	require.NoError(f.t, err)
	return run
}

// started is a run with the tasks saved.
func (f *fixture) started(tasks ...buildrun.RecordID) *buildrun.Run {
	f.t.Helper()
	run := f.start()
	names := make([]string, len(tasks))
	for i, id := range tasks {
		names[i] = string(id)
	}
	require.NoError(f.t, run.SaveTasks(f.ws.Load(), written(names...)))
	return run
}

// written is the tasks as their writer leaves them, with the test commands.
func written(names ...string) buildrun.Written {
	return buildrun.Written{Tasks: names, Suite: "suite", SlowTests: "slow"}
}

// begin begins a task that nothing unfinished blocks.
func (f *fixture) begin(run *buildrun.Run, id buildrun.RecordID) {
	f.t.Helper()
	_, err := run.BeginTask(f.git, run.BlockersOf(f.ws.Load()), id)
	require.NoError(f.t, err)
}

// beginBuild begins building a planned task that nothing unfinished blocks and
// that needs no check.
func (f *fixture) beginBuild(run *buildrun.Run, id buildrun.RecordID) {
	f.t.Helper()
	ts, err := run.BeginBuild(f.git, run.BlockersOf(f.ws.Load()), id)
	require.NoError(f.t, err)
	require.Equal(f.t, buildrun.Building, ts.Status)
}

// reload reads the run back from its folder.
func (f *fixture) reload(run *buildrun.Run) *buildrun.Run {
	f.t.Helper()
	got, err := buildrun.Store{Folder: string(run.Folder)}.Load()
	require.NoError(f.t, err)
	return got
}

func task(t *testing.T, run *buildrun.Run, id buildrun.RecordID) *buildrun.TaskState {
	t.Helper()
	ts, err := run.Task(id)
	require.NoError(t, err)
	return ts
}

// plan is a plan that can be built: two briefs of one wave.
func plan() *buildrun.Plan {
	return &buildrun.Plan{
		Tests: []buildrun.ScenarioTest{
			{Scenario: "One", Test: "TestOne", Layer: buildrun.Domain},
			{Scenario: "Scenario: Two", Test: "TestTwo", Layer: buildrun.CommandTest, WhyNotDomain: "the flag it reads"},
		},
		Briefs: []buildrun.Brief{
			{ID: "b1", Wave: 1, Files: []buildrun.Path{"a.go"}, Test: "go test ./a"},
			{ID: "b2", Wave: 1, Files: []buildrun.Path{"b.go"}, Test: "go test ./b"},
		},
	}
}

var scenarios = []string{"One", "Two"}

func passed(id buildrun.BriefID) buildrun.BriefResult {
	return buildrun.BriefResult{Brief: id, Tries: 1, Passed: true}
}

// stateIn is a task brought to a status by the transitions that lead there.
func stateIn(t *testing.T, status buildrun.Status) *buildrun.TaskState {
	t.Helper()
	ts := &buildrun.TaskState{Task: taskA, Status: buildrun.Waiting}
	steps := []func() error{
		func() error { return ts.BeginPlanning("c0") },
		func() error { return ts.SavePlan(plan(), scenarios) },
		func() error { return ts.BeginBuilding("c0b") },
		func() error {
			if err := ts.RecordBrief(passed("b1")); err != nil {
				return err
			}
			return ts.RecordBrief(passed("b2"))
		},
		func() error {
			if err := ts.SaveReview(buildrun.CodeReview{}); err != nil {
				return err
			}
			if err := ts.RecordSuite(buildrun.SuiteResult{Commit: "c1", Passed: true}); err != nil {
				return err
			}
			return ts.Finish("c1")
		},
	}
	order := []buildrun.Status{buildrun.Waiting, buildrun.Planning, buildrun.Planned, buildrun.Building, buildrun.InReview, buildrun.Finished}
	for i, s := range order {
		if s == status {
			return ts
		}
		if i < len(steps) {
			require.NoError(t, steps[i]())
		}
	}
	t.Fatalf("no way to %s", status)
	return nil
}
