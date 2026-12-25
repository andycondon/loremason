package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const twoModels = `{"type":"result","subtype":"success","is_error":false,"result":"1. A mistake.",
"structured_output":{"reports":[{"says":"A mistake.","verdict":"found","answers":["A1"]}]},
"modelUsage":{
 "one":{"inputTokens":1,"outputTokens":20,"cacheReadInputTokens":300,"cacheCreationInputTokens":4000},
 "two":{"inputTokens":50000,"outputTokens":600000,"cacheReadInputTokens":7000000,"cacheCreationInputTokens":80000000}}}`

// answers is a claude that writes out and fails with err.
func answers(out string, err error) claudeProgram {
	return func(context.Context, string, string, []string) ([]byte, error) { return []byte(out), err }
}

func TestClaudeGivesTheReplyAndTheTokensOfEveryModel(t *testing.T) {
	c := claude{start: answers(twoModels, nil)}

	r, err := c.check(context.Background(), question{})
	require.NoError(t, err)
	assert.Equal(t, reply{Text: "1. A mistake.", Tokens: 87654321}, r)

	reports, err := c.judge(context.Background(), "", evalCase{}, "1. A mistake.")
	require.NoError(t, err)
	assert.Equal(t, []report{{Says: "A mistake.", Verdict: verdictFound, Answers: []string{"A1"}}}, reports)
}

func TestTheCheckerIsStartedWithTheCasesModelAndThePlugin(t *testing.T) {
	var args []string
	c := claude{plugin: "a-plugin", start: func(_ context.Context, _, _ string, a []string) ([]byte, error) {
		args = a
		return []byte(twoModels), nil
	}}
	// after is the argument that follows flag.
	after := func(flag string) string {
		i := slices.Index(args, flag)
		require.GreaterOrEqual(t, i, 0, "no %s in %q", flag, args)
		require.Less(t, i+1, len(args), "nothing follows %s", flag)
		return args[i+1]
	}

	_, err := c.check(context.Background(), question{Model: "sonnet"})
	require.NoError(t, err)
	assert.Equal(t, "sonnet", after("--model"))
	assert.Equal(t, "a-plugin", after("--plugin-dir"))

	_, err = c.check(context.Background(), question{})
	require.NoError(t, err)
	assert.NotContains(t, args, "--model")
}

func TestClaudeSaysWhatWentWrong(t *testing.T) {
	const usage = `"modelUsage":{"one":{"inputTokens":7}}`
	for _, tc := range []struct {
		name, out string
		err       error
		says      string
		tokens    int
	}{
		{"non-zero exit", "", errors.New("exit status 1: not logged in"), "not logged in", 0},
		{"is_error", `{"is_error":true,"result":"over the limit",` + usage + `}`, nil, "over the limit", 7},
		{"empty result", `{"result":"","subtype":"success",` + usage + `}`, nil, "empty result", 7},
		{"no modelUsage", `{"result":"a reply"}`, nil, "no modelUsage", 0},
		{"no JSON", "Segmentation fault", nil, "Segmentation fault", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := claude{start: answers(tc.out, tc.err)}

			r, err := c.check(context.Background(), question{})

			require.ErrorContains(t, err, tc.says)
			assert.Equal(t, tc.tokens, r.Tokens)
		})
	}
	t.Run("no list of reports", func(t *testing.T) {
		c := claude{start: answers(`{"result":"I can't say",`+usage+`}`, nil)}

		_, err := c.judge(context.Background(), "", evalCase{}, "")

		require.ErrorContains(t, err, "I can't say")
	})
}

func TestTheCheckerIsKeptFromTheAnswers(t *testing.T) {
	top := checkout(t)
	parent := t.TempDir()
	type start struct {
		dir, stdin string
		args       []string
		plugin     []string // the files of the plugin's folder, while claude runs
	}
	var starts []start
	oldPrepare, oldAgents := prepareFolder, agents
	t.Cleanup(func() { prepareFolder, agents = oldPrepare, oldAgents })
	prepareFolder = func(context.Context, string, evalCase) (string, error) { return os.MkdirTemp(parent, "repo-") }
	agents = func(plugin string) (checker, judge) {
		c := claude{plugin: plugin, start: func(_ context.Context, dir, stdin string, args []string) ([]byte, error) {
			s := start{dir: dir, stdin: stdin, args: args}
			require.NoError(t, fs.WalkDir(os.DirFS(plugin), ".", func(path string, d fs.DirEntry, err error) error {
				if err == nil && !d.IsDir() {
					s.plugin = append(s.plugin, path)
				}
				return err
			}))
			starts = append(starts, s)
			return []byte(twoModels), nil
		}}
		return c, c
	}
	var stdout, stderr strings.Builder

	// The judge's report names an answer the case doesn't have, so the run fails.
	run([]string{"run", "--case", "build-runs", "--runs", "1"}, &stdout, &stderr)

	require.Len(t, starts, 2, stderr.String())
	cases, err := casesToRun("build-runs")
	require.NoError(t, err)
	checked, judged := starts[0], starts[1]
	args := strings.Join(checked.args, " ")
	assert.Contains(t, args, "--restricted")
	assert.Contains(t, args, "--disallowedTools WebFetch,WebSearch")
	assert.Contains(t, args, "--agent foreman:doc-checker")
	assert.Contains(t, strings.Join(judged.args, " "), "--disallowedTools WebFetch,WebSearch")
	i := slices.Index(checked.args, "--plugin-dir")
	require.GreaterOrEqual(t, i, 0, args)
	rel, err := filepath.Rel(top, checked.args[i+1])
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(rel, ".."), "the plugin is in the checkout: %s", rel)
	assert.Equal(t, []string{"agents/doc-checker.md"}, checked.plugin)
	assert.Equal(t, cases[0].Prompt, checked.stdin)
	for _, a := range cases[0].Answers {
		assert.NotContains(t, args+checked.stdin, a.Truth)
		assert.Contains(t, judged.stdin, a.Truth)
	}
	for _, u := range cases[0].Uncounted {
		assert.Contains(t, judged.stdin, u)
	}
}
