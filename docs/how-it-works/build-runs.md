# Build runs

## What it is

A build run takes a PRD (product requirements document) you've accepted and leaves the code for it on a branch for you to merge. It writes the tasks itself, tests and reviews what it builds, and doesn't stop to ask questions. At the end you get a list of what didn't get finished and what you need to decide.

If all the tasks finish, the branch has passed the full test suite. Read the list before you merge even so. A finished task can still have a part that was never completed, or a failing slow test if your project runs those separately. A task that stopped has left its code on the branch too.

## How to use it

You need an accepted PRD, and the product you're building has to be listed in the workspace's `.loremason/config.yaml` with the folder its code is in:

```yaml
products:
  myapp: ../myapp
toolsets:
  myapp:
    - toolset: go
      paths: [.]
```

The `toolsets` entry shown is for a Go project, and `paths` is what it covers (`.` for all of it). foreman also ships small `javascript` and `markdown` toolsets. `mason install-toolsets` installs the extra programs a toolset needs. Without a toolset there's no automatic formatting or compile check, and the planner has to map the code by reading it.

The run gets the command for your full test suite from the product's development guide, so make sure it's written down there.

```text
/foreman:build <prd ID> <product id> [--from-branch <branch>]
```

A new run starts from what's checked out in the product's folder, and is refused if git knows that isn't the default branch. `--from-branch` starts from another one.

You can ask Claude how it's going at any point. If the run is interrupted, or a task stops, give the same command again and it continues from what it has saved.

When it finishes, read `end-of-run.md` in the run folder, which is under `.loremason/runs/` in your workspace. If you started the run from a git worktree of the workspace, look in the main checkout instead.

## How it works

*Agents* plan, write code and review it. A script starts them and controls the order of the steps. A command called `mason run` tests the work and keeps the records.

Agents do say how their work went, but the run doesn't go by that. `mason run` tests the code itself, and it refuses to mark a task finished unless its own records show that the tests passed.

The script can only start agents. It can't run a command or read a file, so when it needs `mason run`, it starts a small agent to run the command and pass back the result. Many of a run's agents do nothing else.

| Agent | Model | What it does |
|---|---|---|
| Task writer | Opus | splits the PRD into tasks |
| Planner | Opus | works out how to build a task |
| Reviewer | Opus | reviews the plan, and later the code |
| Implementer | Haiku, Sonnet or Opus | writes the code for one part of the plan |
| Command runner | Sonnet | runs `mason run` for the script |

The run makes a branch and a separate folder (a git worktree) for the code. Agents are told to work there and to leave your own checkout alone. The run writes tasks and decisions to your workspace as usual.

### From a PRD to tasks

The task writer splits the PRD by outcome, so a task is something that will be true for somebody once it's done, such as "the page lists all the tasks in one place". It doesn't use the symbol map described below. It's told not to design any code, and to give a requirement to only one task. The run then accepts the tasks itself, without waiting for you. `mason run` refuses tasks that wait on each other in a circle, but nothing checks that together they cover the whole PRD. If something turns out to be missing, look here first.

A run builds in one repository. If a requirement needs a change in another one, the task writer is told to write and accept a task for it but leave it out of the run. That task is still yours to get built, and Claude is told to name it when the run ends. If a task in the run would have to wait for it, the task writer is told to save nothing and say that the other repository's part comes first.

The task writer describes when a task is done as a few concrete situations, called *scenarios*. This is one from a real task:

```gherkin
Scenario: A promoted task whose issue is open
  Given a promoted task whose issue is open
  When mason pages runs
  Then the task's line under Tasks ends with "open", followed by a link to the issue
```

A scenario says what someone would see, and nothing about the code. The planner has to name a test for it, and the reviewers check the plan and the code against it.

The task writer is told to write no scenario for docs, agents or skills, because no test can prove what they say or do. It's told to put them in the task's notes, and the planner to put pages that have to change on your list.

The task writer also notes which tasks need another one first. `mason run` puts them in order, and they're built one at a time. Tasks often change the same files. That doesn't cause conflicts, because nobody plans the later task until the earlier one is built, so its planner sees the code as it is by then.

### The steps of a task

Agents do the yellow steps and every repair. `mason run` does the rest.

```mermaid
flowchart TD
  plan["Plan"]:::think --> planreview["Review the plan"]:::think --> planfix["Fix and save the plan"]:::think
  planfix --> build["Build a wave of briefs"]:::think --> check["Check the wave"]
  check -->|"next wave, or a second try"| build
  check -->|"nothing left to build"| suite["Full test suite"]
  suite -->|passes| mutation["Mutation test"] --> review["Review the code"]:::think
  suite -->|fails| repair["One repair"]:::think --> again["Full test suite"]
  again -->|passes| mutation
  again -->|fails| stopped["Task stops"]
  review -->|"nothing to fix"| done["Finished"]
  review -->|"something to fix"| fix["Plan and build the fixes"]:::think
  fix --> last["Check the fixes, then<br/>full test suite,<br/>with one repair"]
  last -->|passes| done
  last -->|fails| stopped
  classDef think fill:#ffe9bf,stroke:#b37400,color:#111
```

We'll follow one real task through them. loremason writes a summary page for a project, listing its tasks. It kept tasks that had moved to GitHub in a section of their own and didn't show whether they were done. The job was to put all the tasks in one list and show where they stand.

### Planning

The planner decides what will change in the code, and cuts the work into *briefs*. A brief is a set of instructions for one implementer.

A change to one piece of code often forces changes elsewhere. In our example, a function called `README` writes the text of a page, and it needed a new parameter so that it could be told whether an issue is open. In Go, adding a parameter breaks the code that calls the function until that code is updated too. A function called `Plan` calls `README`, so `Plan` had to change. So did the `mason pages` command, which calls `Plan`. The planner has to find all of this in advance, or an implementer will run into it halfway through.

For Go there's a tool to help, `foreman go-symbols`. It parses and type-checks the code and lists its *symbols*, which are the names it defines, such as functions and types. This is one of its entries, slightly shortened:

```json
{
  "name": "internal/page.README",
  "kind": "func",
  "signature": "func README(o *index.Overview) ([]byte, error)",
  "callers": ["internal/page.Plan"]
}
```

A text search for `README` would also find comments and file names. This finds only code that refers to the function. It has gaps, though. It lists callers for functions and methods, but not the places where a type is used, and it leaves out tests.

The planner is told to make this map first and work from it. How much it does so varies. In the run our example comes from, all six planners made the map, and four of them looked things up in it.

The planner of our task wrote three briefs. The first merged the two lists and gave `README` its new parameter. The second looked up the real state of the issues and passed it in. The third updated the docs.

The planner is told to keep a brief to about a page. It says what to build and where, what to reuse, which scenarios to prove and which test command to run. The planner is told to put no code in it but signatures, and to leave the rest to the implementer. It picks the model as well: Haiku for mechanical edits, such as a rename or the same change in several places, and Sonnet for everything else.

A reviewer then goes over the plan, once. It's told to report only four faults: a scenario left unbuilt or untested, parallel briefs that clash, a contradiction of something you've accepted, and lost user data. The planner fixes what it agrees with and saves the plan.

Before saving, `mason run` checks the plan for things a program can see. A scenario must have a test named for it, a brief must have a test command, and two briefs that are built at the same time can't list the same file. It doesn't check that the tests are any good. That's left to the reviewers.

### Building

A *wave* is a set of briefs that implementers build at the same time. A brief that needs another's code goes in a later wave. In our example the first brief had a wave to itself, and the other two followed together.

The implementers in a wave share one folder and one branch. They're told to change and commit only the files in their brief, but nothing stops them from going further, and they can see each other's unfinished work. What keeps them apart is that the plan gave them different files.

They can look beyond the brief too, at the whole plan and the task, and they usually do. They search the code as text.

A line in the commit message says which brief it belongs to:

```text
Brief: <task>/B2
```

`mason run` uses that line to find a brief's commits. A brief with no such commit fails.

An implementer has 40 turns at most. If the plan doesn't fit the code it finds, it can say so, do what still makes sense, and leave the rest.

### Checking a wave

When the implementers have finished, `mason run` makes a fresh copy of the branch and checks the briefs there. The copy has only what was committed, so a file that somebody forgot to commit shows up as a failure.

For Go, it first tidies the formatting and the list of dependencies. It commits what that changed in the brief's own files and drops the rest. Then it checks the formatting, compiles the code and runs `go vet`, which looks for common mistakes. If one of these fails and the error is only about files elsewhere, it isn't held against this brief. The full test suite is left to catch it.

Last, it runs the brief's own test. There's no such allowance here. If the test fails, the brief fails, even if somebody else's change was the cause.

A brief that fails gets a second try from a new implementer on a stronger model (Sonnet after Haiku, Opus after Sonnet). It's told where to find the error and the earlier commits. In [one study](https://arxiv.org/abs/2608.03222), starting over with the earlier changes at hand solved more problems (71.8%) than starting over without them (66.8%).

If the second try fails too, the work stays on the branch and the task goes on without it. The full test suite then shows whether the code is broken. If it isn't, the task can still finish, and the failed brief goes on your list.

### The full test suite

Next, `mason run` runs all of the product's tests, with a limit of 20 minutes. If they fail, one implementer gets to repair the code, and the suite runs again. If it fails a second time, the task stops.

Once the suite passes, a task that uses the `go` toolset gets one *mutation test*, of at most 2 minutes. A tool called gremlins makes small changes to the task's lines and lists those that no fast test noticed, for the code reviewer to read. The result never stops the task.

Some products keep their slow tests separate. Those run after the suite. If they fail, the task goes on, and the run handles the failure along with the review's findings. They run again after the fixes. If they still fail, the run leaves it there and puts the failure on your list.

### Reviewing the code

A reviewer compares the commits with the task and the plan. The findings go to the planner. It writes fix briefs for the ones it wants fixed, and they're built and checked like the others. It's told to put the findings it decides against on your list, but nothing checks that it does.

After the fixes the full test suite runs again. `mason run` won't mark the task finished unless the suite passed on the latest commit. The fixes don't get a review of their own.

### When a task stops

The planner can stop a task for three reasons: it would contradict a decision or requirement you've accepted, it goes beyond the PRD, or it changes a public interface that the PRD doesn't mention. The planner alone makes that judgment. The run itself stops a task if the tests still fail after the repair, or if an agent gives no usable answer twice in a row.

Tasks that depend on the stopped one aren't built. The others are, on the same branch, where the stopped task's commits still are. If those broke the tests, the next task will run into the same failure.

Smaller questions don't stop anything. If a requirement could be read two ways, the agent is told to pick one, build it, and record the choice as a proposed decision. Those are on your list too.

### Starting again

`mason run` saves the result of a check as soon as it has it, in a small file for the task:

```json
{ "brief": "B2", "tries": 1, "passed": true, "commits": ["…"] }
```

When you give the command again, it reads those files. A task that was being built keeps its plan and the briefs that passed. One in review keeps its code but goes through the tests and the review again. One still being planned starts over, even if there was a draft. A stopped task continues from where it stopped, by the same rules. If the run was cut off in the middle of a task, it throws away changes that weren't committed.

As of December 2026, a failed brief, a stopped task and a restarted run have been tested in code, but none of them has come up in a real run of this version.

### What a run leaves behind

The branch has the code. The run folder keeps the plans, the test results and `end-of-run.md`, which help when you want to know why something was built the way it was.

The run doesn't mark its tasks as done, because the work isn't merged yet. After you merge, run `mason progress done <task>` for the finished ones, or `mason where` will still list them as not done.

It also keeps count of what the run cost. `log.jsonl` in the run folder has the turns and tokens its agents used, and `.loremason/build-stats.jsonl` gets one line for the whole run, so that runs can be compared. The one in our example took 83 minutes. It built six tasks, and all of its briefs passed the first time. Of its 91 agents, 36 only ran commands.

## Building a single task by hand

Sometimes you want to stay closer to the work, or you have one task and no PRD. foreman has skills for doing the steps one at a time, with you deciding when to go on.

1. **Get the task accepted.** `foreman:draft-task` writes it up from your conversation, and `foreman:review-task` looks for problems. You accept it. The agents that plan and build check for that with `mason gate`, and are told to refuse a task that isn't accepted.
2. **Agree on the change.** If the task changes code, `foreman:draft-change-contract` writes a *change contract*. It lists the symbols that will change, with code examples and tests for the scenarios. It's reviewed first, and then you accept it, before any code is written.
3. **Plan and build.** `foreman:planner` cuts the work into briefs, and `foreman:implementer` builds them. When there's a change contract, the first brief writes the tests, and they fail until the later briefs make them pass. A build run can't work that way, because it expects a brief's test to pass as soon as the brief is done.
4. **Review.** `foreman:review-change` has a separate agent compare the result with the task. What to do about its findings is up to you.

`mason run` isn't involved here, so there's no separate check of a brief on a fresh copy. The implementer runs the brief's test and reports the result, and the reviewer is the one who can catch a mistake in that.

The main difference is where you come in. By hand, you approve the design of a task before it's built. In a build run nobody waits for you to read the plan.

## Where to look in the code

`plugins/foreman/skills/build/build.workflow.js` has the order of the steps and what the agents are asked. It reads top to bottom and is the best place to start. Their standing instructions are in `plugins/foreman/agents/`, and the reviewer's are in `plugins/core/agents/reviewer.md`. `packs/foreman/buildrun/` has the checking and the saved state, and `packs/foreman/gosymbols/` has the tool that maps Go code.
