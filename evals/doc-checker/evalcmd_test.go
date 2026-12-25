package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// checkout makes a folder that stands for a checkout with the checker's agent,
// and makes `run` find it.
func checkout(t *testing.T) string {
	t.Helper()
	top := t.TempDir()
	require.NoError(t, writeFile(top, checkerPath, bytes.NewReader([]byte("the checker\n")), 0o644))
	old := findCheckout
	t.Cleanup(func() { findCheckout = old })
	findCheckout = func(context.Context) (string, error) { return top, nil }
	return top
}

// standInRun replaces what `run` starts.
func standInRun(t *testing.T, prepare func(context.Context, string, evalCase) (string, error), c checker, j judge) {
	t.Helper()
	oldPrepare, oldAgents := prepareFolder, agents
	t.Cleanup(func() { prepareFolder, agents = oldPrepare, oldAgents })
	prepareFolder = prepare
	agents = func(string) (checker, judge) { return c, j }
}

func TestThreeRunsOfEachCase(t *testing.T) {
	checkout(t)
	parent := t.TempDir()
	var prepared []string
	asked := 0
	standInRun(t,
		func(_ context.Context, _ string, c evalCase) (string, error) {
			prepared = append(prepared, c.Name)
			return os.MkdirTemp(parent, "repo-")
		},
		checkerFunc(func(context.Context, question) (reply, error) {
			asked++
			return reply{Text: "a reply", Tokens: 1}, nil
		}),
		judgeFunc(func(context.Context, string, evalCase, string) ([]report, error) { return nil, nil }),
	)
	var stdout, stderr bytes.Buffer

	code := run([]string{"run"}, &stdout, &stderr)

	require.Equal(t, 0, code, stderr.String())
	assert.Equal(t, []string{
		"build-runs", "build-runs", "build-runs",
		"build-runs-recheck", "build-runs-recheck", "build-runs-recheck",
		"staying-current", "staying-current", "staying-current",
	}, prepared)
	assert.Equal(t, 9, asked)
	assert.Contains(t, stderr.String(), "staying-current: run 3 of 3")

	prepared = nil
	code = run([]string{"run", "--case", "staying-current", "--runs", "1"}, &stdout, &stderr)

	require.Equal(t, 0, code, stderr.String())
	assert.Equal(t, []string{"staying-current"}, prepared)
}

func TestThePrintedScore(t *testing.T) {
	top := checkout(t)
	parent := t.TempDir()
	written := func() []result {
		files, err := filepath.Glob(filepath.Join(top, resultsPath, "*.json"))
		require.NoError(t, err)
		require.Len(t, files, 1)
		data, err := os.ReadFile(files[0])
		require.NoError(t, err)
		var results []result
		require.NoError(t, json.Unmarshal(data, &results))
		return results
	}
	asked := 0
	standInRun(t,
		func(context.Context, string, evalCase) (string, error) { return os.MkdirTemp(parent, "repo-") },
		checkerFunc(func(context.Context, question) (reply, error) {
			asked++
			if asked == 2 {
				// The first run's result is kept before the second ends.
				assert.Len(t, written(), 1)
				return reply{}, errors.New("claude said no:\nit is busy")
			}
			return reply{Text: "a reply", Tokens: 1000 * asked}, nil
		}),
		judgeFunc(func(_ context.Context, _ string, c evalCase, _ string) ([]report, error) {
			return []report{foundReport(c.Answers[0].ID), {Says: "no", Verdict: verdictUntrue}}, nil
		}),
	)
	golden := filepath.Join("testdata", "run.txt")
	var stdout, stderr bytes.Buffer

	code := run([]string{"run", "--runs", "2"}, &stdout, &stderr)

	require.Equal(t, 1, code, stderr.String())
	files, err := filepath.Glob(filepath.Join(top, resultsPath, "*"))
	require.NoError(t, err)
	require.Len(t, files, 1)
	// The file's name holds the time.
	got := bytes.ReplaceAll(stdout.Bytes(), []byte(files[0]), []byte("<results file>"))
	if *update {
		require.NoError(t, os.WriteFile(golden, got, 0o644))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))

	results := written()
	require.Len(t, results, 6)
	assert.Equal(t, "ask the checker: claude said no:\nit is busy", results[1].Failed)
	assert.Equal(t, reply{Text: "a reply", Tokens: 1000}, results[0].Reply)
	assert.Equal(t, 1, results[0].Score.Found)
}

func TestRunRefusesBeforeAnythingIsStarted(t *testing.T) {
	for _, tc := range []struct {
		name    string
		args    []string
		noAgent bool
		code    int
		says    string
	}{
		{name: "no runs", args: []string{"--runs", "0"}, code: 2, says: "at least 1"},
		{name: "unknown case", args: []string{"--case", "nothing"}, code: 2, says: `no case "nothing"`},
		{name: "no agent", noAgent: true, code: 1, says: "doc-checker.md"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			top := checkout(t)
			if tc.noAgent {
				require.NoError(t, os.Remove(filepath.Join(top, checkerPath)))
			}
			started := func() { t.Error("something was started") }
			standInRun(t,
				func(context.Context, string, evalCase) (string, error) { started(); return "", errors.New("no") },
				checkerFunc(func(context.Context, question) (reply, error) { started(); return reply{}, errors.New("no") }),
				judgeFunc(func(context.Context, string, evalCase, string) ([]report, error) { started(); return nil, nil }),
			)
			var stdout, stderr bytes.Buffer

			code := run(append([]string{"run"}, tc.args...), &stdout, &stderr)

			assert.Equal(t, tc.code, code)
			assert.Contains(t, stderr.String(), tc.says)
			assert.NoDirExists(t, filepath.Join(top, resultsPath))
		})
	}
}
