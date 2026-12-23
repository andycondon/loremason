# Build runs

## What it is

A build run takes a PRD (product requirements document) you've accepted and builds it. You get back a branch of tested, reviewed code and a list of anything that needs your attention. It doesn't stop to ask questions in between.

Your say comes at the two ends. You accept the PRD before the run starts, and you decide whether to merge when it's over.

## How to use it

You need an accepted PRD, and the product you're building has to be listed in the workspace's `.loremason/config.yaml` with the folder its code is in. If it's a Go project, list the `go` toolset for it there too. That gives the run its tools for formatting, compiling and mapping the code. The run finds the command for your full test suite in the product's development guide, so make sure it's written down there.

```text
/foreman:build <prd ID> <product id>
```

You can ask Claude how it's going at any point. If the run gets interrupted, or a task stops, give the same command again and it picks up where it was.

When it finishes, read `end-of-run.md` in the run folder, which is under `.loremason/runs/` in your workspace. It tells you what stopped and why, and which decisions the run made that you should confirm.

## How it works

Three things work together in a run. *Agents* do the thinking: they plan, write code and review it. A command called `mason run` does the checking and keeps the records. A small script sits between them and starts whichever comes next.

The split exists because agents are good at judgment and unreliable at bookkeeping. An agent will sometimes say its tests pass when they don't. So the agents here never report on their own success. `mason run` is an ordinary program that runs the tests itself and writes down what happened.

The run works on its own branch, in its own folder, so your checkout isn't touched while it's going.

### From a PRD to tasks

A PRD is a list of requirements, and that's too much to build in one go. So an agent first splits it into tasks. A task delivers one thing, and a requirement belongs to exactly one task, so nothing is built twice or forgotten.

The agent describes when a task is done as a few concrete situations, called *scenarios*. This is one from the task we'll follow below:

```gherkin
Scenario: A promoted task whose issue is open
  Given a promoted task whose issue is open
  When mason pages runs
  Then the task's line under Tasks ends with "open", followed by a link to the issue
```

A scenario says what someone would see, and nothing about the code. It comes back twice: the planner picks a test to prove it, and the reviewer checks the finished work against it.

The agent also notes which tasks need another one first. `mason run` uses that to put them in order, and they're built one at a time, so that a later task is planned against code that already exists. If part of the PRD belongs in a different repository, it gets a task too, but this run leaves it for you to build separately.

### The steps of a task

A task goes through these steps, with agents doing the yellow ones:

```mermaid
flowchart LR
  plan["Plan"]:::think --> build["Build"]:::think --> check["Check"]
  check -->|more to build| build
  check --> suite["Full test suite"] --> review["Code review"]:::think
  review -->|problems found| fix["Fix"]:::think --> again["Full test suite"] --> done["Finished"]
  review -->|looks good| done
  classDef think fill:#ffe9bf,stroke:#b37400,color:#111
```

The rest of this section follows one real task through them. loremason keeps a summary page for a project, written by the `mason pages` command, and the page lists the project's tasks. Some tasks are tracked as GitHub issues, and the page didn't show whether those were open or done. The task was to fix that.

### Planning: working out what will change

The planner is an agent on a strong model, but it isn't left to find its way around the code by reading. It runs a tool that maps the code first.

The map is a list of *symbols*. A symbol is a named thing in code, such as a function or a type. For Go, the tool is `foreman go-symbols`. It uses Go's standard packages for parsing and type-checking to work out what a name refers to, so its answers are exact, where a text search would also turn up comments and unrelated functions with the same name. This is one of its entries, slightly shortened:

```json
{
  "name": "internal/page.README",
  "kind": "func",
  "signature": "func README(o *index.Overview) ([]byte, error)",
  "callers": ["internal/page.Plan"]
}
```

The useful part is `callers`. `README` writes the text of a page, and the entry says that `Plan` calls it. Our task needs the page to show whether an issue is open, so `README` has to be told, and that means a new parameter. In Go, adding a parameter breaks the code that calls the function until that code is updated too. So a change to `README` is also a change to `Plan`. Looking up `Plan` in the same map shows that it's called by the `mason pages` command, which is affected in turn.

The tool can say what is connected to what. It can't say which functions this task ought to change, or how. That is the planner's job: it uses the map to find its way, then reads the code that matters. The map leaves out tests, so it looks for those itself.

The tool is particular to Go. Languages get their tools from a *toolset*, and Go's is the only one so far. In a project without one, the planner has to map the code by reading it.

Following the connections in the map tells the planner how far a change spreads. It uses that to cut the task into *briefs*, which are instructions for one agent to carry out in one sitting. A function and the code its change would break go in the same brief, so the code still builds when the brief is done.

Here the planner made three:

1. Teach `README` to show an issue's state. `Plan` has nothing to give it yet, so it passes an empty value for now.
2. Look up the real states in the `mason pages` command and pass them down through `Plan`.
3. Update the docs.

This is part of the second one:

> 1. In `internal/page/plan.go`, give `Plan` a last parameter, `shown`, and pass it to `README` in place of nil.
> 2. In `cmd/mason/pages.go`, add `pageIssues`. It opens the index with `openGraph`, which prints the warnings…
>
> Reuse `refreshed` and `openIndex` from `cmd/mason/provider.go`.
>
> Test with `go test ./internal/page ./cmd/mason`.

It is this specific because the agent that receives it knows nothing else about the plan. The strong model has already found the right place and the helpers to reuse, so a cheaper model can do the typing. Briefs also finish more reliably. When we gave agents loosely described steps, more than half ran out of turns. With briefs like this one, they nearly always finish on the first try.

The planner also names a test for the scenarios in the task's acceptance criteria, so there is a way to tell when the task is done. A second agent then reads the whole plan and looks for gaps, since a mistake is cheapest to fix before any code exists.

### Building: several agents at once

Some briefs can be built at the same time and some can't. The second brief needs the parameter that the first one adds, so it has to wait. The docs brief shares no files with the second, so those two can run together. The planner sorts briefs into *waves* on that basis: the first brief was wave one, and the other two were wave two.

Agents in a wave work in the same folder, on the same git branch. They can do that because no two of them have the same file in their briefs, and they commit only their own files. A commit message ends with a line that says which brief it belongs to:

```text
Brief: <task>/B2
```

The run relies on that line later. It finds a brief's work by searching the git history for it, which is more dependable than asking the agent what it did.

### Checking: did it really work?

When the agents in a wave have all finished, `mason run` makes a fresh copy of the branch in a separate folder and checks the briefs there. A fresh copy contains only what was committed. If an agent wrote a file and forgot to commit it, the code works in the agent's folder and fails here, which is what you want to find out.

It starts with the quick checks. It tidies the formatting, compiles the code, and runs `go vet`, which looks for common mistakes. Then it runs the test named in the brief.

There is a catch when agents work side by side. If one of them writes code that doesn't compile, the other one's check can fail too. So `mason run` reads the error message and picks out the file names in it. If they all belong to someone else's work, the failure isn't held against this brief.

When a brief does fail, a new agent gets one more try. It can see the first agent's commits and the error. It's a new agent because one that has gone down a wrong path [rarely finds its way back](https://arxiv.org/abs/2405.15793), however many turns you give it.

If the second try fails as well, the run keeps the work and moves on. The next step will show whether it matters.

### Testing it all together

The tests so far were quick ones, picked to cover one brief. Now `mason run` runs the product's full test suite, which shows whether the pieces work together and whether something elsewhere broke. If it fails, one agent tries to repair it. If it still fails after that, the task stops.

### Reviewing and fixing

The reviewer is an agent that wrote none of the code. It compares the commits with the task and the plan. In our example it noticed a missing test. `mason pages --dry-run` shows what would change without asking GitHub anything, and nothing proved that it used the last known state of an issue. The planner turned that into a new brief, and it was built and checked like the others.

Because the fix changed the code, the full test suite ran again. `mason run` insists on this: it won't mark a task finished unless the tests passed on the very last commit.

There is only one round of review. A reviewer can always find something else, and later rounds find less that matters. What's left over goes on your list at the end.

### When a task can't be finished

A task stops if building it would contradict a decision you've accepted, go beyond the PRD, or change something other people's code relies on that the PRD doesn't mention. Those are your calls to make. It also stops if the tests still fail after the repair, or if an agent comes back with nothing twice.

Tasks that depend on the stopped one wait, and the others carry on.

Smaller questions don't stop it. If a requirement could be read two ways, the run picks one, builds it, and records the choice as a proposed decision for you to confirm.

### Picking up again

`mason run` saves what it knows after a check, in a small file for the task. This is what it keeps about a brief:

```json
{ "brief": "B2", "tries": 1, "passed": true, "commits": ["…"] }
```

When you start the run again, it reads those files to see where it was. If the task was halfway through building, the plan and the briefs that passed are kept, and only the rest are built. If it was in review, the code is kept and the tests and review are done again. If it was still being planned, planning starts over, since there was nothing finished to keep.

### What a run leaves behind

The branch has the code, with commits you can trace back to their briefs. The run folder keeps the plans, the test results and `end-of-run.md`, which is useful when you want to know why something was built the way it was.

The run also records what it cost. `log.jsonl` in the run folder has the turns and tokens its agents used, and `.loremason/build-stats.jsonl` gets one line for the whole run. The run in our example took 83 minutes and used 91 agents, 36 of which only ran commands. All its briefs passed the first time. Comparing those lines over time is how we find out whether a change to the process made it better.

## Building a single task by hand

A build run suits a PRD you're ready to hand over. Sometimes you want to stay closer, or you have one task and no PRD. The same ideas apply, with you in charge of moving from one step to the next.

1. **Get the task accepted.** `foreman:draft-task` writes it up from your conversation, and `foreman:review-task` looks for problems. Nothing gets built until you accept it. The agents check that with `mason gate` and refuse otherwise.
2. **Agree on the change.** If the task changes code, `foreman:draft-change-contract` writes a *change contract*. It lists the symbols that will change, with code examples and a test for the scenarios, and it's reviewed before you see it. You accept it before any code is written. In a build run the plan does this job, and nobody waits for you to read it.
3. **Plan and build.** `foreman:planner` cuts the work into briefs, and `foreman:implementer` agents build them. Here the first brief writes the tests, which fail until the later briefs make them pass. A build run doesn't do that, because it expects a brief's test to pass as soon as the brief is done.
4. **Review.** `foreman:review-change` has a separate agent compare the result with the task. What to do about its findings is up to you.

So the difference is mostly about where you come in. By hand, you approve the design of a task before it's built. In a build run, you approve the PRD and see the result.

## Where to look in the code

The order of the steps is in `plugins/foreman/skills/build/build.workflow.js`. It reads top to bottom and is a good place to start. What the agents are told is in `plugins/foreman/agents/`, mainly `run-planner.md` and `implementer.md`. The checking and the saved state are Go code in `packs/foreman/buildrun/`.
