# Build runs

## What it is

A build run takes a PRD (product requirements document) you've accepted and builds it. You get back a branch of tested, reviewed code and a list of anything that needs your attention. It doesn't stop to ask questions in between.

Your say comes at the two ends. You accept the PRD before the run starts, and you decide whether to merge when it's over.

## How to use it

```text
/foreman:build <prd ID> <product id>
```

You can ask Claude how it's going at any point. If the run gets interrupted, or a task stops, give the same command again and it picks up where it was.

When it finishes, read `end-of-run.md` in the run folder, which is under `.loremason/runs/` in your workspace. It tells you what stopped and why, and which decisions the run made that you should confirm.

## How it works

The run splits the PRD into tasks and builds them one at a time. Here is what happens to a task:

```mermaid
flowchart LR
  plan["Plan"]:::think --> build["Build"]:::think --> check["Check"]
  check -->|more to build| build
  check --> suite["Full test suite"] --> review["Code review"]:::think
  review -->|problems found| fix["Fix"]:::think --> again["Full test suite"] --> done["Finished"]
  review -->|looks good| done
  classDef think fill:#ffe9bf,stroke:#b37400,color:#111
```

The yellow steps are done by agents. The others are done by `mason run`, an ordinary command-line program. That split is the main idea in the design. Agents are good at judgment and unreliable at bookkeeping, so they never get to decide whether their own work passed. A program runs the tests and writes down the result.

### Planning

Most of the thinking happens here, before any code is written. A strong model reads the task and the code, decides how to build it, and cuts the work into *briefs*. A brief is a set of instructions for one agent, small enough to finish in one sitting.

This is part of a real one, shortened, from the run that built the `mason pages` command:

> **Read the promoted tasks' issues in mason pages**
>
> 1. In `internal/page/plan.go`, give `Plan` a last parameter, `shown`, and pass it to `README` in place of nil.
> 2. In `cmd/mason/pages.go`, add `pageIssues`. It opens the index with `openGraph`, which prints the warnings…
>
> Reuse `refreshed` and `openIndex` from `cmd/mason/provider.go`.
>
> Test with `go test ./internal/page ./cmd/mason`.

The agent that gets this doesn't have to work out where the change goes or hunt for a helper that already exists. That's why a cheaper model can do it. It also helps to keep the work small. When we gave agents loosely described steps, more than half ran out of turns before finishing. With briefs like this one, they nearly always finish on the first try.

A second agent reads the plan before anything is built, since a mistake is cheapest to fix at this point.

### Building

Briefs that don't touch the same files can be built at the same time. The run calls a group of these a *wave*. The brief above had to wait for an earlier one, because it calls a function the earlier one was changing. A third brief only updated the docs, so it ran alongside.

The agents in a wave share a working folder and commit as they go. They sign their commits with the name of their brief, so the run can tell from git who did what.

### Checking

Once a wave is done, `mason run` makes a fresh copy of the branch and tries the work there: does it build, and do the brief's tests pass? Using a fresh copy catches the classic "works on my machine" problem, where the code relies on a file someone forgot to commit.

Agents working side by side can break things for each other. If the build fails, `mason run` looks at which files the error mentions, so an agent isn't blamed for its neighbour's mistake.

When a brief does fail, a new agent takes over. It can see what the first one did and why it didn't work. We start fresh because an agent that has gone down the wrong path [rarely finds its way back](https://arxiv.org/abs/2405.15793), however many turns you give it.

### Testing and review

Passing on their own doesn't mean the pieces work together, so the full test suite runs next. If it fails, an agent gets one chance to repair it.

Then an agent that wrote none of the code reviews it against the task and the plan. In the `mason pages` run, the reviewer noticed that nothing tested that `--dry-run` relies on what it already knows about an issue, without asking GitHub again. That went back to the planner, which wrote a brief for the missing test.

There is only one round of this. Reviewers can always find something else, and the rounds get less useful as they go. Whatever is left goes on your list at the end.

### When a task can't be finished

Sometimes the right thing is to stop. The run does that if a task would contradict a decision you've accepted, go beyond the PRD, or change a public interface the PRD doesn't mention. Those are your calls. It also stops if the tests still fail after the repair, or if an agent twice comes back with nothing.

Other tasks carry on unless they depend on the stopped one.

Smaller questions don't stop it. If a requirement could be read two ways, the run picks one, builds it, and records the choice as a proposed decision for you to confirm.

### Picking up again

The run saves its progress to disk as it goes. If your laptop goes to sleep halfway through a task, the plan and the briefs that passed are still there, and the run continues with the rest. A review that was cut off starts over.

## Where to look in the code

The order of the steps is in `plugins/foreman/skills/build/build.workflow.js`. It reads top to bottom and is a good place to start. What the agents are told is in `plugins/foreman/agents/`, mainly `run-planner.md` and `implementer.md`. The checking and the saved state are Go code in `packs/foreman/buildrun/`.
