package main

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type checkerFunc func(context.Context, question) (reply, error)

func (f checkerFunc) check(ctx context.Context, q question) (reply, error) { return f(ctx, q) }

type judgeFunc func(context.Context, string, evalCase, string) ([]report, error)

func (f judgeFunc) judge(ctx context.Context, folder string, c evalCase, reports string) ([]report, error) {
	return f(ctx, folder, c, reports)
}

// standIn is an eval whose checker replies "a reply" for 100 tokens and whose
// judge finds A1 in it. done takes the results handed to Done.
func standIn(t *testing.T, done *[]result) eval {
	t.Helper()
	parent := t.TempDir()
	return eval{
		Prepare: func(context.Context, evalCase) (string, error) { return os.MkdirTemp(parent, "repo-") },
		Checker: checkerFunc(func(context.Context, question) (reply, error) {
			return reply{Text: "a reply", Tokens: 100}, nil
		}),
		Judge: judgeFunc(func(context.Context, string, evalCase, string) ([]report, error) {
			return []report{foundReport("A1")}, nil
		}),
		Done: func(r result) error {
			*done = append(*done, r)
			return nil
		},
	}
}

func TestTheScoreOfACase(t *testing.T) {
	ids := []string{"A1", "A2", "A3", "A4", "A5", "A6", "A7", "A8", "A9", "A10", "A11", "A12", "A13"}
	runs := []struct{ found, untrue, tokens int }{{13, 0, 5000}, {12, 1, 6000}, {11, 2, 7000}}
	var done []result
	e := standIn(t, &done)
	n := 0
	e.Checker = checkerFunc(func(context.Context, question) (reply, error) {
		n++
		return reply{Tokens: runs[n-1].tokens}, nil
	})
	e.Judge = judgeFunc(func(context.Context, string, evalCase, string) ([]report, error) {
		var reports []report
		for _, id := range ids[:runs[n-1].found] {
			reports = append(reports, foundReport(id))
		}
		for range runs[n-1].untrue {
			reports = append(reports, report{Verdict: verdictUntrue})
		}
		return reports, nil
	})

	results, err := e.run(context.Background(), []evalCase{caseOf("gates", 13)}, 3)

	require.NoError(t, err)
	require.Len(t, results, 3)
	assert.Equal(t, results, done)
	for i, r := range results {
		assert.Equal(t, i+1, r.Run)
		assert.Empty(t, r.Failed)
		assert.Equal(t, score{Found: runs[i].found, Of: 13, Untrue: runs[i].untrue, Tokens: runs[i].tokens}, r.Score)
	}
}

func TestRunAsksTheCheckerEachTimeInANewFolder(t *testing.T) {
	var done []result
	e := standIn(t, &done)
	var asked []question
	e.Checker = checkerFunc(func(_ context.Context, q question) (reply, error) {
		assert.DirExists(t, q.Folder)
		asked = append(asked, q)
		return reply{Text: "reply to " + q.Prompt}, nil
	})
	e.Judge = judgeFunc(func(_ context.Context, folder string, c evalCase, reports string) ([]report, error) {
		assert.DirExists(t, folder)
		assert.Equal(t, asked[len(asked)-1].Folder, folder)
		assert.Equal(t, "reply to "+c.Prompt, reports)
		return nil, nil
	})

	results, err := e.run(context.Background(), []evalCase{caseOf("gates", 1), caseOf("locks", 1)}, 2)

	require.NoError(t, err)
	require.Len(t, asked, 4)
	folders := map[string]bool{}
	for i, name := range []string{"gates", "gates", "locks", "locks"} {
		assert.Equal(t, question{Folder: asked[i].Folder, Prompt: "check " + name, Model: "model-of-" + name}, asked[i])
		assert.NoDirExists(t, asked[i].Folder)
		assert.Equal(t, name, results[i].Case)
		assert.Equal(t, i%2+1, results[i].Run)
		folders[asked[i].Folder] = true
	}
	assert.Len(t, folders, 4)
}

func TestAFailedRun(t *testing.T) {
	broken := errors.New("broken")
	for _, row := range []struct {
		scenario string
		breaks   func(*eval, func() bool) // the func is true the first time only
		says     string
		reply    reply
	}{
		{"prepare fails", func(e *eval, first func() bool) {
			prepare := e.Prepare
			e.Prepare = func(ctx context.Context, c evalCase) (string, error) {
				if first() {
					return "", broken
				}
				return prepare(ctx, c)
			}
		}, "prepare the folder: broken", reply{}},
		{"the checker fails", func(e *eval, first func() bool) {
			check := e.Checker
			e.Checker = checkerFunc(func(ctx context.Context, q question) (reply, error) {
				if first() {
					return reply{Tokens: 7}, broken
				}
				return check.check(ctx, q)
			})
		}, "ask the checker: broken", reply{Tokens: 7}},
		{"the judge fails", func(e *eval, first func() bool) {
			judged := e.Judge
			e.Judge = judgeFunc(func(ctx context.Context, folder string, c evalCase, reports string) ([]report, error) {
				if first() {
					return nil, broken
				}
				return judged.judge(ctx, folder, c, reports)
			})
		}, "judge the reply: broken", reply{Text: "a reply", Tokens: 100}},
		{"the judge makes a mistake", func(e *eval, first func() bool) {
			judged := e.Judge
			e.Judge = judgeFunc(func(ctx context.Context, folder string, c evalCase, reports string) ([]report, error) {
				if first() {
					return []report{foundReport("A9")}, nil
				}
				return judged.judge(ctx, folder, c, reports)
			})
		}, `score the reports: report 1: the case has no answer "A9"`, reply{Text: "a reply", Tokens: 100}},
	} {
		t.Run(row.scenario, func(t *testing.T) {
			var done []result
			e := standIn(t, &done)
			calls := 0
			row.breaks(&e, func() bool { calls++; return calls == 1 })

			results, err := e.run(context.Background(), []evalCase{caseOf("gates", 1)}, 2)

			require.NoError(t, err)
			require.Len(t, results, 2)
			assert.Equal(t, results, done)
			assert.Equal(t, row.says, results[0].Failed)
			assert.Equal(t, row.reply, results[0].Reply)
			assert.Equal(t, score{}, results[0].Score)
			assert.Empty(t, results[1].Failed)
			assert.Equal(t, score{Found: 1, Of: 1, Tokens: 100}, results[1].Score)
		})
	}
}

func TestRunStopsWhenTheContextEnds(t *testing.T) {
	var done []result
	e := standIn(t, &done)
	ctx, cancel := context.WithCancel(context.Background())
	var folder string
	e.Checker = checkerFunc(func(ctx context.Context, q question) (reply, error) {
		folder = q.Folder
		cancel()
		return reply{}, ctx.Err()
	})

	results, err := e.run(ctx, []evalCase{caseOf("gates", 1)}, 3)

	require.ErrorIs(t, err, context.Canceled)
	require.Len(t, results, 1)
	assert.Equal(t, results, done)
	assert.NotEmpty(t, results[0].Failed)
	assert.NoDirExists(t, folder)
}

func TestRunStopsWhenDoneFails(t *testing.T) {
	var done []result
	e := standIn(t, &done)
	full := errors.New("the disk is full")
	e.Done = func(result) error { return full }

	results, err := e.run(context.Background(), []evalCase{caseOf("gates", 1)}, 3)

	require.ErrorIs(t, err, full)
	assert.Len(t, results, 1)
}
