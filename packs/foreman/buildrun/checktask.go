package buildrun

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// SlowResult is how a task's slow tests went. They don't decide the full
// suite's result and don't stop the task: the caller decides what to do.
type SlowResult struct {
	Ran     bool   `json:"ran"`
	Passed  bool   `json:"passed"`
	Stopped bool   `json:"stopped"` // at the time limit
	Output  string `json:"output"`
}

// Limits are how long a task's tests, and its mutation test, may run.
type Limits struct {
	Suite, Mutation, Slow time.Duration
}

// CheckTask runs the run's full test suite on a clean checkout of the
// branch's head and records the result; a suite stopped at its limit has
// failed. When it passes, it mutation-tests what the task changed, unless the
// task has had that or its code review, and then runs the run's slow tests, if
// it has any, stopping each at its limit. It refuses a task whose
// plan's briefs don't all have a final result.
func (r *Run) CheckTask(ctx context.Context, with Checker, tools toolset.Product, id RecordID, limit Limits) (*TaskState, SlowResult, error) {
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

	suiteCtx, cancelSuite := context.WithTimeout(ctx, limit.Suite)
	defer cancelSuite()
	out, err := with.Shell.run(suiteCtx, co.product, r.Suite)
	if ctx.Err() != nil {
		return nil, slow, fmt.Errorf("stopped while running the full test suite: %w", ctx.Err())
	}
	suite := SuiteResult{Commit: head, Passed: err == nil}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		suite.Failure = fmt.Sprintf("the full test suite was stopped at its limit of %s:\n%s", limit.Suite, tail(out))
	case err != nil:
		suite.Failure = failureOf("the full test suite", out, err)
	}
	if err := t.RecordSuite(suite); err != nil {
		return nil, slow, err
	}
	if err := r.store().SaveTask(t); err != nil {
		return nil, slow, err
	}
	if !suite.Passed {
		return t, slow, nil
	}
	if t.Mutation == nil && t.Review == nil {
		if err := r.mutate(ctx, with.Shell, tools, t, co.product, head, limit.Mutation); err != nil {
			return nil, slow, err
		}
	}
	if r.SlowTests == "" {
		return t, slow, nil
	}

	limited, cancel := context.WithTimeout(ctx, limit.Slow)
	defer cancel()
	out, err = with.Shell.run(limited, co.product, r.SlowTests)
	if ctx.Err() != nil {
		return nil, slow, fmt.Errorf("stopped while running the slow tests: %w", ctx.Err())
	}
	slow = SlowResult{Ran: true, Passed: err == nil, Stopped: errors.Is(err, context.DeadlineExceeded), Output: tail(out)}
	return t, slow, nil
}

// mutate runs the mutation command of each toolset that covers a file of the
// task's plan, in dir, all within the one limit, and records and saves what
// they print. It records nothing when there is no such command. A command that
// breaks or is stopped is recorded, not returned: the task goes on.
func (r *Run) mutate(ctx context.Context, shell Shell, tools toolset.Product, t *TaskState, dir Path, head Commit, limit time.Duration) error {
	commands := mutateCommands(tools, t.Plan)
	if len(commands) == 0 {
		return nil
	}
	limited, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	result := MutationResult{Commit: head}
	var printed, failures []string
	for _, c := range commands {
		out, err := shell.run(limited, dir, Command(fmt.Sprintf("base=%s\n%s", t.StartCommit, c)))
		if ctx.Err() != nil {
			return fmt.Errorf("stopped while mutation-testing the task: %w", ctx.Err())
		}
		if err != nil && !errors.Is(err, context.DeadlineExceeded) {
			failures = append(failures, failureOf("the mutation test", out, err))
			continue
		}
		printed = append(printed, strings.TrimSpace(out))
		if err != nil {
			result.Stopped = true
			break
		}
	}
	result.Uncaught = tail(strings.Join(printed, "\n"))
	result.Failure = strings.Join(failures, "\n")
	if err := t.RecordMutation(result); err != nil {
		return err
	}
	return r.store().SaveTask(t)
}

// mutateCommands lists the mutation commands of the toolsets that cover a
// file of the plan's briefs.
func mutateCommands(tools toolset.Product, plan *Plan) []toolset.Command {
	if plan == nil {
		return nil
	}
	var commands []toolset.Command
	for _, use := range tools.Uses {
		covers := func(b Brief) bool {
			return slices.ContainsFunc(b.Files, func(f Path) bool { return use.Covers(path.Clean(string(f))) })
		}
		if !slices.ContainsFunc(plan.Briefs, covers) {
			continue
		}
		for _, tl := range use.Tools() {
			if tl.Role == toolset.RoleMutate {
				commands = append(commands, tl.Command)
			}
		}
	}
	return commands
}
