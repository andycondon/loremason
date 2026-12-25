package main

import (
	"context"
	"errors"
	"fmt"
	"os"
)

// question is what a checker is asked. It holds nothing else of the case, so
// that the answers can't reach the checker.
type question struct {
	Folder string // the folder to work in
	Prompt string
	Model  string // or "" for the agent's own
}

// reply is what a checker answered.
type reply struct {
	Text   string `json:"text"`
	Tokens int    `json:"tokens"` // what the checker used
}

// checker answers a question about the files of its folder.
type checker interface {
	check(ctx context.Context, q question) (reply, error)
}

// judge reads a checker's reply, reports, on the case c, whose files are in
// folder, and gives each report in it a verdict.
type judge interface {
	judge(ctx context.Context, folder string, c evalCase, reports string) ([]report, error)
}

// result is one run of a case.
type result struct {
	Case    string   `json:"case"`
	Run     int      `json:"run"` // counts from 1
	Reply   reply    `json:"reply"`
	Reports []report `json:"reports,omitempty"`
	Score   score    `json:"score"`            // zero when the run failed
	Failed  string   `json:"failed,omitempty"` // why the run has no score, or ""
}

// eval runs cases and scores each run.
type eval struct {
	// Prepare makes a new folder for one run of a case, which run removes.
	Prepare func(context.Context, evalCase) (string, error)
	Checker checker
	Judge   judge
	// Done takes each result as soon as its run has ended.
	Done func(result) error
}

// run runs each case times times, one run after the other. A run that fails
// says why in its result, and the others still run. When ctx ends, or Done
// fails, it stops and returns the results it has, with the error.
func (e eval) run(ctx context.Context, cases []evalCase, times int) ([]result, error) {
	var results []result
	for _, c := range cases {
		for n := 1; n <= times; n++ {
			if err := ctx.Err(); err != nil {
				return results, err
			}
			r := result{Case: c.Name, Run: n}
			if err := e.once(ctx, c, &r); err != nil {
				r.Score, r.Failed = score{}, err.Error()
			}
			results = append(results, r)
			// A run that ctx cut short is still handed on: its tokens are spent.
			if err := e.Done(r); err != nil {
				return results, errors.Join(ctx.Err(), err)
			}
			if err := ctx.Err(); err != nil {
				return results, err
			}
		}
	}
	return results, nil
}

// once makes one run of c, filling r as far as it gets.
func (e eval) once(ctx context.Context, c evalCase, r *result) (err error) {
	folder, err := e.Prepare(ctx, c)
	if err != nil {
		return fmt.Errorf("prepare the folder: %w", err)
	}
	defer func() {
		if removeErr := os.RemoveAll(folder); removeErr != nil {
			err = errors.Join(err, fmt.Errorf("remove the folder: %w", removeErr))
		}
	}()
	// A checker that fails may still say what it used.
	r.Reply, err = e.Checker.check(ctx, question{Folder: folder, Prompt: c.Prompt, Model: c.Model})
	if err != nil {
		return fmt.Errorf("ask the checker: %w", err)
	}
	r.Reports, err = e.Judge.judge(ctx, folder, c, r.Reply.Text)
	if err != nil {
		return fmt.Errorf("judge the reply: %w", err)
	}
	r.Score, err = scoreRun(c, r.Reply.Tokens, r.Reports)
	if err != nil {
		return fmt.Errorf("score the reports: %w", err)
	}
	return nil
}
