package buildrun_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/packs/foreman/buildrun"
	"github.com/andycondon/loremason/packs/foreman/buildrun/transcripts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var endedNow = time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)

func (f *fixture) end(run *buildrun.Run) (buildrun.Ending, string) {
	f.t.Helper()
	got, err := run.End(f.ws.Load(), endedNow)
	require.NoError(f.t, err)
	list, err := os.ReadFile(string(got.List))
	require.NoError(f.t, err)
	return got, string(list)
}

// build takes a begun task through a plan of two briefs, both passing.
func (f *fixture) build(run *buildrun.Run, id buildrun.RecordID, p *buildrun.Plan) *buildrun.TaskState {
	f.t.Helper()
	f.begin(run, id)
	_, err := run.SavePlan(f.ws.Load(), id, p)
	require.NoError(f.t, err)
	f.beginBuild(run, id)
	ts := task(f.t, run, id)
	for _, b := range p.Briefs {
		require.NoError(f.t, ts.RecordBrief(passed(b.ID)))
	}
	return ts
}

func (f *fixture) finish(run *buildrun.Run, id buildrun.RecordID, review buildrun.CodeReview, left ...buildrun.OpenItem) {
	f.t.Helper()
	_, err := run.SaveReview(id, review)
	require.NoError(f.t, err)
	head, err := f.git.Head(run.Worktree)
	require.NoError(f.t, err)
	require.NoError(f.t, task(f.t, run, id).RecordSuite(buildrun.SuiteResult{Commit: head, Passed: true}))
	_, err = run.FinishTask(f.git, id, left)
	require.NoError(f.t, err)
}

func item(from buildrun.Source, text string) buildrun.OpenItem {
	return buildrun.OpenItem{From: from, Severity: buildrun.Low, Text: text}
}

// ---- the end-of-run list ----

func TestTheListShowsOpenItemsUnderTheirTask(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	p := plan()
	p.Open = []buildrun.OpenItem{item(buildrun.FromPlanReview, "a name")}
	f.build(run, taskA, p)
	f.finish(run, taskA, buildrun.CodeReview{Findings: 1, Open: []buildrun.OpenItem{item(buildrun.FromCodeReview, "a comment")}},
		item(buildrun.FromSlowTests, "a slow\ntest"))
	got, list := f.end(run)
	assert.Contains(t, list, "1 of 1 tasks finished, 0 stopped, 0 not built.")
	assert.Contains(t, list, "### task_aaaaaa (task_aaaaaa)\n\n- plan review, low: a name\n- code review, low: a comment\n- slow tests, low: a slow test\n")
	assert.True(t, got.Finished)
	assert.FileExists(t, filepath.Join(string(run.Folder), "finished.json"))
}

func TestTheListShowsOwnCodeInPlaceOfAToolFirst(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	p := plan()
	p.Open = []buildrun.OpenItem{item(buildrun.FromPlan, "a page"), item(buildrun.FromOwnCode, "lychee can't\nread it")}
	f.build(run, taskA, p)
	f.finish(run, taskA, buildrun.CodeReview{})
	_, list := f.end(run)
	assert.Contains(t, list, "a whole journey.\n\n## Own code in place of a tool the PRD names\n\n- task_aaaaaa (task_aaaaaa): lychee can't read it\n")
	assert.Contains(t, list, "## Left open\n\n### task_aaaaaa (task_aaaaaa)\n\n- plan, low: a page\n")
}

func TestTheListShowsAPlanThatDidntFitAndABriefThatFailedTwice(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	f.begin(run, taskA)
	_, err := run.SavePlan(f.ws.Load(), taskA, plan())
	require.NoError(t, err)
	f.beginBuild(run, taskA)
	ts := task(t, run, taskA)
	require.NoError(t, ts.RecordBrief(buildrun.BriefResult{Brief: "b1", Tries: 1, Failure: "no", PlanMisfit: "no such type"}))
	// The report outlives the run being started again.
	require.NoError(t, ts.Resume())
	require.NoError(t, ts.RecordBrief(buildrun.BriefResult{Brief: "b1", Tries: 1, Passed: true, PlanMisfit: "no such type"}))
	require.NoError(t, ts.RecordBrief(buildrun.BriefResult{Brief: "b2", Tries: 2, Failure: "test failed:\nboom\nmore"}))
	_, list := f.end(run)
	assert.Contains(t, list, "- brief: b2 failed twice: test failed: boom\n- plan misfit: b1: no such type\n")
}

func TestTheListShowsStoppedTasksAndWhatTheyHoldBack(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA, taskB)
	f.begin(run, taskA)
	_, err := run.StopTask(f.git, taskA, buildrun.CodeBroken, "TestX fails", nil)
	require.NoError(t, err)
	got, list := f.end(run)
	assert.Contains(t, list, "## Stopped\n\n- task_aaaaaa (task_aaaaaa): the code is broken, while planning. TestX fails\n")
	assert.Contains(t, list, "## Held back\n\n- task_bbbbbb (task_bbbbbb): waiting on task_aaaaaa (task_aaaaaa)\n")
	assert.NotContains(t, list, "Nothing was left open")
	assert.False(t, got.Finished)
	assert.NoFileExists(t, filepath.Join(string(run.Folder), "finished.json"))

	// Started again and finished, it isn't shown as stopped.
	again := f.start()
	require.Equal(t, run.ID, again.ID)
	f.begin(again, taskA)
	_, err = again.SavePlan(f.ws.Load(), taskA, plan())
	require.NoError(t, err)
	f.beginBuild(again, taskA)
	require.NoError(t, task(t, again, taskA).RecordBrief(passed("b1")))
	require.NoError(t, task(t, again, taskA).RecordBrief(passed("b2")))
	f.finish(again, taskA, buildrun.CodeReview{})
	got, list = f.end(again)
	assert.NotContains(t, list, "Stopped")
	assert.NotContains(t, list, "Held back")
	assert.Equal(t, 1, got.Stats.Stops, "the stop is still counted")
	assert.Equal(t, buildrun.StatsTasks{Finished: 1, NotBuilt: 1}, got.Stats.Tasks)
}

func TestTheListShowsAWaitingPlanAsHeldBack(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA, taskB)
	f.planned(run, taskA)
	f.beginBuild(run, taskA)
	f.planned(run, taskB)
	_, err := run.StopTask(f.git, taskA, buildrun.CodeBroken, "", nil)
	require.NoError(t, err)

	_, list := f.end(run)
	assert.Contains(t, list, "## Held back\n\n- task_bbbbbb (task_bbbbbb): waiting on task_aaaaaa (task_aaaaaa)\n")

	_, err = run.StopTask(f.git, taskB, buildrun.CodeBroken, "", nil)
	require.NoError(t, err)
	_, list = f.end(run)
	assert.Contains(t, list, "task_bbbbbb (task_bbbbbb): the code is broken, while waiting to be built.")
}

func TestTheListSaysWhenNothingWasLeftOpen(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	f.build(run, taskA, plan())
	f.finish(run, taskA, buildrun.CodeReview{})
	_, list := f.end(run)
	assert.Contains(t, list, "Nothing was left open.")
}

func TestTheListCountsThePlannedTestsOfEachLayer(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA, taskC)
	f.planned(run, taskA)
	f.beginBuild(run, taskA)
	p := plan()
	p.Tests = append(p.Tests, buildrun.ScenarioTest{Scenario: "Two", Test: "TestJourney", Layer: buildrun.UserJourney, WhyNotDomain: "two commands in turn"})
	f.begin(run, taskC)
	_, err := run.SavePlan(f.ws.Load(), taskC, p)
	require.NoError(t, err)
	_, list := f.end(run)
	assert.Contains(t, list, "0 stopped, 2 not built.\n\nPlanned tests: 2 in the domain, 2 in commands, 1 over a whole journey.\n")
}

func TestTheListLeavesOutPlannedTestsWhenNothingWasPlanned(t *testing.T) {
	f := newFixture(t, nil)
	_, list := f.end(f.started(taskA))
	assert.NotContains(t, list, "Planned tests")
}

func TestARunPlannedWithoutReasonsIsResumedAndFinished(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	f.planned(run, taskA)
	// The plan as an earlier version saved it, which SavePlan now refuses.
	old := task(t, run, taskA)
	old.Plan.Tests[1].WhyNotDomain = ""
	require.NoError(t, buildrun.Store{Folder: string(run.Folder)}.SaveTask(old))

	again := f.start()
	require.Equal(t, run.ID, again.ID)
	require.NotEmpty(t, task(t, again, taskA).Plan.Check(scenarios))
	f.beginBuild(again, taskA)
	require.NoError(t, task(t, again, taskA).RecordBrief(passed("b1")))
	require.NoError(t, task(t, again, taskA).RecordBrief(passed("b2")))
	f.finish(again, taskA, buildrun.CodeReview{})
	got, list := f.end(again)
	assert.True(t, got.Finished)
	assert.Contains(t, list, "Planned tests: 1 in the domain, 1 in commands, 0 over a whole journey.\n")
}

// ---- the run log ----

// agent is a made-up agent of a pass: it used tokens of each kind for a
// minute, unless it has no transcript.
type agent struct {
	id, label string
	minute    int
	tokens    int // 0 for no transcript
}

func pass(t *testing.T, dir string, agents ...agent) string {
	t.Helper()
	var journal strings.Builder
	for _, a := range agents {
		fmt.Fprintf(&journal, `{"type":"started","agentId":%q,"label":%q}`+"\n", a.id, a.label)
		if a.tokens == 0 {
			continue
		}
		line := func(second int) string {
			return fmt.Sprintf(`{"type":"assistant","timestamp":"2026-11-22T11:%02d:%02dZ","message":{"id":"m","usage":{"input_tokens":%d,"cache_creation_input_tokens":%[3]d,"cache_read_input_tokens":%[3]d,"output_tokens":%[3]d}}}`+"\n", a.minute, second, a.tokens)
		}
		require.NoError(t, os.WriteFile(filepath.Join(dir, "agent-"+a.id+".jsonl"), []byte(line(0)+strings.Replace(line(0), ":00Z", ":30Z", 1)), 0o644))
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "journal.jsonl"), []byte(journal.String()), 0o644))
	return dir
}

func logged(t *testing.T, run *buildrun.Run) []buildrun.LogLine {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(string(run.Folder), "log.jsonl"))
	require.NoError(t, err)
	var lines []buildrun.LogLine
	for _, text := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var l buildrun.LogLine
		if text != "" && json.Unmarshal([]byte(text), &l) == nil {
			lines = append(lines, l)
		}
	}
	return lines
}

func TestEndingLogsALineForEachAgent(t *testing.T) {
	f := newFixture(t, nil)
	run := f.start()
	dir := pass(t, t.TempDir(),
		agent{"a1", "plan: task_aaaaaa", 0, 1},
		agent{"a2", "review plan: task_aaaaaa", 1, 2},
		agent{"a3", "build: task_aaaaaa/b1", 2, 3},
		agent{"a4", "build: task_aaaaaa/b2", 2, 0},
		agent{"a5", "mason", 3, 4},
		agent{"a6", "something new", 4, 5},
	)
	require.NoError(t, run.LogPass(buildrun.Path(dir)))
	require.NoError(t, run.LogPass(buildrun.Path(dir+"/")))
	require.NoError(t, run.LogPass("/gone"))
	assert.Equal(t, []buildrun.Path{buildrun.Path(dir), "/gone"}, f.reload(run).Passes)

	got, _ := f.end(run)
	assert.Equal(t, []buildrun.Path{"/gone"}, got.MissingPasses)
	lines := logged(t, run)
	require.Len(t, lines, 6)
	first, last := time.Date(2026, 11, 22, 11, 2, 0, 0, time.UTC), time.Date(2026, 11, 22, 11, 2, 30, 0, time.UTC)
	assert.Equal(t, buildrun.LogLine{
		Agent: "a3", Pass: buildrun.Path(dir), Part: "build", Task: taskA, Brief: "b1", Available: true, Turns: 1,
		Tokens: transcripts.Tokens{Input: 3, CacheCreation: 3, CacheRead: 3, Output: 3}, Started: &first, Ended: &last,
	}, lines[2])
	assert.False(t, lines[3].Available)
	assert.Equal(t, "something new", lines[5].Part)
	assert.Equal(t, buildrun.StatsAgents{Thinking: 5, Bookkeeping: 1, NotAvailable: 1}, got.Stats.Agents)
	assert.Equal(t, 60, got.Stats.Tokens.Total)
	// From the pass's first line to its last, 11:00:00 to 11:04:30.
	assert.Equal(t, 4.5, got.Stats.Minutes)

	// Ending again adds nothing; an agent that was still running is updated,
	// and one whose transcript has since gone keeps its use.
	pass(t, dir, agent{"a1", "plan: task_aaaaaa", 0, 7}, agent{"a4", "build: task_aaaaaa/b2", 2, 1})
	require.NoError(t, os.Remove(filepath.Join(dir, "agent-a2.jsonl")))
	got, _ = f.end(run)
	lines = logged(t, run)
	require.Len(t, lines, 6)
	assert.Equal(t, 7, lines[0].Tokens.Input)
	assert.True(t, lines[1].Available)
	assert.True(t, lines[3].Available)
	assert.Equal(t, 88, got.Stats.Tokens.Total)
}

func TestALongLogWrittenOverEarlierPassesCountsEveryLine(t *testing.T) {
	f := newFixture(t, nil)
	run := f.start()
	var log strings.Builder
	for i := range 120 {
		fmt.Fprintf(&log, `{"agent":"a%d","pass":"/p%d","part":"build","available":true,"turns":1,"tokens":{"input":1,"cacheCreation":2,"cacheRead":3,"output":4},"note":%q}`+"\n", i, i%3, strings.Repeat("x", 3000))
	}
	require.Greater(t, log.Len(), 320<<10)
	log.WriteString("not a line we know\n")
	path := filepath.Join(string(run.Folder), "log.jsonl")
	require.NoError(t, os.WriteFile(path, []byte(log.String()), 0o644))

	got, _ := f.end(run)
	assert.Equal(t, 1200, got.Stats.Tokens.Total)
	assert.Equal(t, 120, got.Stats.Agents.Thinking)
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, log.String(), string(after), "lines are kept as they are")
}

func TestARunWithNoLogEndsWithTotalsOfZero(t *testing.T) {
	f := newFixture(t, nil)
	got, _ := f.end(f.start())
	assert.Zero(t, got.Stats.Tokens.Total)
	assert.Zero(t, got.Stats.Agents)
	assert.Nil(t, got.Stats.FirstTimeShare)
	assert.Zero(t, got.Stats.Briefs)
	assert.Equal(t, time.Date(2026, 11, 22, 10, 30, 0, 0, time.UTC), got.Stats.StartedAt)
	assert.Equal(t, endedNow, got.Stats.EndedAt)
	assert.False(t, got.Finished, "a run with no tasks isn't over")
}

// ---- stats ----

func statsFile(t *testing.T, f *fixture) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.ws.Root, ".loremason", "build-stats.jsonl"))
	require.NoError(t, err)
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func TestARunLeavesOneLineOfStats(t *testing.T) {
	f := newFixture(t, nil)
	stats := filepath.Join(f.ws.Root, ".loremason", "build-stats.jsonl")
	require.NoError(t, os.WriteFile(stats, []byte("another's line\n"+`{"run":"other"}`+"\n"), 0o644))
	run := f.started(taskA, taskC)
	// Four briefs, one of which fails before it passes.
	p := plan()
	p.Briefs = append(p.Briefs, buildrun.Brief{ID: "b3", Wave: 2, Test: "t"}, buildrun.Brief{ID: "b4", Wave: 2, Test: "t"})
	f.begin(run, taskA)
	_, err := run.SavePlan(f.ws.Load(), taskA, p)
	require.NoError(t, err)
	f.beginBuild(run, taskA)
	ts := task(t, run, taskA)
	require.NoError(t, ts.RecordBrief(buildrun.BriefResult{Brief: "b1", Tries: 1}))
	require.NoError(t, ts.RecordBrief(buildrun.BriefResult{Brief: "b1", Tries: 2, Passed: true}))
	for _, id := range []buildrun.BriefID{"b2", "b3", "b4"} {
		require.NoError(t, ts.RecordBrief(passed(id)))
	}
	f.finish(run, taskA, buildrun.CodeReview{Findings: 3})
	f.begin(run, taskC)
	_, err = run.StopTask(f.git, taskC, buildrun.PastScope, "", nil)
	require.NoError(t, err)

	got, _ := f.end(run)
	require.NotNil(t, got.Stats.FirstTimeShare)
	assert.Equal(t, 0.75, *got.Stats.FirstTimeShare)
	assert.Equal(t, 4, got.Stats.Briefs)
	assert.Equal(t, 3, got.Stats.BriefsFirstTime)
	assert.Equal(t, 3, got.Stats.CodeReviewFindings)
	assert.Equal(t, 1, got.Stats.Stops)
	assert.Equal(t, buildrun.Version("test"), got.Stats.Loremason)

	lines := statsFile(t, f)
	require.Len(t, lines, 3)
	assert.Equal(t, []string{"another's line", `{"run":"other"}`}, lines[:2])
	var line map[string]any
	require.NoError(t, json.Unmarshal([]byte(lines[2]), &line))
	for _, field := range []string{"run", "prd", "product", "loremason", "startedAt", "endedAt", "minutes", "tokens", "agents", "tasks", "briefs", "briefsFirstTime", "firstTimeShare", "codeReviewFindings", "stops"} {
		assert.Contains(t, line, field)
	}
	assert.Contains(t, line["tokens"], "total")
	assert.Contains(t, line["tokens"], "cacheRead")
	ignored, err := os.ReadFile(filepath.Join(f.ws.Root, ".loremason", ".gitignore"))
	require.NoError(t, err)
	assert.Contains(t, string(ignored), "build-stats.jsonl\n")

	// Taken up again and ended again, it still has one line, with the later
	// numbers.
	again := f.start()
	f.begin(again, taskC)
	_, err = again.SavePlan(f.ws.Load(), taskC, plan())
	require.NoError(t, err)
	f.beginBuild(again, taskC)
	require.NoError(t, task(t, again, taskC).RecordBrief(passed("b1")))
	f.end(again)
	lines = statsFile(t, f)
	require.Len(t, lines, 3)
	assert.Contains(t, lines[2], `"briefs":5,"briefsFirstTime":4`)
}

func TestABriefThatFailedBeforeARunWasStartedAgainIsntFirstTime(t *testing.T) {
	ts := stateIn(t, buildrun.Building)
	require.NoError(t, ts.RecordBrief(buildrun.BriefResult{Brief: "b1", Tries: 2}))
	require.NoError(t, ts.Resume())
	require.NoError(t, ts.RecordBrief(passed("b1")))
	assert.Equal(t, []buildrun.BriefID{"b1"}, ts.Retried)
}

func TestTheListShowsEveryProposedDecisionOnThePRD(t *testing.T) {
	requirement := func(id, prd string) string {
		return "---\nid: " + id + "\nstatement: It works.\npart_of: [" + prd + "]\ncreated: 2026-11-22\n---\n"
	}
	decision := func(id, status, requirement string) string {
		return "---\nid: " + id + "\ntitle: Choice " + id + "\nstatus: " + status + "\nbears_on: [" + requirement + "]\ncreated: 2026-11-22\n---\n\nText.\n"
	}
	f := newFixture(t, map[string]string{
		"prd/prd_zzzzzz.md":         strings.Replace(prdRecord("accepted"), prdID, "prd_zzzzzz", 1),
		"requirement/req_aaaaaa.md": requirement("req_aaaaaa", prdID),
		"requirement/req_bbbbbb.md": requirement("req_bbbbbb", "prd_zzzzzz"),
		"decision/dec_aaaaaa.md":    decision("dec_aaaaaa", "proposed", "req_aaaaaa"),
		"decision/dec_bbbbbb.md":    decision("dec_bbbbbb", "rejected", "req_aaaaaa"),
		"decision/dec_cccccc.md":    decision("dec_cccccc", "proposed", "req_bbbbbb"),
	})
	run := f.started(taskA)
	f.build(run, taskA, plan())
	f.finish(run, taskA, buildrun.CodeReview{})
	_, list := f.end(run)
	assert.Contains(t, list, "## Decisions to make\n\n- Choice dec_aaaaaa (dec_aaaaaa)\n")
	assert.NotContains(t, list, "dec_bbbbbb")
	assert.NotContains(t, list, "dec_cccccc")
	assert.NotContains(t, list, "Nothing was left open")
}

func TestASlowTestFailureTheReviewLeftOpenIsListedOnce(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	f.build(run, taskA, plan())
	f.finish(run, taskA, buildrun.CodeReview{Findings: 1, Open: []buildrun.OpenItem{item(buildrun.FromSlowTests, "won't fix")}},
		item(buildrun.FromSlowTests, "the slow tests failed"), item(buildrun.FromBrief, "other"))
	assert.Equal(t, []buildrun.OpenItem{item(buildrun.FromBrief, "other")}, task(t, run, taskA).OpenItems)
}
