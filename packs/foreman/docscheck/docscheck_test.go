package docscheck_test

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/andycondon/loremason/packs/foreman/docscheck"
	"github.com/andycondon/loremason/packs/foreman/repoprofile"
	"github.com/andycondon/loremason/packs/foreman/toolset"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// result is what the fake shell does for one command.
type result struct {
	output string
	err    error
}

type run struct {
	dir     string
	command toolset.Command
}

// shell is a fake: a command it has no result for passes and prints nothing.
type shell struct {
	results map[toolset.Command]result
	cancel  context.CancelFunc // called during every run, when set
	// cancelOn, when set, limits cancel to the runs of this command.
	cancelOn toolset.Command
	ran      []run
}

type shellRun struct {
	s   *shell
	dir string
	out io.Writer
}

func (s *shell) make(dir string, out io.Writer) toolset.Runner { return shellRun{s, dir, out} }

func (r shellRun) Run(_ context.Context, c toolset.Command) error {
	r.s.ran = append(r.s.ran, run{r.dir, c})
	if r.s.cancel != nil && (r.s.cancelOn == "" || r.s.cancelOn == c) {
		r.s.cancel()
	}
	res := r.s.results[c]
	_, _ = io.WriteString(r.out, res.output)
	return res.err
}

var errExit = errors.New("exited: exit status 1")

func linter(name string) repoprofile.Linter {
	return repoprofile.Linter{Name: name, Run: name + " ."}
}

func check(t *testing.T, s *shell, linters ...repoprofile.Linter) docscheck.Report {
	t.Helper()
	r, err := docscheck.Check(context.Background(), "/repo", repoprofile.Docs{Linters: linters}, s.make)
	require.NoError(t, err)
	return r
}

func TestALinterThatFindsNothingPasses(t *testing.T) {
	s := &shell{results: map[toolset.Command]result{"spell .": {output: "all good\n"}}}
	r := check(t, s, linter("spell"))
	assert.Equal(t, []run{{"/repo", "spell ."}}, s.ran)
	assert.Empty(t, r.Findings)
	assert.False(t, r.Failed())
}

func TestWhatALinterFindsFailsTheCheck(t *testing.T) {
	s := &shell{results: map[toolset.Command]result{"spell .": {"page.md: teh\n", errExit}}}
	r := check(t, s, linter("spell"))
	assert.Equal(t, []docscheck.Finding{{From: "spell", Text: "page.md: teh\n"}}, r.Findings)
	assert.True(t, r.Failed())
}

func TestWhatAWarnOnlyLinterFindsIsAWarning(t *testing.T) {
	s := &shell{results: map[toolset.Command]result{"spell .": {"page.md: teh\n", errExit}}}
	l := linter("spell")
	l.WarnOnly = true
	r := check(t, s, l)
	assert.Equal(t, []docscheck.Finding{{From: "spell", Warning: true, Text: "page.md: teh\n"}}, r.Findings)
	assert.False(t, r.Failed())
}

func TestEveryListedLinterIsRun(t *testing.T) {
	s := &shell{results: map[toolset.Command]result{
		"spell .": {"page.md: teh\n", errExit},
		"style .": {"page.md: too long\n", errExit},
	}}
	r := check(t, s, linter("spell"), linter("style"))
	assert.Equal(t, []docscheck.Finding{
		{From: "spell", Text: "page.md: teh\n"},
		{From: "style", Text: "page.md: too long\n"},
	}, r.Findings)
}

func TestALinterThatPrintsNothingIsReportedByItsError(t *testing.T) {
	s := &shell{results: map[toolset.Command]result{"spell .": {err: errExit}}}
	r := check(t, s, linter("spell"))
	assert.Equal(t, []docscheck.Finding{{From: "spell", Text: errExit.Error()}}, r.Findings)
}

func TestACancelledContextRunsNoLinter(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s := &shell{}
	r, err := docscheck.Check(ctx, "/repo", repoprofile.Docs{Linters: []repoprofile.Linter{linter("spell")}}, s.make)
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, s.ran)
	assert.Empty(t, r.Findings)
}

func TestALinterCutShortGivesNoFinding(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &shell{cancel: cancel, results: map[toolset.Command]result{"spell .": {"half\n", errExit}}}
	docs := repoprofile.Docs{Linters: []repoprofile.Linter{linter("spell"), linter("style")}}
	r, err := docscheck.Check(ctx, "/repo", docs, s.make)
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, []run{{"/repo", "spell ."}}, s.ran)
	assert.Empty(t, r.Findings)
}
