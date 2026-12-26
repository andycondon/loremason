# The simplified build run: its model

What a build run is made of, before any code: its steps, its data and who does what. It replaces the run described in [01-model.md](01-model.md) once it is built.

## The idea

**Agents think; one command does the bookkeeping.** A workflow script can't read a file or run a command, so today it starts an agent for each one: save this file, run this check, append this line. In five measured passes, 617 of the 709 agents (87%) were bookkeeping, and 39 (6%) wrote code.

Here the bookkeeping moves into `mason run`, a small set of Go commands with typed state and ordinary tests. The script is left with what it is good at: starting the thinking agents, some of them in parallel.

## One run

```mermaid
flowchart TD
  start["mason run start"] --> have{"tasks written?"}
  have -->|no| write["<b>Task writer</b><br/>writes the tasks and their order"]:::think --> next
  have -->|yes| next
  next{"next task whose<br/>blockers are finished"} -->|one| task["build the task"]
  task --> next
  next -->|none left| done["mason run end"]
  classDef think fill:#ffe9bf,stroke:#b37400,color:#111
```

## One task

Yellow boxes are agents that think. The others are `mason run` commands.

```mermaid
flowchart TD
  plan["<b>Planner</b><br/>map, types, tests, briefs"]:::think --> rev["<b>Reviewer</b><br/>reads the plan once"]:::think
  rev --> fix1["<b>Planner</b><br/>applies the fixes"]:::think --> save["save-plan"]
  save --> wave["<b>Implementers</b><br/>one wave, in parallel"]:::think
  wave --> cw["check-wave"]
  cw -->|"a brief failed,<br/>first time"| wave
  cw -->|next wave| wave
  cw -->|waves done| ct["check-task"]
  ct -->|"code broken,<br/>first time"| repair["<b>Implementer</b><br/>one repair"]:::think --> ct
  ct -->|passes| code["<b>Reviewer</b><br/>reads the code once"]:::think
  code -->|findings| fixes["<b>Planner</b> cuts fix briefs,<br/><b>implementers</b> build them"]:::think --> last["check-task"]
  fixes -->|nothing to fix| fin
  code -->|none| fin["finish-task"]
  last -->|passes| fin
  last -->|"code broken,<br/>one repair, still broken"| stop["stop-task"]
  ct -->|still broken| stop
  classDef think fill:#ffe9bf,stroke:#b37400,color:#111
```

Each brief writes its own tests with its code: there is no first wave of failing tests. A brief whose test command passes without running a single test fails its check, when the toolset gives the lines to tell by (`no_tests`; only `go` does). When the review's findings lead to no fix brief, the task finishes on the check it already had.

A brief's one retry goes to a stronger model than its first try. A brief that fails its retry doesn't stop the task by itself. Its commits stay, and `check-task` decides: broken code stops the task, and anything less goes on the end-of-run list.

The mutation test uses the `mutate` command of the toolset that covers the task's files, and is skipped when there is none. It runs before the code review and never again: not after the review's fixes, and not when the run is taken up again. The reviewer reads the mutants no test caught from the task's state and reports only those that matter. The result never fails or stops the task.

## A task's states

```mermaid
stateDiagram-v2
  [*] --> waiting
  waiting --> planning
  planning --> building: plan reviewed and saved
  building --> in_review: every wave built
  in_review --> finished: fixes over, full suite passes
  planning --> stopped
  building --> stopped
  in_review --> stopped
  stopped --> planning: run started again, no saved plan
  stopped --> building: run started again, briefs left
  stopped --> in_review: run started again, briefs all built
  finished --> [*]
```

`in_review` is shown as "built, in review". `finished` has no way out.

A run started again picks up from the state:

| State | Kept | Done again |
|---|---|---|
| waiting, planning | nothing | the plan and its review |
| building | the plan, and briefs that passed | the other briefs |
| in_review | the plan and all its briefs | the code review and its fixes |
| stopped | as for the state it stopped in | the rest |
| finished | everything | nothing |

## The data

```mermaid
classDiagram
  class Run {
    id: RunID
    prd: RecordID
    product: ProductID
    productFolder: Path
    worktree: Path
    branch: string
    baseCommit: Commit
    baseBranch: string?
    workspace: Path
    loremason: Version
    suite: Command
    slowTests: Command?
    passes: Path[]
    tasks: TaskState[]
  }
  class TaskState {
    task: RecordID
    status: Status
    startCommit: Commit
    plan: Plan?
    briefs: BriefResult[]
    suite: SuiteResult?
    mutation: MutationResult?
    review: CodeReview?
    openItems: OpenItem[]
    stop: Stop?
    retried: BriefID[]
    stops: int
  }
  class Plan {
    symbols: Symbol[]
    tests: ScenarioTest[]
    briefs: Brief[]
    open: OpenItem[]
  }
  class Symbol {
    name: string
    file: Path
    op: Op
    signature: string
    callers: Path[]
  }
  class ScenarioTest {
    scenario: string
    test: string
    layer: Layer
  }
  class Brief {
    id: BriefID
    wave: int
    title: string
    steps: string
    symbols: string[]
    callers: Path[]
    readFirst: string[]
    reuse: string[]
    files: Path[]
    test: Command
    model: Model
  }
  class BriefResult {
    brief: BriefID
    tries: int
    passed: bool
    commits: Commit[]
    failure: string
    planMisfit: string
  }
  class OpenItem {
    from: Source
    severity: Severity
    text: string
  }
  class Stop {
    reason: StopReason
    during: Status
    detail: string
  }
  class CodeReview {
    findings: int
    fixes: Brief[]
    open: OpenItem[]
  }
  class SuiteResult {
    commit: Commit
    passed: bool
    failure: string
  }
  class MutationResult {
    commit: Commit
    uncaught: string
    stopped: bool
    failure: string
  }
  Run *-- TaskState
  TaskState *-- Plan
  TaskState *-- BriefResult
  TaskState *-- OpenItem
  TaskState *-- SuiteResult
  TaskState *-- MutationResult
  TaskState *-- CodeReview
  TaskState *-- Stop
  Plan *-- Symbol
  Plan *-- ScenarioTest
  Plan *-- Brief
```

| Type | Values |
|---|---|
| Status | waiting, planning, building, in_review, finished, stopped |
| StopReason | contradicts_accepted, past_scope, public_interface, code_broken, step_failed_twice |
| Op | add, change_body, change_signature, remove |
| Source | plan, plan_review, brief, plan_misfit, code_review, slow_tests |
| Layer | domain, command, user_journey |

The task order isn't here: it is read from the tasks' `blocked_by` links.

## The files

| File in the run folder | Holds |
|---|---|
| `run.json` | the Run, without its tasks |
| `tasks/<task>/state.json` | one TaskState, without its plan |
| `tasks/<task>/plan.json` | the Plan |
| `tasks/<task>/plan-draft.json` | the Plan before its review, written by the planner |
| `log.jsonl` | one line for each agent: its part, its task and brief, its tokens and its time |
| `end-of-run.md` | the open items, stops and decisions to make (every proposed decision that bears on one of the PRD's requirements), for a person |

One line of stats goes to `.loremason/build-stats.jsonl` in the main checkout, outside the run folder.

## The commands

Each reads and writes the state itself, and prints JSON. The session that starts the workflow runs `start`, `log-pass` and `end`; the planner saves its own plan and fix briefs; a small agent runs each of the others. Agents read plans, briefs and failures from the run folder, so the script passes only names between them. Each writes a file whole or not at all, so a run cut off midway leaves the last good state.

| `mason run …` | Does |
|---|---|
| `start` | Makes the run, or finds the unfinished one. A new run starts at the latest commit of the branch `--from-branch` names. With none named, it starts at what the product's folder has checked out, but only when that is the default branch. On another branch, or none, it fails and makes nothing; the message says what is checked out, which is the default and how to name a branch. When git doesn't know the default branch, the run starts from what is checked out. An unfinished run is taken up whatever is checked out. Prints the branch and commit the run started from, the branch left out when there was none. Puts the worktree back if it is missing, and clears what a cut-off run left uncommitted. Prints every task's state. |
| `save-tasks` | Takes the written tasks, and the product's full-suite and slow-test commands. Refuses one that isn't accepted, or a circle of blockers. Saves each as waiting, in build order. |
| `begin-task` | Starts planning a task. Refuses while a task it is blocked by isn't finished. |
| `save-plan` | Refuses a plan where a wave has two briefs changing one file, a scenario has no test, or a brief has no test command. Saves it. |
| `check-wave --wave N --try N` | Finds the commits of each brief of wave N, then runs format, build, static check and its test on a clean checkout. Records what passed. A brief that already has that many tries, or a wave that isn't the current one, isn't checked again: its kept result is shown, so the command can be run twice. |
| `check-task` | Runs the full test suite. When it passes, mutation-tests what the task changed, once per task and for at most 2 minutes, then runs the slow tests under a time limit. |
| `save-review` | Records the code review: how many findings, and the briefs that fix them. |
| `finish-task` | Refuses until the code review is saved, its fixes are built and the full suite passed on the latest commit. Records the open items, leaving out a slow-test one when the review's has one. |
| `stop-task` | Records the reason and throws away uncommitted changes. |
| `log-pass` | Notes where the host keeps the transcripts of this pass's agents. A pass is one start of the workflow. |
| `status` | Prints each task's state, for status updates. A remaining brief is shown by its id, wave, title and model; the rest of it is in the run folder. |
| `end` | Writes the end-of-run list and the stats line. |

A commit belongs to the brief its `Brief: <task>/<brief>` line names. The code review reads a task's commits the same way, so no ranges of commits need saving.

## The agents

| Agent | Now | Then |
|---|---|---|
| Task writer | splits the PRD; two more agents draft and review each task | one agent writes every task record and its `blocked_by` links |
| Planner | reads a change contract another agent wrote | designs the change and cuts it into briefs |
| Reviewer | up to three rounds on tasks, contracts and code | once on the plan, once on the code |
| Implementer | builds a brief | the same, with a flag for a plan that doesn't fit |

The skills a person runs by hand, and their agents, stay as they are.

## What it should come to

For a task of four briefs in two waves, with findings to fix:

| | Agents that think | Bookkeeping agents |
|---|---|---|
| Now, per task that reached its code review | about 18 | about 120 |
| This design | about 12 | about 8 |

The first row is measured across retries and stops, and the second is counted from the diagrams, so the trial has to confirm it.
