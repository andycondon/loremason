# Build runs

## What it is

A build run takes an accepted PRD (product requirements document) and turns it into reviewed code on one branch. It writes the tasks, plans each one, builds it with cheap agents, tests it and reviews it. It asks nothing along the way, and ends with a list of what needs a person.

The person decides what to build before the run, and whether to merge after it. The run decides everything between, within what was accepted.

| Word | Means |
|---|---|
| Task | one piece of the PRD, with acceptance criteria |
| Plan | how one task will be built: the symbols that change, a test for each scenario, and the briefs |
| Brief | a piece of a plan small enough for one cheap agent to finish on its first try |
| Wave | briefs that run at the same time, because no two change the same file |
| Run folder | where the run keeps its state, under `.loremason/runs/` in the workspace |

## How to use it

Ask Claude Code to "build the accepted PRD `prd_…` for `<product>`", or type:

```text
/foreman:build <prd ID> <product id>
```

- **See how it's going:** ask, or run `mason run status --run <run folder>`.
- **Pick up a run that stopped:** give the same command again. Finished tasks stay finished, and a task that was being built keeps its plan and the briefs that passed.
- **When it ends:** read `end-of-run.md` in the run folder. It lists what stopped and why, what was left open, and the decisions to accept or reject. Then review the branch and merge it.

A task stops for one of five reasons, and only the tasks that depend on it wait:

| Reason | What to do |
|---|---|
| It contradicts something accepted | change the decision or the PRD |
| It goes past the PRD's scope | widen the PRD, or drop that part |
| It changes a public interface the PRD doesn't call for | add it to the PRD, or rule it out |
| The code is still broken after one repair | look at the failing tests on the branch |
| A step failed twice | read the detail, then start the run again |

## How it works

### Three parts, each doing what it is good at

```mermaid
flowchart LR
  script["<b>Workflow script</b><br/>decides who goes next"]
  agents["<b>Agents</b><br/>plan, write code, review"]:::think
  mason["<b>mason run</b><br/>checks the work,<br/>records the result"]
  folder[("<b>Run folder</b><br/>plans, results, state")]
  branch[("<b>Git branch</b><br/>the code")]
  script -->|starts| agents
  script -->|"has a small<br/>agent run"| mason
  agents -->|commit to| branch
  mason -->|builds and tests| branch
  mason -->|writes| folder
  folder -->|"plans, briefs,<br/>failures"| agents
  classDef think fill:#ffe9bf,stroke:#b37400,color:#111
```

- **Agents do what needs judgment.** Each starts fresh and sees only its own job, so a long run doesn't fill anyone's context.
- **`mason run` does what needs to be exact.** It is ordinary Go code, so a task can't be called finished because an agent said so.
- **The script only passes names.** It tells an agent "build brief B2", and the agent reads B2 from the run folder.

The script can't run a command itself, so a small, cheap agent runs each `mason run` step for it. That agent makes no decisions.

### From PRD to tasks

One agent reads the PRD and writes all its tasks, each with acceptance scenarios and the tasks it is blocked by. `mason run` puts them in order and refuses a circle of blockers. Tasks are then built one at a time, because each is planned against the code the last one left.

### One task, start to finish

Yellow boxes are agents. The rest are `mason run`.

```mermaid
flowchart LR
  plan["<b>1. Plan</b><br/>designed, then<br/>reviewed once"]:::think
  build["<b>2. Build a wave</b><br/>one agent per brief"]:::think
  check["<b>3. Check the wave</b><br/>format, build,<br/>each brief's test"]
  suite["<b>4. Full test suite</b><br/>one repair if it fails"]
  review["<b>5. Code review</b><br/>once"]:::think
  fix["<b>Fix</b><br/>one round of briefs"]:::think
  done["<b>6. Finished</b>"]
  plan --> build --> check
  check -->|"next wave, or<br/>one retry"| build
  check -->|waves done| suite --> review
  review -->|findings| fix -->|full suite again| done
  review -->|nothing to fix| done
  classDef think fill:#ffe9bf,stroke:#b37400,color:#111
```

The example below is a real task from the run that built `mason pages`: *list every task of an initiative in one section, each ending with where it stands*. It had eight scenarios, such as "a task whose issue is closed ends with `done`".

**1. Plan.** A strong model reads the code as it is now and makes every choice up front:

- the symbols that change, and every file that calls them;
- one test for each scenario, at the lowest layer that proves it;
- the briefs, each with its steps, its files, the helpers to reuse and one fast test command.

A second agent reviews the plan once, and the planner applies the fixes. Then `mason run` checks what a machine can: every scenario has a test, every brief has a test command, and no two briefs in a wave list the same file.

> *Example:* 13 symbols, 8 tests and 3 briefs.
>
> | Brief | Wave | Builds | Model |
> |---|---|---|---|
> | B1 | 1 | one list of tasks in the page's data and layout | Sonnet |
> | B2 | 2 | reading each issue's state in the command | Sonnet |
> | B3 | 2 | the wording in the docs | Haiku |
>
> B2 passes issue states to a function that B1 changes, so it waits. B3 shares no file with B2, so they run together. B3's edits were spelled out word for word, so the cheapest model could make them.

**2. Build a wave.** Each brief goes to its own agent, and all of a wave's agents work in one worktree at the same time. That is safe because each commits only its own files. Every commit ends with a line naming its brief:

```text
Brief: <task>/B2
```

That line is how the run knows whose work is whose. It reads it from git, and doesn't rely on what the agent reports.

**3. Check the wave.** When every agent in the wave has ended, `mason run` checks each brief on a clean checkout, away from the worktree. Only committed work counts. It runs, in order:

1. the fixers, such as a formatter, committing what they change in the brief's files;
2. the format check, the build and the static check;
3. the brief's own test.

One brief's mistake can break the build for the whole wave. So when a check fails, `mason run` looks at which files the output names. A failure that names only another brief's files, or files in folders this brief doesn't touch, isn't held against it. The full test suite will catch it.

A brief that fails gets one more try, by a new agent that can see the first one's commits and why they failed. If that fails too, the work stays and the task goes on: the full test suite decides whether the code is broken.

**4. Full test suite.** Briefs prove their own piece quickly, and the suite proves the pieces together. If it fails, one agent gets one chance to repair it. If it still fails, the task stops.

**5. Code review and fixes.** An agent that wrote none of the code compares the commits with the task and the plan. The planner turns the findings into fix briefs, built and checked like any others. Anything it chooses not to fix is listed for the person.

> *Example:* two findings: `--dry-run` had no test that it uses the last known issue states, and a comment was wrong. One brief, F1, fixed both.

**6. Finished.** `mason run` marks a task finished only if the review is saved, its fixes are built, and the full suite passed on the branch's *latest* commit. A commit made after the tests ran means testing again.

> *Example:* every brief passed on its first try. The task took 9 agents that think and 6 small ones that ran commands.

### When something goes wrong

| What happens | What the run does |
|---|---|
| The plan doesn't fit the real code | the agent builds what still fits and raises a flag, which a second try can read |
| A requirement can be read two ways | an agent picks one, records it as a proposed decision, and builds on it. The person confirms it at the end |
| An agent returns nothing | the step is tried once more, then the task stops |
| A task stops | its commits stay, the tasks that depend on it wait, and the rest are built |
| The run is cut off | uncommitted work is thrown away, and the run picks up as described below |

### Picking up where it left off

Each result is saved as soon as it is known, in a small file per task. Starting the run again reads those files and carries on:

| The task was | It keeps | It does again |
|---|---|---|
| waiting or planning | nothing | the plan |
| building | the plan, and the briefs that passed | the other briefs |
| in review | the plan and all its briefs | the test suite, the review and its fixes |
| finished | everything | nothing |

A stopped task follows the row for where it stopped.

### Why it is built this way

- **Think hard once, then build cheaply.** The plan is where a strong model earns its cost. A brief that leaves no choices open can go to a cheaper one.
- **Small briefs finish.** In our own builds, all 54 briefs that named their files up front finished on the first try. In a build whose steps did not, 15 of 25 first tries ran out of turns.
- **Retry once, with fresh eyes.** Agents that succeed do so quickly, and more turns rarely rescue one that is failing ([SWE-agent](https://arxiv.org/abs/2405.15793)).
- **Every loop has an end.** One plan review, one retry, one repair, one round of fixes. What is still open goes on the end-of-run list.
- **Keep the books in code.** An earlier version used agents for the bookkeeping too, and 87% of the agents it started did nothing else.

### Where to look in the code

| For | Look at |
|---|---|
| the order of the steps, and what each agent is asked | `plugins/foreman/skills/build/build.workflow.js` |
| how agents plan and build | `run-planner.md` and `implementer.md` in `plugins/foreman/agents/` |
| the state and its types | `types.go` and `taskstate.go` in `packs/foreman/buildrun/` |
| how a wave is checked, and who a failure counts against | `checkwave.go` and `attribute.go`, in the same folder |
| the commands and their flags | `mason run --help` |
