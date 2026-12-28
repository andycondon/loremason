# The simplified build run: its model

What a build run is made of: its steps, its data and who does what. It replaced the run described in [01-model.md](01-model.md).

## The idea

**Agents think; one command does the bookkeeping.** A workflow script can't read a file or run a command, so it needs an agent for each. In five measured passes of the earlier run, 617 of the 709 agents (87%) were bookkeeping, and 39 (6%) wrote code.

So the bookkeeping is in `mason run`, a small set of Go commands with typed state and ordinary tests. The script starts the thinking agents, some of them in parallel, and a cheap agent for each step that only runs commands.

## One run

```mermaid
flowchart TD
  start["mason run start"] --> have{"tasks written?"}
  have -->|no| write["<b>Task writer</b><br/>writes the tasks and their order"]:::think --> next
  have -->|yes| next
  next{"next task whose<br/>blockers are finished"} -->|one| plan["plan the task,<br/>unless it is planned"]
  plan --> task["build the task"] --> next
  task -.->|meanwhile| ahead["plan the task<br/>that comes after it"] -.-> next
  next -->|"none left,<br/>one finished"| docs["<b>Doc checker</b><br/>reads all the docs against<br/>what the run changed"]:::think
  docs -->|something wrong| correct["<b>Doc writers</b> correct,<br/><b>doc checker</b> reads again"]:::think --> commit["commit, full suite"] --> done["mason run end"]
  docs -->|nothing| done
  next -->|"none left,<br/>none finished"| done
  classDef think fill:#ffe9bf,stroke:#b37400,color:#111
```

One task is built at a time. Meanwhile the script plans the task that would come next if this one were finished, even one that this one blocks. If that task stops, the next that can be planned takes its place. The worktree's code may be half changed then, so the planner and reviewer are told to read the other task's plan and change nothing there. No command enforces that.

### The docs

A change can make a page wrong that its task doesn't name, so the docs are read once, whole, when no task is left. It happens only when a task has finished, and it is skipped when the run breaks off. The read is against every commit since the run's base, those of a stopped task included, because the docs describe the code that is there.

Each page with something wrong gets a writer, and the pages are corrected at the same time. One agent then reads the corrected sentences. After two rounds, what is left goes to the person. The corrections are committed even then, as one commit, and the full suite runs once more because a test can read a page.

None of this fails the run or stops a task. `mason run` keeps no state for it: the workflow returns how it went, and the session tells the person. So `end-of-run.md` says nothing of the docs. A run cut off here reads them again when it is taken up, but once `mason run end` has marked it finished it can't be: the docs then need `foreman:recheck-docs`.

## One task

Yellow boxes are agents that think. The others are `mason run` commands.

```mermaid
flowchart TD
  plan["<b>Planner</b><br/>map, types, tests, briefs"]:::think --> rev["<b>Reviewer</b><br/>reads the plan once"]:::think
  rev -->|findings| fix1["<b>Planner</b><br/>corrects the plan"]:::think --> save["save-plan"]
  rev -->|none| save
  save -->|refused| fix1
  save --> begin["begin-build"]
  begin -->|"files it names<br/>have changed"| check["<b>Planner</b><br/>checks the plan"]:::think --> save
  begin --> wave["<b>Implementers</b><br/>one wave, in parallel"]:::think
  wave --> cw["check-wave"]
  cw -->|"a brief failed,<br/>first time"| wave
  cw -->|next wave| wave
  cw -->|waves done| ct["check-task"]
  ct -->|"code broken,<br/>first time"| repair["<b>Implementer</b><br/>one repair"]:::think --> ct
  ct -->|passes| code["<b>Reviewer</b><br/>reads the code once"]:::think
  code -->|findings| fixes["<b>Planner</b> cuts fix briefs,<br/><b>implementers</b> build them"]:::think --> last["check-task"]
  fixes -->|nothing to fix| fin
  code -->|"none, or<br/>only wording"| fin["finish-task"]
  last -->|passes| fin
  last -->|"code broken,<br/>one repair, still broken"| stop["stop-task"]
  ct -->|still broken| stop
  classDef think fill:#ffe9bf,stroke:#b37400,color:#111
```

The planner is told to have each brief write its own tests with its code, with no first wave of failing tests. A brief whose test command passes without running a single test fails its check, when the toolset gives the lines to tell by (`no_tests`; only `go` does). When the review's findings lead to no fix brief, the task finishes on the check it already had.

The reviewer marks each finding as a fault, a gap in the tests or wording. When all are wording, there is no round of fixes: they go on the end-of-run list. Slow tests that failed or were stopped before the review always go to the planner; after the fixes, they go on that list.

A brief's one retry goes to a stronger model when its first try was on `haiku` or `sonnet`, the two the planner is told to choose from. A brief that fails its retry doesn't stop the task by itself. Its commits stay, and `check-task` decides: broken code stops the task, and anything less goes on the end-of-run list.

The planner may stop a task that contradicts something accepted, goes past the scope of the PRD (product requirements document) or changes a public interface the PRD doesn't call for. The script stops one when a step's agent, an implementer included, gives no result twice (`step_failed_twice`).

The mutation test uses the `mutate` command of the toolset that covers the task's files, and is skipped when there is none. It runs before the code review and never again: not after the review's fixes, and not when the run is taken up again. The reviewer is told to read the mutants no test caught from the task's state and report only those that matter. The result never fails or stops the task.

### When a plan's files have changed

A plan made ahead can be out of date when its task's turn comes. `begin-build` takes the files that commits have changed since planning began, or since the last check, and looks for them in the plan: in its symbols' files and callers, and its briefs' `files`, `callers`, `readFirst` and `reuse`. If it finds one, the task stays planned until the planner has corrected what no longer fits and saved the plan again. There is no second review.

The check goes by file names alone, so it can't notice a change in a file the plan doesn't name, such as a new caller of a symbol the plan changes. It also misses a file named only in a brief's steps, a test or an open item, and most files named without their whole path from the product's folder. It doesn't look at the task's record or the decisions behind it.

## A task's states

```mermaid
stateDiagram-v2
  [*] --> waiting
  waiting --> planning
  planning --> planned: plan reviewed and saved
  planned --> planned: its files changed, plan checked
  planned --> building: plan up to date
  building --> in_review: every wave built
  in_review --> finished: fixes over, full suite passes
  planning --> stopped
  planned --> stopped
  building --> stopped
  in_review --> stopped
  stopped --> planning: run started again, no saved plan
  stopped --> planned: run started again, building not begun
  stopped --> building: run started again, briefs left
  stopped --> in_review: run started again, briefs all built
  finished --> [*]
```

`planned` is shown as "planned, waiting to be built", and `in_review` as "built, in review". `finished` has no way out.

A run started again picks up from the state:

| State | Kept | Done again |
|---|---|---|
| waiting, planning | nothing | the plan and its review |
| planned | the plan, and any check it needs or had | nothing |
| building | the plan, and briefs that passed | the other briefs |
| in_review | the plan, all its briefs and any mutation result | the full and slow tests, the code review and its fixes |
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
    startCommit: Commit?
    buildCommit: Commit?
    plan: Plan?
    planCheck: PlanCheck?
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
  class PlanCheck {
    from: Commit
    to: Commit
    files: Path[]
    done: bool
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
    whyNotDomain: string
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
    warning: string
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
  TaskState *-- PlanCheck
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
| Status | waiting, planning, planned, building, in_review, finished, stopped |
| StopReason | contradicts_accepted, past_scope, public_interface, code_broken, step_failed_twice |
| Op | add, change_body, change_signature, remove |
| Source | plan, plan_review, own_code (code planned in place of an existing tool the PRD names, listed first at the end of the run), brief, plan_misfit, code_review, slow_tests |
| Layer | domain, command, user_journey |

The task order isn't here: it is read from the tasks' `blocked_by` links.

## The files

| File in the run folder | Holds |
|---|---|
| `run.json` | the Run, without its tasks |
| `tasks/<task>/state.json` | one TaskState, without its plan |
| `tasks/<task>/plan.json` | the Plan |
| `tasks/<task>/plan-draft.json` | the Plan as the planner writes it, before its review or while checking it |
| `tasks/<task>/check.json` | what `check-task` last printed, with the slow tests' output |
| `log.jsonl` | one line for each agent: its part, its task and brief, its tokens and its time |
| `end-of-run.md` | the planned tests at each layer, the open items, stops and decisions to make (every proposed decision that bears on one of the PRD's requirements), for a person |
| `finished.json` | marks the run over; without it, `start` takes the run up again |

One line of stats goes to `.loremason/build-stats.jsonl` in the main checkout, outside the run folder.

## The commands

Each reads and writes the state itself, and prints JSON. The session that starts the workflow runs `start`, `log-pass` and `end`, and `status` when asked how the run is going. The task writer runs `save-tasks`. The planner runs `begin-task`, and saves each plan it corrects and its fix briefs. The command runner runs the rest, and `begin-task` before stopping a task that was being planned. It also saves a plan or code review that leaves the planner nothing to do. Agents read plans, briefs and failures from the run folder, so the script passes little but names and findings between them. Each writes a file whole or not at all, so a run cut off midway leaves the last good state.

| `mason run …` | Does |
|---|---|
| `start` | Makes the run, or finds the unfinished one. A new run starts at the latest commit of the branch `--from-branch` names. With none named, it starts at what the product's folder has checked out, but only when that is the default branch. On another branch, or none, it fails and makes nothing; the message says what is checked out, which is the default and how to name a branch. When git doesn't know the default branch, the run starts from what is checked out. An unfinished run is taken up whatever is checked out. Prints the branch and commit the run started from, the branch left out when there was none. Puts the worktree back if it is missing, and clears what a cut-off run left uncommitted. Prints every task's state. |
| `save-tasks` | Takes the written tasks, and the product's full-suite and slow-test commands. Refuses one that isn't accepted or is blocked by something outside the run that isn't done, a circle of blockers, or a missing full-suite command. Saves each as waiting, in build order. |
| `begin-task` | Starts planning a task. Refuses while a task it is blocked by is neither finished nor being built (building or in review). |
| `save-plan` | Refuses a plan where a wave has two briefs changing one file, a scenario has no test, a test above the domain gives no reason, or a brief has no test command. Saves it, and the task is planned. Takes a planned task's plan again only when a check of it is due. |
| `begin-build` | Starts building a planned task, and records the commit its own work starts from. Refuses while a task it is blocked by isn't finished, or another task is being built. When files the plan names have changed, it lists them, and the task [stays planned](#when-a-plans-files-have-changed) until the plan is saved again. |
| `check-wave --wave N --try N` | Finds the commits of each brief of wave N, then, on a clean checkout, runs the fixers, format, build and static check the toolset has, and its test. Commits what the fixers change in the brief's files. Records what passed. A brief that already has that many tries, or a wave that isn't the current one, isn't checked again: its kept result is shown, so the command can be run twice. |
| `check-task` | Runs the full test suite, which fails if it takes over 20 minutes. When it passes, mutation-tests what the task changed, once per task and for at most 2 minutes, then runs the slow tests under a time limit. |
| `save-review` | Records the code review: how many findings, and the briefs that fix them. |
| `finish-task` | Refuses until the code review is saved, its fixes are built and the full suite passed on the latest commit. Records the open items, leaving out a slow-test one when the review's has one, and throws away uncommitted changes. |
| `stop-task` | Records the reason and throws away uncommitted changes, but not when the task's building hadn't begun and another is being built: they are that one's. |
| `log-pass` | Notes where the host keeps the transcripts of this pass's agents. A pass is one start of the workflow. |
| `status` | Prints each task's state, for status updates, with the task to build next (`next`) and the one to plan meanwhile (`ahead`). A remaining brief is shown by its id, wave, title and model; the rest of it is in the run folder. |
| `end` | Writes `log.jsonl`, the end-of-run list and the stats line, and `finished.json` when every task is finished. |

A commit belongs to the brief its `Brief: <task>/<brief>` line names. The code review reads a task's commits the same way, so no ranges of commits need saving.

## The agents

| Agent | Does |
|---|---|
| Task writer | writes every task record and its `blocked_by` links |
| Planner | designs the change and cuts it into briefs, checks a plan whose files have changed, and cuts fix briefs |
| Reviewer | reviews each task's plan once and its code once |
| Implementer | builds a brief, or makes a repair, and flags a plan that doesn't fit the code |
| Doc checker | reads all the docs against what the run changed, and the corrected sentences; it runs on Sonnet |
| Doc writer | corrects one page |
| Command runner | runs the commands of one step; it has only Bash and runs on Haiku at low effort |

## How many agents a task takes

A task of four briefs in two waves, with findings to fix, takes about 12 agents that think and 8 command runners. A run adds one for the docs, and more when a page is wrong. That is counted from the diagrams, not measured.
