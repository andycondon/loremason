package buildrun_test

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/workspace"
	"github.com/andycondon/loremason/packs/foreman/buildrun"
	"github.com/andycondon/loremason/packs/foreman/toolset"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// shell is a fake of what runs a check's commands: each command of cmds does
// what it says in the folder it is run in, and the others pass silently.
type shell struct {
	cmds map[toolset.Command]func(dir buildrun.Path) (string, error)
	ran  []toolset.Command
}

type shellRun struct {
	s   *shell
	dir buildrun.Path
	out io.Writer
}

func (s *shell) make(dir buildrun.Path, out io.Writer) toolset.Runner { return shellRun{s, dir, out} }

func (r shellRun) Run(ctx context.Context, c toolset.Command) error {
	r.s.ran = append(r.s.ran, c)
	if c == "hang" || strings.HasSuffix(string(c), "\nhang") {
		<-ctx.Done()
		return ctx.Err()
	}
	do := r.s.cmds[c]
	if do == nil {
		return nil
	}
	out, err := do(r.dir)
	_, _ = io.WriteString(r.out, out)
	return err
}

func fails(output string) func(buildrun.Path) (string, error) {
	return func(buildrun.Path) (string, error) { return output, errors.New("exited: exit status 1") }
}

func prints(output string) func(buildrun.Path) (string, error) {
	return func(buildrun.Path) (string, error) { return output, nil }
}

const kit = `name: kit
files: ["*.k"]
install: kit-install
gate: {format: kit-format, build: kit-build, check: kit-check, api: kit-api, test: kit-test}
fixers: [{name: tidy, run: kit-tidy}]
symbols: kit-symbols
lookup: kit-lookup
`

func kitTools(t *testing.T, names ...string) toolset.Product {
	t.Helper()
	var all []toolset.Toolset
	var uses []workspace.ToolsetUse
	for _, n := range names {
		ts, err := toolset.Parse([]byte(strings.ReplaceAll(kit, "kit", n)))
		require.NoError(t, err)
		if n == "other" {
			ts.Files = []string{"*.o"}
		}
		all = append(all, ts)
		uses = append(uses, workspace.ToolsetUse{Toolset: n, Paths: []string{"."}})
	}
	c, err := toolset.NewCatalogue(all...)
	require.NoError(t, err)
	p, err := toolset.ForProduct("app", uses, c)
	require.NoError(t, err)
	return p
}

// building is a run whose task A is building a plan of one wave: b1, which
// changes a.k, and b2, which changes b.k.
type building struct {
	*fixture
	run   *buildrun.Run
	shell *shell
}

func newBuilding(t *testing.T, change func(*buildrun.Plan)) *building {
	t.Helper()
	f := newFixture(t, nil)
	run := f.started(taskA)
	f.begin(run, taskA)
	p := plan()
	p.Briefs[0].Files, p.Briefs[0].Test = []buildrun.Path{"a.k"}, "test a"
	p.Briefs[1].Files, p.Briefs[1].Test = []buildrun.Path{"b.k"}, "test b"
	if change != nil {
		change(p)
	}
	_, err := run.SavePlan(f.ws.Load(), taskA, p)
	require.NoError(t, err)
	f.beginBuild(run, taskA)
	return &building{fixture: f, run: run, shell: &shell{cmds: map[toolset.Command]func(buildrun.Path) (string, error){}}}
}

// commit is an implementer's commit for a brief of task A.
func (b *building) commit(brief string, files map[string]string) buildrun.Commit {
	for name, content := range files {
		b.git.Write(b.run.Worktree, name, content)
	}
	return b.git.Commit(b.run.Worktree, "work\n\nBrief: "+string(taskA)+"/"+brief+"\n")
}

func (b *building) checker() buildrun.Checker {
	return buildrun.Checker{Git: b.git, Shell: b.shell.make}
}

func (b *building) check(tools toolset.Product, reports ...buildrun.ImplementerReport) (int, map[buildrun.BriefID]buildrun.BriefResult) {
	b.t.Helper()
	at := b.nextCheck()
	_, results, err := b.run.CheckWave(context.Background(), b.checker(), tools, taskA, at, reports)
	require.NoError(b.t, err)
	by := map[buildrun.BriefID]buildrun.BriefResult{}
	for _, r := range results {
		by[r.Brief] = r
	}
	assert.Len(b.t, b.git.Checkouts(), 2, "the repository and the run's worktree: no checkout left")
	return at.Wave, by
}

// nextCheck names the check a workflow would ask for: the lowest wave left,
// and the next try of its briefs.
func (b *building) nextCheck() buildrun.WaveTry {
	b.t.Helper()
	ts := task(b.t, b.run, taskA)
	var at buildrun.WaveTry
	for _, brief := range ts.Remaining() {
		if at.Wave == 0 || brief.Wave < at.Wave {
			at = buildrun.WaveTry{Wave: brief.Wave, Try: 1}
		}
	}
	for _, r := range ts.Briefs {
		for _, brief := range ts.Remaining() {
			if brief.ID == r.Brief && brief.Wave == at.Wave {
				at.Try = max(at.Try, r.Tries+1)
			}
		}
	}
	return at
}

// ---- check-wave ----

func TestAWaveWithOneFailingBrief(t *testing.T) {
	b := newBuilding(t, nil)
	first := b.commit("b1", map[string]string{"a.k": "1"})
	b.commit("b2", map[string]string{"b.k": "1"})
	b.shell.cmds["test b"] = fails("b.k:1: wrong")
	wave, got := b.check(toolset.Product{})
	assert.Equal(t, 1, wave)
	assert.Equal(t, buildrun.BriefResult{Brief: "b1", Tries: 1, Passed: true, Commits: []buildrun.Commit{first}}, got["b1"])
	assert.False(t, got["b2"].Passed)
	assert.Equal(t, "test failed:\nb.k:1: wrong", got["b2"].Failure)
	assert.Equal(t, []buildrun.BriefResult{got["b1"], got["b2"]}, task(t, b.reload(b.run), taskA).Briefs)

	// The second try is the last, and only the failed brief is checked; the
	// other's kept result is shown beside it.
	kept := got["b1"]
	_, got = b.check(toolset.Product{})
	assert.Equal(t, kept, got["b1"])
	assert.Equal(t, 2, got["b2"].Tries)
	assert.Equal(t, buildrun.InReview, task(t, b.run, taskA).Status)
}

func TestABriefThatChangedAFileOutsideItsPlanPasses(t *testing.T) {
	b := newBuilding(t, nil)
	b.commit("b1", map[string]string{"a.k": "1", "elsewhere.k": "1"})
	b.commit("b2", map[string]string{"b.k": "1"})
	_, got := b.check(kitTools(t, "kit"))
	assert.True(t, got["b1"].Passed, got["b1"].Failure)
}

func TestABriefWithNoCommit(t *testing.T) {
	b := newBuilding(t, nil)
	_, got := b.check(kitTools(t, "kit"), buildrun.ImplementerReport{Brief: "b1", PlanMisfit: "no such type"})
	assert.False(t, got["b1"].Passed)
	assert.Contains(t, got["b1"].Failure, "it left no commit")
	assert.Contains(t, got["b1"].Failure, "Brief: task_aaaaaa/b1")
	assert.Equal(t, "no such type", got["b1"].PlanMisfit)
	assert.Empty(t, b.shell.ran)
}

func TestABriefWithNoCommitNamesTheCommitItsLogIsReadFrom(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	f.begin(run, taskA)
	_, err := run.SavePlan(f.ws.Load(), taskA, plan())
	require.NoError(t, err)
	f.git.Write(run.Worktree, "other.k", "committed after the planning began")
	f.git.Commit(run.Worktree, "work")
	f.beginBuild(run, taskA)
	ts := task(t, run, taskA)
	require.NotEqual(t, ts.StartCommit, ts.BuildCommit)

	checker := buildrun.Checker{Git: f.git, Shell: (&shell{}).make}
	_, got, err := run.CheckWave(context.Background(), checker, kitTools(t, "kit"), taskA, buildrun.WaveTry{Wave: 1, Try: 1}, nil)
	require.NoError(t, err)
	require.NotEmpty(t, got)
	assert.Contains(t, got[0].Failure, "none since "+string(ts.BuildCommit)+" ")
	assert.NotContains(t, got[0].Failure, string(ts.StartCommit))
}

func TestAFixersChangesToABriefsOwnFilesAreCommitted(t *testing.T) {
	b := newBuilding(t, nil)
	b.commit("b1", map[string]string{"a.k": "messy"})
	b.commit("b2", map[string]string{"b.k": "tidy"})
	b.git.Write(b.run.Worktree, "unfinished.k", "another's")
	b.shell.cmds["kit-tidy"] = func(dir buildrun.Path) (string, error) {
		b.git.Write(dir, "a.k", "tidy")
		b.git.Write(dir, "stray.k", "not the brief's")
		return "", nil
	}
	b.shell.cmds["kit-format"] = func(dir buildrun.Path) (string, error) {
		if got, _ := b.git.Read(dir, "a.k"); got != "tidy" {
			return "a.k needs tidying", errors.New("exit 1")
		}
		if _, stray := b.git.Read(dir, "stray.k"); stray {
			return "stray.k left", errors.New("exit 1")
		}
		return "", nil
	}
	_, got := b.check(kitTools(t, "kit"))
	require.True(t, got["b1"].Passed, got["b1"].Failure)
	require.True(t, got["b2"].Passed, got["b2"].Failure)
	require.Len(t, got["b1"].Commits, 2)
	assert.Len(t, got["b2"].Commits, 1, "nothing of b2's to fix")

	log, err := b.git.Log(b.run.Worktree, task(t, b.run, taskA).StartCommit)
	require.NoError(t, err)
	assert.Equal(t, got["b1"].Commits[1], log[len(log)-1].Commit)
	assert.Contains(t, log[len(log)-1].Message, "\nBrief: task_aaaaaa/b1\n")
	content, _ := b.git.Read(b.run.Worktree, "a.k")
	assert.Equal(t, "tidy", content)
	_, there := b.git.Read(b.run.Worktree, "unfinished.k")
	assert.True(t, there, "uncommitted work is kept")
	// Format, build, static check, then the brief's own test: not the
	// toolset's suite or its symbol table.
	assert.Equal(t, []toolset.Command{"kit-tidy", "kit-format", "kit-build", "kit-check", "test a", "kit-tidy", "kit-format", "kit-build", "kit-check", "test b"}, b.shell.ran)
}

func TestAnotherBriefsUncommittedWorkDoesntCount(t *testing.T) {
	b := newBuilding(t, nil)
	b.commit("b1", map[string]string{"a.k": "1"})
	b.git.Write(b.run.Worktree, "b.k", "half done")
	b.shell.cmds["test a"] = func(dir buildrun.Path) (string, error) {
		assert.NotEqual(t, b.run.Worktree, dir)
		if _, there := b.git.Read(dir, "b.k"); there {
			return "b.k is broken", errors.New("exit 1")
		}
		return "", nil
	}
	_, got := b.check(toolset.Product{})
	assert.True(t, got["b1"].Passed, got["b1"].Failure)
}

func TestAGateFailureNamingOnlyAnotherBriefsFileIsLeftToTheSuite(t *testing.T) {
	b := newBuilding(t, nil)
	b.commit("b1", map[string]string{"a.k": "1"})
	b.commit("b2", map[string]string{"b.k": "1"})
	b.shell.cmds["kit-build"] = fails("b.k:1: broken")
	_, got := b.check(kitTools(t, "kit"))
	assert.True(t, got["b1"].Passed, got["b1"].Failure)
	assert.Equal(t, "build failed:\nb.k:1: broken", got["b2"].Failure)
}

// checkOnly is the kit toolset with a check and no other step.
func checkOnly(t *testing.T) toolset.Product {
	t.Helper()
	ts, err := toolset.Parse([]byte("name: kit\nfiles: ['*.k']\ninstall: kit-install\ngate: {check: kit-check}\n"))
	require.NoError(t, err)
	c, err := toolset.NewCatalogue(ts)
	require.NoError(t, err)
	p, err := toolset.ForProduct("app", []workspace.ToolsetUse{{Toolset: "kit", Paths: []string{"."}}}, c)
	require.NoError(t, err)
	return p
}

func oneBrief(p *buildrun.Plan) { p.Briefs = p.Briefs[:1] }

func TestAToolsetWithOnlyACheckRunsItAndTheBriefsTest(t *testing.T) {
	b := newBuilding(t, oneBrief)
	b.commit("b1", map[string]string{"a.k": "1"})
	_, got := b.check(checkOnly(t))
	assert.True(t, got["b1"].Passed, got["b1"].Failure)
	assert.Equal(t, []toolset.Command{"kit-check", "test a"}, b.shell.ran)
}

func TestAToolsetWithOnlyACheckStillFailsABrief(t *testing.T) {
	b := newBuilding(t, oneBrief)
	b.commit("b1", map[string]string{"a.k": "1"})
	b.shell.cmds["kit-check"] = fails("a.k:1: odd")
	_, got := b.check(checkOnly(t))
	assert.False(t, got["b1"].Passed)
	assert.Equal(t, "check failed:\na.k:1: odd", got["b1"].Failure)
}

// warningKit is the kit toolset with its check marked as one that only warns.
func warningKit(t *testing.T) toolset.Product {
	t.Helper()
	ts, err := toolset.Parse([]byte(kit + "check_warn_only: true\n"))
	require.NoError(t, err)
	c, err := toolset.NewCatalogue(ts)
	require.NoError(t, err)
	p, err := toolset.ForProduct("app", []workspace.ToolsetUse{{Toolset: "kit", Paths: []string{"."}}}, c)
	require.NoError(t, err)
	return p
}

// A check that only warns finds something.
func TestACheckThatOnlyWarnsDoesntFailABrief(t *testing.T) {
	b := newBuilding(t, nil)
	b.commit("b1", map[string]string{"a.k": "1"})
	b.commit("b2", map[string]string{"b.k": "1"})
	b.shell.cmds["kit-check"] = fails("a.k:1: odd")
	_, got := b.check(warningKit(t))
	assert.True(t, got["b1"].Passed, got["b1"].Failure)
	assert.Empty(t, got["b1"].Failure)
	assert.Equal(t, "check failed:\na.k:1: odd", got["b1"].Warning)
	assert.Contains(t, b.shell.ran, toolset.Command("test a"))
	// The finding names only b1's file.
	assert.Empty(t, got["b2"].Warning)
	assert.Equal(t, []buildrun.BriefResult{got["b1"], got["b2"]}, task(t, b.reload(b.run), taskA).Briefs)
}

// A check that isn't marked finds something.
func TestACheckThatIsntMarkedFailsABrief(t *testing.T) {
	b := newBuilding(t, nil)
	b.commit("b1", map[string]string{"a.k": "1"})
	b.commit("b2", map[string]string{"b.k": "1"})
	b.shell.cmds["kit-check"] = fails("a.k:1: odd")
	_, got := b.check(kitTools(t, "kit"))
	assert.False(t, got["b1"].Passed)
	assert.Equal(t, "check failed:\na.k:1: odd", got["b1"].Failure)
	assert.Empty(t, got["b1"].Warning)
}

// Another step fails beside a check that only warns.
func TestABriefsTestStillFailsItBesideACheckThatOnlyWarns(t *testing.T) {
	b := newBuilding(t, nil)
	b.commit("b1", map[string]string{"a.k": "1"})
	b.commit("b2", map[string]string{"b.k": "1"})
	b.shell.cmds["kit-check"] = fails("a.k:1: odd")
	b.shell.cmds["test a"] = fails("a.k:2: wrong")
	_, got := b.check(warningKit(t))
	assert.False(t, got["b1"].Passed)
	assert.Equal(t, "test failed:\na.k:2: wrong", got["b1"].Failure)
	assert.Equal(t, "check failed:\na.k:1: odd", got["b1"].Warning)
}

func TestACheckThatOnlyWarnsAndCantBeRunIsAWarning(t *testing.T) {
	b := newBuilding(t, nil)
	b.commit("b1", map[string]string{"a.k": "1"})
	b.commit("b2", map[string]string{"b.k": "1"})
	b.shell.cmds["kit-check"] = fails("")
	_, got := b.check(warningKit(t))
	assert.True(t, got["b1"].Passed, got["b1"].Failure)
	assert.Equal(t, "check failed:\nexited: exit status 1", got["b1"].Warning)
}

// A brief's test command passes, but the test it names isn't in the code.
func TestABriefWhoseTestCommandRunsNoTestFails(t *testing.T) {
	ts, err := toolset.Parse([]byte(kit + "no_tests: {none: '^none', some: '^ran'}\n"))
	require.NoError(t, err)
	c, err := toolset.NewCatalogue(ts)
	require.NoError(t, err)
	tools, err := toolset.ForProduct("app", []workspace.ToolsetUse{{Toolset: "kit", Paths: []string{"."}}}, c)
	require.NoError(t, err)
	b := newBuilding(t, nil)
	b.commit("b1", map[string]string{"a.k": "1"})
	b.commit("b2", map[string]string{"b.k": "1"})
	b.shell.cmds["test a"] = prints("none in a\n")
	b.shell.cmds["test b"] = prints("none in a\nran 1 in b\n")

	_, got := b.check(tools)

	assert.False(t, got["b1"].Passed)
	assert.Equal(t, "test failed:\nnone in a\nNo test ran, so nothing is proven. Is the test committed, under the name the command gives?", got["b1"].Failure)
	assert.True(t, got["b2"].Passed, got["b2"].Failure)
}

func TestOnlyABriefsOwnTestRunsWhereNoToolsetCoversItsFiles(t *testing.T) {
	b := newBuilding(t, func(p *buildrun.Plan) {
		p.Briefs = p.Briefs[:1]
		p.Briefs[0].Files = []buildrun.Path{"notes.md"}
	})
	b.commit("b1", map[string]string{"notes.md": "1"})
	_, got := b.check(kitTools(t, "kit"))
	assert.True(t, got["b1"].Passed)
	assert.Equal(t, []toolset.Command{"test a"}, b.shell.ran)
}

func TestTheMarkdownToolsetsDocsCheckOnlyWarnsABrief(t *testing.T) {
	c, err := toolset.Shipped()
	require.NoError(t, err)
	tools, err := toolset.ForProduct("app", []workspace.ToolsetUse{{Toolset: "markdown", Paths: []string{"."}}}, c)
	require.NoError(t, err)
	b := newBuilding(t, func(p *buildrun.Plan) {
		p.Briefs = p.Briefs[:1]
		p.Briefs[0].Files = []buildrun.Path{"notes.md"}
	})
	b.commit("b1", map[string]string{"notes.md": "1"})
	b.shell.cmds["foreman docs check"] = fails("notes.md:1: broken link")

	_, got := b.check(tools)

	assert.True(t, got["b1"].Passed, got["b1"].Failure)
	assert.Empty(t, got["b1"].Failure)
	assert.Equal(t, "check failed:\nnotes.md:1: broken link", got["b1"].Warning)
	assert.Contains(t, b.shell.ran, toolset.Command("test a"))
}

func TestABriefWithPagesAndCodeRunsOnlyTheCodesToolset(t *testing.T) {
	c, err := toolset.Shipped()
	require.NoError(t, err)
	tools, err := toolset.ForProduct("app", []workspace.ToolsetUse{
		{Toolset: "go", Paths: []string{"."}},
		{Toolset: "markdown", Paths: []string{"."}},
	}, c)
	require.NoError(t, err)
	code, ok := c.Lookup("go")
	require.True(t, ok)
	var want []toolset.Command
	for _, name := range []string{"gofmt", "tidy", "format", "build", "check"} {
		tool, ok := code.Tool(name)
		require.True(t, ok, name)
		want = append(want, tool.Command)
	}
	b := newBuilding(t, func(p *buildrun.Plan) {
		p.Briefs = p.Briefs[:1]
		p.Briefs[0].Files = []buildrun.Path{"a.go", "notes.md"}
	})
	b.commit("b1", map[string]string{"a.go": "1", "notes.md": "1"})

	_, got := b.check(tools)

	assert.True(t, got["b1"].Passed, got["b1"].Failure)
	assert.Equal(t, append(want, "test a"), b.shell.ran)
}

func TestABriefSpanningTwoToolsetsFails(t *testing.T) {
	b := newBuilding(t, func(p *buildrun.Plan) {
		p.Briefs = p.Briefs[:1]
		p.Briefs[0].Files = []buildrun.Path{"a.k", "a.o"}
	})
	b.commit("b1", map[string]string{"a.k": "1"})
	_, got := b.check(kitTools(t, "kit", "other"))
	assert.False(t, got["b1"].Passed)
	assert.Contains(t, got["b1"].Failure, "2 toolsets cover these files: kit covers a.k; other covers a.o")
}

func TestAWaveIsTheLowestLeftAndKeepsTheEndOfAFailure(t *testing.T) {
	b := newBuilding(t, func(p *buildrun.Plan) { p.Briefs[0].Wave = 2 })
	b.commit("b2", map[string]string{"b.k": "1"})
	b.shell.cmds["test b"] = fails(strings.Repeat("x", 20000) + "the end")
	wave, got := b.check(toolset.Product{})
	assert.Equal(t, 1, wave)
	assert.Len(t, got, 1)
	assert.Less(t, len(got["b2"].Failure), 8300)
	assert.True(t, strings.HasSuffix(got["b2"].Failure, "the end"))
}

func TestAReviewsFixesAreCheckedToo(t *testing.T) {
	b := newBuilding(t, nil)
	b.commit("b1", map[string]string{"a.k": "1"})
	b.commit("b2", map[string]string{"b.k": "1"})
	b.check(toolset.Product{})
	_, err := b.run.SaveReview(taskA, buildrun.CodeReview{Findings: 1, Fixes: []buildrun.Brief{{ID: "f1", Wave: 1, Test: "test a"}}})
	require.NoError(t, err)
	b.commit("f1", map[string]string{"a.k": "2"})
	_, got := b.check(toolset.Product{})
	assert.True(t, got["f1"].Passed)
	_, _, err = b.run.CheckWave(context.Background(), b.checker(), toolset.Product{}, taskA, buildrun.WaveTry{Wave: 2, Try: 1}, nil)
	assert.ErrorContains(t, err, "it has no wave 2 to build")
}

func TestCheckingAWaveAgainChangesNothing(t *testing.T) {
	b := newBuilding(t, nil)
	b.commit("b1", map[string]string{"a.k": "1"})
	b.commit("b2", map[string]string{"b.k": "1"})
	b.shell.cmds["test b"] = fails("no")
	at := buildrun.WaveTry{Wave: 1, Try: 1}
	checkAt := func(at buildrun.WaveTry) []buildrun.BriefResult {
		_, results, err := b.run.CheckWave(context.Background(), b.checker(), toolset.Product{}, taskA, at, nil)
		require.NoError(t, err)
		return results
	}
	first := checkAt(at)
	ran := 0
	b.shell.cmds["test a"] = func(buildrun.Path) (string, error) { ran++; return "", nil }
	b.shell.cmds["test b"] = b.shell.cmds["test a"]
	assert.Equal(t, first, checkAt(at))
	assert.Zero(t, ran)

	// The second try checks only the brief that failed, and then the wave is
	// done: asking again shows the kept results.
	second := checkAt(buildrun.WaveTry{Wave: 1, Try: 2})
	assert.Equal(t, 1, ran)
	require.Len(t, second, 2)
	assert.Equal(t, 2, second[1].Tries)
	assert.Equal(t, second, checkAt(at))
	assert.Equal(t, second, checkAt(buildrun.WaveTry{Wave: 1, Try: 2}))
	assert.Equal(t, 1, ran)
}

func TestACheckCutOffBetweenBriefsChecksOnlyTheRest(t *testing.T) {
	b := newBuilding(t, nil)
	b.commit("b1", map[string]string{"a.k": "1"})
	b.commit("b2", map[string]string{"b.k": "1"})
	ctx, cancel := context.WithCancel(context.Background())
	b.shell.cmds["test b"] = func(buildrun.Path) (string, error) {
		cancel()
		return "", context.Canceled
	}
	at := buildrun.WaveTry{Wave: 1, Try: 1}
	_, _, err := b.run.CheckWave(ctx, b.checker(), toolset.Product{}, taskA, at, nil)
	require.ErrorIs(t, err, context.Canceled)
	delete(b.shell.cmds, "test b")
	run := b.reload(b.run)
	_, results, err := run.CheckWave(context.Background(), b.checker(), toolset.Product{}, taskA, at, nil)
	require.NoError(t, err)
	require.Len(t, results, 2)
	assert.Equal(t, []int{1, 1}, []int{results[0].Tries, results[1].Tries})
	assert.True(t, results[1].Passed)
}

func TestAnInterruptedCheckRecordsNothingAndLeavesNoCheckout(t *testing.T) {
	b := newBuilding(t, nil)
	b.commit("b1", map[string]string{"a.k": "1"})
	ctx, cancel := context.WithCancel(context.Background())
	b.shell.cmds["test a"] = func(buildrun.Path) (string, error) {
		cancel()
		return "", context.Canceled
	}
	_, _, err := b.run.CheckWave(ctx, b.checker(), toolset.Product{}, taskA, buildrun.WaveTry{Wave: 1, Try: 1}, nil)
	assert.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, task(t, b.reload(b.run), taskA).Briefs)
	assert.Len(t, b.git.Checkouts(), 2)
	left, err := filepath.Glob(string(b.run.Worktree) + "-check-*")
	require.NoError(t, err)
	assert.Empty(t, left)
}

// ---- check-task ----

func limits(d time.Duration) buildrun.Limits { return buildrun.Limits{Suite: d, Mutation: d, Slow: d} }

// built is a run whose task A has every brief built.
func built(t *testing.T) *building {
	t.Helper()
	b := newBuilding(t, nil)
	b.commit("b1", map[string]string{"a.k": "1"})
	b.commit("b2", map[string]string{"b.k": "1"})
	b.check(toolset.Product{})
	b.shell.ran = nil
	return b
}

func TestCheckingATask(t *testing.T) {
	b := built(t)
	head, err := b.git.Head(b.run.Worktree)
	require.NoError(t, err)
	b.git.Write(b.run.Worktree, "left.k", "x")
	b.shell.cmds["suite"] = func(dir buildrun.Path) (string, error) {
		_, there := b.git.Read(dir, "left.k")
		assert.False(t, there, "a clean checkout")
		return "ok", nil
	}
	b.shell.cmds["slow"] = fails("slow broke")

	ts, slow, err := b.run.CheckTask(context.Background(), b.checker(), toolset.Product{}, taskA, limits(time.Minute))
	require.NoError(t, err)
	assert.Equal(t, &buildrun.SuiteResult{Commit: head, Passed: true}, ts.Suite)
	assert.Equal(t, buildrun.SlowResult{Ran: true, Output: "slow broke"}, slow)
	assert.Equal(t, buildrun.InReview, ts.Status, "a slow failure doesn't stop the task")
	assert.Equal(t, ts.Suite, task(t, b.reload(b.run), taskA).Suite)
	assert.Len(t, b.git.Checkouts(), 2)
}

func TestSlowTestsPastTheirLimitAreStopped(t *testing.T) {
	b := built(t)
	b.run.SlowTests = "hang"
	ts, slow, err := b.run.CheckTask(context.Background(), b.checker(), toolset.Product{}, taskA, buildrun.Limits{Suite: time.Minute, Slow: 10 * time.Millisecond})
	require.NoError(t, err)
	assert.Equal(t, buildrun.SlowResult{Ran: true, Stopped: true}, slow)
	assert.True(t, ts.Suite.Passed, "the suite's own result stands")
}

func TestAFailingSuiteRunsNoSlowTests(t *testing.T) {
	b := built(t)
	b.shell.cmds["suite"] = fails("TestX")
	ts, slow, err := b.run.CheckTask(context.Background(), b.checker(), toolset.Product{}, taskA, limits(time.Minute))
	require.NoError(t, err)
	assert.False(t, ts.Suite.Passed)
	assert.Equal(t, "the full test suite failed:\nTestX", ts.Suite.Failure)
	assert.False(t, slow.Ran)
	assert.Equal(t, []toolset.Command{"suite"}, b.shell.ran)
}

func TestATaskIsntCheckedUntilItsBriefsAreBuilt(t *testing.T) {
	b := newBuilding(t, nil)
	_, _, err := b.run.CheckTask(context.Background(), b.checker(), toolset.Product{}, taskA, limits(time.Minute))
	assert.ErrorContains(t, err, "task_aaaaaa is building: it can't check the task: its briefs aren't all built")
	assert.Empty(t, b.shell.ran)
}

func TestASuitePastItsLimitIsAFailedSuiteThatSaysSo(t *testing.T) {
	b := built(t)
	b.run.Suite = "hang"
	ts, slow, err := b.run.CheckTask(context.Background(), b.checker(), toolset.Product{}, taskA, buildrun.Limits{Suite: 10 * time.Millisecond, Slow: time.Minute})
	require.NoError(t, err)
	assert.False(t, ts.Suite.Passed)
	assert.Contains(t, ts.Suite.Failure, "the full test suite was stopped at its limit of 10ms")
	assert.False(t, slow.Ran)
}

// ---- the mutation test ----

// mutating is the kit toolset with a mutation command, resolved for the
// product as use says.
func mutating(t *testing.T, command string, use workspace.ToolsetUse) toolset.Product {
	t.Helper()
	ts, err := toolset.Parse([]byte(kit + "mutate: " + command + "\n"))
	require.NoError(t, err)
	c, err := toolset.NewCatalogue(ts)
	require.NoError(t, err)
	use.Toolset = "kit"
	p, err := toolset.ForProduct("app", []workspace.ToolsetUse{use}, c)
	require.NoError(t, err)
	return p
}

var everywhere = workspace.ToolsetUse{Paths: []string{"."}}

// mutateFrom is the command that is run: the toolset's, told where task A
// began to be built.
func (b *building) mutateFrom() toolset.Command {
	return toolset.Command("base=" + string(task(b.t, b.run, taskA).BuildCommit) + "\nkit-mutate")
}

func (b *building) checkTask(tools toolset.Product, limit buildrun.Limits) *buildrun.TaskState {
	b.t.Helper()
	ts, _, err := b.run.CheckTask(context.Background(), b.checker(), tools, taskA, limit)
	require.NoError(b.t, err)
	return ts
}

func TestATaskIsMutationTestedOnceAfterItsSuitePasses(t *testing.T) {
	b := built(t)
	tools := mutating(t, "kit-mutate", everywhere)
	mutate := b.mutateFrom()
	b.shell.cmds[mutate] = func(buildrun.Path) (string, error) { return "LIVED a.k:3\n", nil }

	b.shell.cmds["suite"] = fails("TestX")
	assert.Nil(t, b.checkTask(tools, limits(time.Minute)).Mutation, "not on broken code")
	delete(b.shell.cmds, "suite")

	head, err := b.git.Head(b.run.Worktree)
	require.NoError(t, err)
	want := &buildrun.MutationResult{Commit: head, Uncaught: "LIVED a.k:3"}
	assert.Equal(t, want, b.checkTask(tools, limits(time.Minute)).Mutation)
	assert.Equal(t, want, task(t, b.reload(b.run), taskA).Mutation, "saved for the code review")
	assert.Equal(t, []toolset.Command{"suite", "suite", mutate, "slow"}, b.shell.ran)

	b.shell.ran = nil
	b.checkTask(tools, limits(time.Minute))
	assert.Equal(t, []toolset.Command{"suite", "slow"}, b.shell.ran, "the task has had its one")
	ts := task(t, b.run, taskA)
	require.NoError(t, ts.Resume())
	assert.Equal(t, want, ts.Mutation, "kept when the run is taken up again")
}

func TestAReviewedTaskIsntMutationTested(t *testing.T) {
	b := built(t)
	_, err := b.run.SaveReview(taskA, buildrun.CodeReview{})
	require.NoError(t, err)
	assert.Nil(t, b.checkTask(mutating(t, "kit-mutate", everywhere), limits(time.Minute)).Mutation)
}

func TestAMutationTestThatBreaksOrRunsOutOfTimeStopsNothing(t *testing.T) {
	t.Run("breaks", func(t *testing.T) {
		b := built(t)
		b.shell.cmds[b.mutateFrom()] = fails("not found")
		ts := b.checkTask(mutating(t, "kit-mutate", everywhere), limits(time.Minute))
		assert.Equal(t, "the mutation test failed:\nnot found", ts.Mutation.Failure)
		assert.Empty(t, ts.Mutation.Uncaught)
		assert.True(t, ts.Suite.Passed)
		assert.Contains(t, b.shell.ran, toolset.Command("slow"), "the check goes on")
	})
	t.Run("runs out of time", func(t *testing.T) {
		b := built(t)
		ts := b.checkTask(mutating(t, "hang", everywhere), buildrun.Limits{Suite: time.Minute, Mutation: 10 * time.Millisecond, Slow: time.Minute})
		assert.True(t, ts.Mutation.Stopped)
		assert.Empty(t, ts.Mutation.Failure)
		assert.Equal(t, buildrun.InReview, ts.Status)
	})
}

func TestNoMutationTestWithoutACommandForTheTasksFiles(t *testing.T) {
	for name, use := range map[string]workspace.ToolsetUse{
		"the product skips it":     {Paths: []string{"."}, Skip: []string{"mutate"}},
		"the files aren't covered": {Paths: []string{"elsewhere"}},
	} {
		t.Run(name, func(t *testing.T) {
			b := built(t)
			assert.Nil(t, b.checkTask(mutating(t, "kit-mutate", use), limits(time.Minute)).Mutation)
			assert.Equal(t, []toolset.Command{"suite", "slow"}, b.shell.ran)
		})
	}
}

func TestATaskPlannedAheadIsMutationTestedFromItsFirstBrief(t *testing.T) {
	b := newBuilding(t, nil)
	require.NoError(t, b.run.SaveTasks(b.ws.Load(), written(string(taskA), string(taskC))))
	b.begin(b.run, taskC)
	p := plan()
	p.Briefs[0].Files = []buildrun.Path{"c.k"}
	_, err := b.run.SavePlan(b.ws.Load(), taskC, p)
	require.NoError(t, err)

	b.commit("b1", map[string]string{"a.k": "a"})
	ts := task(t, b.run, taskA)
	require.NoError(t, ts.RecordBrief(passed("b1")))
	require.NoError(t, ts.RecordBrief(passed("b2")))
	b.finish(b.run, taskA, buildrun.CodeReview{})

	head, err := b.git.Head(b.run.Worktree)
	require.NoError(t, err)
	b.beginBuild(b.run, taskC)
	require.NotEqual(t, task(t, b.run, taskC).StartCommit, head)

	b.git.Write(b.run.Worktree, "c.k", "c")
	b.git.Commit(b.run.Worktree, "work")
	planned := task(t, b.run, taskC)
	require.NoError(t, planned.RecordBrief(passed("b1")))
	require.NoError(t, planned.RecordBrief(passed("b2")))
	_, _, err = b.run.CheckTask(context.Background(), b.checker(), mutating(t, "kit-mutate", everywhere), taskC, limits(time.Minute))
	require.NoError(t, err)
	assert.Contains(t, b.shell.ran, toolset.Command("base="+string(head)+"\nkit-mutate"))
}

func TestAStateWithNoBuildCommitIsReadFromWherePlanningBegan(t *testing.T) {
	b := built(t)
	ts := task(t, b.run, taskA)
	ts.BuildCommit = ""
	b.checkTask(mutating(t, "kit-mutate", everywhere), limits(time.Minute))
	assert.Contains(t, b.shell.ran, toolset.Command("base="+string(ts.StartCommit)+"\nkit-mutate"))
}

func TestAPlannedTasksWaveIsntChecked(t *testing.T) {
	f := newFixture(t, nil)
	run := f.started(taskA)
	f.begin(run, taskA)
	_, err := run.SavePlan(f.ws.Load(), taskA, plan())
	require.NoError(t, err)
	sh := &shell{}
	checker := buildrun.Checker{Git: f.git, Shell: sh.make}
	_, _, err = run.CheckWave(context.Background(), checker, kitTools(t, "kit"), taskA, buildrun.WaveTry{Wave: 1, Try: 1}, nil)
	assert.EqualError(t, err, "task_aaaaaa is planned, waiting to be built: it can't check a wave")
	assert.Empty(t, sh.ran)
}
