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

**Agents think, and one command keeps the books.** Agents plan, write code and review. `mason run` records every result, checks what was built and decides which task comes next. An earlier version used agents for the bookkeeping too, and 87% of the agents it started did nothing else.

Here is one task. Yellow boxes are agents; the rest are `mason run`.

```mermaid
flowchart LR
  plan["<b>Plan</b><br/>designed, then<br/>reviewed once"]:::think
  build["<b>Build a wave</b><br/>one agent per brief"]:::think
  check["<b>Check the wave</b><br/>format, build,<br/>each brief's test"]
  suite["<b>Full test suite</b><br/>one repair if it fails"]
  review["<b>Code review</b><br/>once"]:::think
  fix["<b>Fix</b><br/>one round of briefs"]:::think
  done["<b>Finished</b>"]
  plan --> build --> check
  check -->|"next wave, or<br/>one retry"| build
  check -->|waves done| suite --> review
  review -->|findings| fix -->|full suite again| done
  review -->|nothing to fix| done
  classDef think fill:#ffe9bf,stroke:#b37400,color:#111
```

### Why it is built this way

- **Think hard once, then build cheaply.** A strong model makes the choices in the plan. A brief names the symbols to touch, who calls them, what to read first and the test to pass, so a cheaper model has little left to guess.
- **Small briefs finish.** In our own builds, all 54 briefs that named their files up front finished on the first try. In a build whose steps did not, 15 of 25 first tries ran out of turns.
- **Retry once, with fresh eyes.** Agents that succeed do so quickly, and more turns rarely rescue one that is failing ([SWE-agent](https://arxiv.org/abs/2405.15793)). A second try is a new agent that sees the first one's commits and why they failed.
- **Machines check before agents review.** Formatting, building and testing are cheap, and their answer is not an opinion. The reviewer is a separate agent that didn't write the code.
- **Every loop has an end.** One plan review, one retry, one repair, one round of fixes. What is still open goes on the end-of-run list rather than round again.

### Where the state lives

Each task has a small state file in the run folder, and every step reads and writes it whole. A run cut off at any point can therefore start again from its last good state.

```mermaid
stateDiagram-v2
  direction LR
  [*] --> waiting
  waiting --> planning
  planning --> building
  building --> in_review
  in_review --> finished
  finished --> [*]
```

A task can stop while planning, building or in review. Starting the run again returns it to where it stopped.

### Where to look in the code

| For | Look at |
|---|---|
| the steps and the agents they start | `plugins/foreman/skills/build/build.workflow.js` |
| the state, its types and its rules | `packs/foreman/buildrun`, starting with `types.go` |
| the commands and their flags | `mason run --help` |
| what each agent is told | `plugins/foreman/agents/` |
