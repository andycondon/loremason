package buildrun

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// SlowResult is how a task's slow tests went. They don't decide the full
// suite's result and don't stop the task: the caller decides what to do.
type SlowResult struct {
	Ran     bool   `json:"ran"`
	Passed  bool   `json:"passed"`
	Stopped bool   `json:"stopped"` // at the time limit
	Output  string `json:"output"`
}

// CheckTask runs the run's full test suite on a clean checkout of the
// branch's head and records the result. When it passes and the run has slow
// tests, it runs those too, stopping them at limit. It refuses a task whose
// plan's briefs don't all have a final result.
func (r *Run) CheckTask(ctx context.Context, with Checker, id RecordID, limit time.Duration) (*TaskState, SlowResult, error) {
	var slow SlowResult
	t, err := r.Task(id)
	if err != nil {
		return nil, slow, err
	}
	if t.Status != InReview {
		return nil, slow, t.refuse("check the task", "its briefs aren't all built")
	}
	if r.Suite == "" {
		return nil, slow, t.refuse("check the task", "the run has no full test suite command")
	}
	head, err := r.head(with.Git)
	if err != nil {
		return nil, slow, err
	}
	co, err := r.newCheckout(with.Git, head)
	if err != nil {
		return nil, slow, err
	}
	defer co.remove()

	out, err := with.Shell.run(ctx, co.product, r.Suite)
	if ctx.Err() != nil {
		return nil, slow, fmt.Errorf("stopped while running the full test suite: %w", ctx.Err())
	}
	suite := SuiteResult{Commit: head, Passed: err == nil}
	if err != nil {
		suite.Failure = failureOf("the full test suite", out, err)
	}
	if err := t.RecordSuite(suite); err != nil {
		return nil, slow, err
	}
	if err := r.store().SaveTask(t); err != nil {
		return nil, slow, err
	}
	if !suite.Passed || r.SlowTests == "" {
		return t, slow, nil
	}

	limited, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	out, err = with.Shell.run(limited, co.product, r.SlowTests)
	if ctx.Err() != nil {
		return nil, slow, fmt.Errorf("stopped while running the slow tests: %w", ctx.Err())
	}
	slow = SlowResult{Ran: true, Passed: err == nil, Stopped: errors.Is(err, context.DeadlineExceeded), Output: tail(out)}
	return t, slow, nil
}
