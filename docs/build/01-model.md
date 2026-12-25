> This page describes the earlier build run. The run that replaces it is in [03-run-model.md](03-run-model.md).

[Page 2: the landscape and research →](02-landscape.md)

# Bounded build planning, page 1 of 2: how a build runs from an accepted PRD

Bounded build planning is how an agent-run build goes from an accepted PRD (product requirements document) to merged code. The person's part ends when the domain model and the PRD, with its requirements, are accepted. From there the run plans, builds, tests and reviews without stopping, and hands back one list at the end.

This series is a design. Most of what it describes isn't built yet.

The aim is cheap agents that finish each piece of work on the first try. Three things carry it:

- **Bounds.** Each piece of work names what it may touch, and the workflow checks its diff against that.
- **Fast feedback.** Each piece proves its change with a test that runs in seconds. Slow tests run once per round, outside every agent, except that a builder may run its own package's for up to 2 minutes.
- **A way out.** Work that can't finish restarts once, then goes back to its planner. A task that can't be settled blocks itself and its dependents, not the run.

## Terms

| Term | Means |
|---|---|
| Task | a record the run writes for one piece of work in the PRD |
| Change contract | what the build of a task that changes code reads: the symbols it changes, code examples, and one test per scenario |
| Toolset | the tools for one language: gate commands, fixers, a symbol producer and a code lookup server. Setup installs it, and the product's config picks it by file path |
| Brief | one unit of work for one cheap implementer agent, cut from a task by a planner agent |
| Bounds | the symbols and files a brief may touch |
| Wave | a set of briefs that run in parallel. Wave 0 writes a task's stubs and failing tests |
| Gate | the checks the workflow runs on a brief's diff when the brief ends |
| Fixer | a command the gate runs first to fix formatting or generated files, with no judgment |
| Stray | a change outside a brief's bounds |
| Round | one pass of waves, slow tests and review for a task |
| Block | a stop on one task and the tasks that depend on it. The rest of the run carries on |
| End-of-run list | what the run hands the person: a scorecard, the decisions it made, and what it blocked |

## The whole run

```mermaid
flowchart LR
  person["<b>The person</b><br/>accepts domain model and PRD"]
  plan["<b>Planning</b><br/>tasks, change contracts, briefs"]
  waves["<b>Waves of briefs</b><br/>wave 0 first, each brief gated"]
  slow["<b>Slow tests</b><br/>once per round, time-limited"]
  review["<b>Review and fix</b><br/>findings become fix briefs"]
  endlist["<b>End-of-run list</b><br/>for the person to confirm"]
  folder[("<b>Run folder</b><br/>each stage's input and output")]
  person --> plan --> waves --> slow --> review
  review -->|fix briefs| waves
  review --> endlist --> person
  plan & waves & slow & review -.->|saves| folder
```

The run has four stages:

| `StageKind` | Does |
|---|---|
| `Planning` | writes tasks and change contracts, reviews them, cuts briefs |
| `Waves` | runs the briefs, wave by wave, each through the gate |
| `SlowTests` | runs the suites no brief runs, with a time limit |
| `ReviewAndFix` | reviews the change and plans its findings into fix briefs |

Each stage saves its input and output in the run folder, so any stage can run as its own workflow from the saved output of the one before. By default the run chains them without stopping. The stages let you restart from the middle or change course between them. To change a build under way, start its next stage fresh rather than edit and resume a running one.

A task's first round builds it. Each later round builds the fixes from the review before.

```mermaid
classDiagram
  class Run {
    Folder: Path
    PRD: PRD
    Stages: []Stage
    Tasks: []Task
    Log: []LogLine
    End: EndOfRunList
  }
  class Task {
    Requirements: []Requirement
    Contract: ChangeContract
    DependsOn: []Task
    Rounds: []Round
    AcceptedByRun: bool
    Block: BlockReason
  }
  class Round {
    Waves: []Wave
    SlowTests: SlowTestStep
    Review: Review
  }
  class Review {
    Verdict: string
    Findings: []Finding
  }
  Run --> Task
  Task --> Round
  Round --> Review
```

Diagram key: `-->` holds (a field).

## Tasks and change contracts

The run writes a task record for each piece of work in the PRD. Every task that changes code with symbols also gets a change contract. It holds only what the build reads, with no diagrams and no prose model, because no person reviews it. Prose-only tasks (skills, agents, docs) get no change contract and build from the task.

| Part | Holds | Feeds |
|---|---|---|
| Symbol table | one row per symbol the contract adds, changes or removes: package, name, kind and operation (see [Briefs](#briefs)) | each brief's bounds, and the gate's diff of built against planned |
| Examples | code in the toolset's language, each headed with the repo path it belongs at, checked by the toolset's build command | wave 0, which places them as stubs |
| Scenario tests | one test per scenario, naming the layer that proves it | wave 0, which writes them as failing tests |

The drafter writes the symbol table, and a lint checks it against the examples: each exported symbol an example declares has a row, and each added or changed row appears in an example. Each scenario test names one layer:

| `Layer` | Proves the scenario |
|---|---|
| `Domain` | in the domain, the default |
| `Command` | through a command, and the contract says why |
| `Journey` | through one user journey, and the contract says why |

### Review and acceptance

A change contract gets at most three review rounds. Before each, the workflow builds the examples in a scratch copy of the product repo. A failure goes back to the drafter with the compiler's output and counts toward the three rounds.

```mermaid
flowchart LR
  draft["<b>Draft</b><br/>drafter writes or revises"]
  compile["<b>Compile</b><br/>examples built in a scratch copy"]
  rev["<b>Review round</b><br/>at most three"]
  accept["<b>Accepted by the run</b><br/>marked as the run's"]
  block["<b>Blocked</b><br/>with its dependents"]
  draft --> compile
  compile -->|fails| draft
  compile -->|builds| rev
  rev -->|findings| draft
  rev -->|ready| accept
  rev -->|still open after round 3| block
```

The run accepts each task and change contract that passes, marks the acceptance in the record's trail as the run's, and builds from it. The planner, drafter and implementer still refuse a task that isn't accepted; in such a run, the run's acceptance counts.

The run blocks a task or change contract for one of these reasons:

| `BlockReason` | When |
|---|---|
| `NotTraced` | a scenario rests on no accepted requirement, or the task leaves out part of a requirement it claims |
| `Contradicts` | a choice it needs contradicts an accepted decision or requirement |
| `OutOfScope` | it goes into something the PRD lists as out of scope, or doesn't mention |
| `Unsettled` | review findings are still open after the third round, for the change contract or for the built change |
| `ContractBroken` | its examples still don't build after round 3, it changes a public interface the PRD doesn't call for, or a second "contract wrong" comes in during the build |
| `Unbuildable` | a brief failed after its restart, and the planner can't cut one that passes |

The first three mean the PRD is wrong or incomplete, which is the person's call. The last three mean the work is stuck.

### Choices the run makes

A choice is **above the bar** when it changes what a requirement or scenario commits to, or picks between two readings of one. The run records each such choice as a proposed decision, picks an option, builds on its pick and lists the decision at the end. Only a pick that contradicts an accepted decision or requirement blocks the task. The run makes every other choice itself and notes it in the brief's report and commit message.

The run counts its decisions against each requirement. A requirement with more than 2, or with a choice that contradicts it, is marked unclear, so the fix goes back into the PRD.

## Briefs

A brief is sized so one cheap implementer can finish it on the first try. The planner cuts each accepted task and change contract into briefs.

```mermaid
classDiagram
  class Brief {
    ID: BriefID
    Task: Task
    Bounds: Bounds
    FastTest: Command
    Model: ModelName
    TurnCap: int
    StartHead: Commit
  }
  class Bounds {
    Symbols: []SymbolBound
    Files: []Path
    Moves: []PackageMove
    CallSites: []SymbolRef
    Goldens: []Path
  }
  Brief --> Bounds
```

The planner sets three layers of bounds: the symbols the brief may touch, each with an operation; the files where it may add new unexported helpers; and any package it moves, as one operation. The workflow derives the rest from references: `CallSites` are the callers of symbols that are removed or changed, and `Goldens` the golden files those calls reach. A prose-only brief is bounded by `Files` alone.

| `Operation` | The brief may |
|---|---|
| `Add` | add the symbol |
| `ChangeBody` | change its source, not its signature |
| `ChangeSignature` | change its signature |
| `Remove` | remove it |

Each brief also carries:

- **One fast test command** that proves its change in seconds.
- **A "contract wrong" exit.** When the change contract doesn't fit the real code, the implementer stops and reports what doesn't fit, rather than working around it. This isn't a failure (see [When a brief fails](#when-a-brief-fails)).
- **A turn cap of about 30.** At 27 turns the implementer is told it has three left and must write its report. Planners and reviewers keep their own caps, with the same forced report.

Every commit ends with a `Brief: <brief ID>` line. The workflow records the branch head when a brief starts, takes the commits between it and the new head, and assigns them to briefs by that line. Nothing depends on the implementer's own list of commits.

### Waves

Waves let briefs that don't collide run at once.

**Wave 0** is the first brief of a task's build, run on Sonnet. It places the change contract's examples at their paths, with empty bodies where the contract gives none, and writes one failing test for each scenario. It goes through the same gate, except that its tests must build and fail. Later briefs fill in bodies until the tests pass.

Briefs in a wave run in parallel in one shared worktree. No two briefs in a wave change the same file; briefs in one package may share a wave if their files differ. Each implementer stages and commits only its own paths, and a check failure caused only by another brief's files isn't counted against it. Each wave ends with the toolset's full test command.

## The gate

The gate decides whether a brief's work stands. It checks the diff from git after the brief ends; there is no hook in the implementer's session.

Each step's command comes from the toolset that covers the brief's files (see [Toolsets](#toolsets)).

First the workflow runs the **fixers**: commands that need no judgment, give the same output every time, and touch only formatting or generated files, such as a formatter or a generator for mocks and templates. It commits what they change with the brief's `Brief:` line. Their changes aren't strays unless they change an exported signature the bounds don't name. Regenerating golden files is never a fixer, since a golden is a test's expected output.

Then it runs these steps in order, cheapest first, stopping at the first failure:

| `GateStep` | Runs | Fails the brief on |
|---|---|---|
| `FormatAndBounds` | the format check, the diff against the bounds, and each commit's `Brief:` line | unformatted code, or a stray that fails (below) |
| `BuildAndCheck` | the build and static checks | any error |
| `SymbolsAndAPI` | a diff of the symbol table against the brief's symbols, and the API diff | an exported API (application programming interface) change the bounds don't name |
| `Tests` | the brief's fast test, then its package's tests | a failing test (in wave 0, a test that passes or doesn't build) |

Only harmful strays fail the brief:

| Stray | Result |
|---|---|
| touches a file another brief in the same wave owns | fails at `FormatAndBounds` |
| a commit with no `Brief:` line, in files the brief owns | fails at `FormatAndBounds` |
| adds, removes or changes the signature of an exported symbol the bounds don't name | fails at `SymbolsAndAPI` |
| anything else, such as a private change in the brief's own package | accepted if the build and tests pass, and logged |

Briefs in a wave commit to one worktree, so their commits interleave. The workflow assigns each commit to the brief its `Brief:` line names, or, with no line, to the brief that owns the files it touches.

A brief with more than 2 accepted strays marks its plan as off in the end-of-run list.

## When a brief fails

```mermaid
flowchart LR
  impl["<b>Implementer</b><br/>works the brief, commits"]
  fixers["<b>Fixers</b><br/>formatting and generated code"]
  gate["<b>Gate</b><br/>four steps, cheapest first"]
  done["<b>Brief done</b><br/>logged"]
  fallback["<b>Fallback report</b><br/>written from its commits in git"]
  restart["<b>One restart</b><br/>fresh context, tighter brief, old diff"]
  planner["<b>Planner</b><br/>re-cuts the brief"]
  drafter["<b>Contract revision</b><br/>once per task"]
  blocked["<b>Task blocked</b><br/>with its dependents"]
  impl -->|report| fixers --> gate
  gate -->|passes| done
  gate -->|fails, with its output| restart
  impl -->|cap hit or no report| fallback --> restart
  restart -->|report| fixers
  restart -->|fails again| planner
  impl -->|contract wrong| planner
  planner -->|contract doesn't fit| drafter --> planner
  planner -->|new brief| impl
  planner -->|can't re-cut, or second contract wrong| blocked
```

- **Gate fails, cap hit, or no report.** One restart in all, in a fresh context, with a tighter brief, the old diff, and the gate's output or a fallback report written from git. The same agent is never continued in place. If the restart fails, the planner re-cuts the brief; if it can't cut one that passes, the task blocks.
- **Contract wrong.** Goes straight to the planner without using the restart. The planner re-cuts the brief, or has the change contract revised, compiled and reviewed again, then re-plans the briefs it affects. One revision per task during the build; a second "contract wrong" blocks the task.

## Slow tests and review

**Slow tests** are anything beyond a brief's fast command: container image tests, tests against real tools, mutation runs. A planner never runs them, and a builder runs only the slow tests of the package it changes, for up to 2 minutes. They run as their own step with a wall-clock limit sized to the suite, once per round, after all of a task's waves and before its review. When a planner needs a slow measurement to size the work, the workflow runs it as a step before the planner, and the planner reads the results.

**Review findings** go to the planner, which cuts them into fix briefs with bounds, a fast test and waves, the same as the build. No single agent takes them all. A built task gets at most three review and fix rounds; findings still open after round 3 block it. Low-severity findings may wait for the next build, and go on the end-of-run list.

## Toolsets

The run names no language. A **toolset** gives the tools for one language:

| Gives | Used by |
|---|---|
| a command for each gate step: format, build and check, API diff, tests | the gate |
| default fixers | the gate, before its steps |
| a symbol producer: every symbol's name, kind, signature, source hash and callers, in one shared format, and a diff of two tables | the planner for bounds, the gate for its symbol diff |
| a read-only code lookup server | implementers |
| a mutation testing command, if it has one | a build run, once per task before its code review ([page 3](03-run-model.md#one-task)) |

A product's loremason config lists the toolsets it uses, each with the file paths it covers, and may override any single command. Setup installs each listed toolset and fails naming any that is missing. Code that no listed toolset covers builds with files-only bounds, like prose. The first toolset is `go`; its tools are on [page 2](02-landscape.md#symbol-and-ast-tools).

## The run log

The run log is how the run's limits get tuned. It is one line of JSON (JavaScript Object Notation) per brief, per planning agent and per task, in the run folder. The caps, the "plan was off" count and the end-of-run list are built from these lines. The turn caps and the stray threshold are starting points, reset from the log.

```mermaid
classDiagram
  class LogLine
  class BriefLine {
    Brief: BriefID
    Bounds: Bounds
    Commits: []Commit
    SymbolDiff: []SymbolChange
    Turns: int
    ToolCalls: int
    Tokens: int
    Model: ModelName
    Gate: []GateResult
    HitCap: bool
    Restarted: bool
    Strays: []Stray
    Choices: []string
  }
  class PlannerLine {
    Agent: PlanningAgent
    Turns: int
    ToolCalls: int
    Tokens: int
    Model: ModelName
    BriefsWritten: []BriefID
  }
  class TaskLine {
    Task: Task
    ReviewRounds: int
    OpenFindings: []Finding
    Block: BlockReason
  }
  LogLine <|-- BriefLine
  LogLine <|-- PlannerLine
  LogLine <|-- TaskLine
```

A brief's `Commits` are read from git, `Gate` holds each gate step's pass or fail, `Strays` its accepted strays, and `Choices` the ones below the bar.

| `PlanningAgent` | Is |
|---|---|
| `PrePlanner` | splits the work before planning |
| `Planner` | cuts a task and its change contract into briefs |
| `ChangeContractDrafter` | writes a change contract |

## The end-of-run list

The run ends with one list for the person:

| Part | Holds |
|---|---|
| Scorecard | the share of briefs that passed the gate first try, median and longest turns per brief, the planners' share of tokens, review rounds per task, blocked tasks by reason, decisions recorded, and unclear requirements. After each build it is added as one dated line to a log kept across builds, so runs can be compared over time |
| Decisions | the proposed decisions the run recorded, grouped by task, each with its options and costs, to confirm or change a group at a time |
| Accepted by the run | the tasks and change contracts the run accepted |
| Blocked tasks | each with its reason, its last review verdict and its open findings |
| Unclear requirements | those with more than 2 decisions, or a choice that contradicts them |
| Plans off | briefs with more than 2 accepted strays |
| Waiting findings | low-severity review findings left for the next build |

The decisions stay proposed until the person confirms them. A long list is a sign the PRD was weak.

---

[Page 2: the landscape and research →](02-landscape.md)
