# Building one task yourself

You can take one task through foreman a step at a time. Choose this to approve the design before any code is written, or for a single task with no PRD (product requirements document).

A [build run](build-runs.md) starts from an accepted PRD, writes the tasks itself and doesn't wait for you. It also runs your full test suite.

You need the loremason and foreman plugins, and a workspace with an *initiative*, a goal that groups the work.

## 1. Agree on the task

Talk the work through with Claude, then ask:

```text
Draft a task from what we just discussed
Review task_wzsxyw
```

The review only lists problems, so tell Claude which to fix. Then read the task's intent, scope and acceptance criteria. If you agree, accept the task:

```text
mason status accepted task_wzsxyw
```

## 2. Agree on the change

If the task changes code, ask Claude to "draft the change contract for task_wzsxyw". A *change contract* lists the functions, types and other named pieces of code that will change, with examples and a test for each acceptance criterion. It's kept as a *plan* record. A task that changes only docs or settings doesn't need one.

Claude has it reviewed first. Look at any problems still open, then read it with `mason show plan_54kcpw`. If you agree with it, accept it:

```text
mason status accepted plan_54kcpw
```

## 3. Plan and build

Check out a new branch in the repo to change, then ask:

```text
Plan task_wzsxyw from this workspace with foreman:planner,
on branch skip-hidden, with the commit trailer "Task: task_wzsxyw"
```

The trailer ends each commit message. Without a branch and a trailer, implementers are told not to commit.

You get back *briefs*, which are instructions for one implementer each, and a list of gaps. If there are gaps, settle them and ask for the plan again: it leaves out work that depends on them. The briefs aren't saved to a file, so build them in the same session:

```text
Build the briefs with foreman:implementer, one at a time, in order
```

With a change contract, the first brief writes the tests and an outline of the new code. The tests are meant to fail until later briefs make them pass.

Read the reports for anything left undone.

## 4. Review the change

```text
Review the change for task_wzsxyw on branch skip-hidden,
with the implementers' reports
```

A separate agent compares the code with the task and lists problems. Tell Claude what to fix. The fixes aren't reviewed unless you ask again.

## 5. Merge

No step runs your full test suite, so run it before you merge the branch. Then mark the task done:

```text
mason progress done task_wzsxyw
```

## If something is refused

The planner and implementers are told to run [`mason gate`](../internals/staying-current.md#what-the-gate-checks) first, and stop if it refuses the task. Its message says why:

```text
mason: task_wzsxyw (Skip hidden files) has no accepted code model: plan_54kcpw (Change contract: Skip hidden files) is proposed; accept it to build the task
```

"Code model" is the change contract's old name.

If an implementer says the contract doesn't fit the code, run `mason status rejected plan_54kcpw` and ask for a new one.

## What to check yourself

**The tests.** An implementer is told to run its brief's test and report the result. Nothing checks that, as a build run does.

**Changes to an accepted task.** If you [revise the task](staying-current.md) after accepting its contract, use `--breaking` unless you're sure the contract still fits. With `--non-breaking`, `mason gate` lets the old contract through.
