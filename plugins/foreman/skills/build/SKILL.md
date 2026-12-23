---
name: build
description: "Start a build run from an accepted PRD that writes and accepts its tasks, then plans, builds and reviews each in turn without stopping for the person, on one worktree and branch. Running it again for the same PRD and product resumes the unfinished run. Pass the PRD's ID and the product id."
argument-hint: "<prd ID> <product id>"
---

# Build from an accepted PRD

A build run asks the person nothing. `mason run` keeps its state in a run folder; the workflow script in this skill's base directory starts the agents that do the thinking. You start it, record where its transcripts are, end it and report.

## Starting

1. **Check the arguments.** Exactly two: the PRD's ID and the product id. If one is missing, say which and stop. If there is any other, such as `--from`, `--to` or `--task`, say "<argument> is not an option: a build run takes a PRD ID and a product id, and running it again resumes where it stopped" and stop before running anything.
2. **Check the PRD.** Run `mason show <prd>`. If its status isn't accepted, say "<prd> is <status>; a build run starts from an accepted PRD" and stop.
3. **Start the run.** From the workspace, run `mason run start --prd <prd> --product <product id>`. It makes the run, with its run folder, worktree and branch, and prints it as JSON. Keep that output whole: its `runFolder` is used below. If it refuses, give its message and stop.

## Resuming

There is nothing extra to do: take the same steps. When the PRD and product have a run that isn't finished, `mason run start` takes it up instead of making one. It puts a missing worktree back, clears what a cut-off pass left uncommitted and prints where every task stands. The workflow goes on from there:

| A task that was | Keeps | Does again |
|---|---|---|
| waiting or planning | nothing | the plan and its review |
| building | the plan and the briefs that passed | the other briefs |
| built, in review | the plan and all its briefs | the code review and its fixes |
| stopped | as for where it stopped | the rest |
| finished | everything | nothing |

A run keeps the checkout its records go to, so starting it again from another checkout writes them in the same place.

## Running

1. **Copy the script.** Copy `build.workflow.js` from this skill's base directory into the run folder, replacing any copy an earlier pass left. The workflow tool won't run a script from the plugin's install folder.
2. **Start the workflow** on that copy with the session's workflow tool. Its args are an object with two fields: `run`, the JSON `mason run start` printed, as an object; and `pluginRoot`, the foreman plugin's root, two levels above this skill's base directory (`../..`).
3. **Record the pass.** As soon as the tool reports where it keeps the agents' transcripts, run `mason run log-pass --run <run folder> --transcripts <that folder>`.

What the workflow does, so you can answer questions about it:

- When the run has no tasks, one agent writes them with their blockers, accepts them as `run:<run id>` and saves them.
- One agent plans each task, in briefs without code. One review checks for a missed scenario, overlap, contradiction or lost data. Briefs are built in parallel waves, each retried once, on a stronger model.
- The full test suite runs on the built task, with one repair, then a mutation tool on its changes. The code gets one review and one round of fixes.
- A task stops only when it contradicts something accepted, goes past the PRD's scope, changes a public interface the PRD doesn't call for, has code still broken after the repair, or has a step that fails twice. Its commits stay, the tasks blocked by it wait, and the others are built.

**Status updates.** When the person asks how the run is going, run `mason run status --run <run folder>` and report each task by its `state`, in those words. Never call a task done or finished unless its state is `finished`: a task that is "built, in review" is neither.

## Reporting

The workflow returns `ok`, `problem` and `runFolder`. When it returns, or ends without a result:

1. Run `mason run end --run <run folder>`. It writes `<run folder>/end-of-run.md` and the run's line of stats, and marks the run finished only when every task is, so the others can still be taken up.
2. Read `end-of-run.md` and tell the person the result from it: what stopped and why, what that holds back, what was left open, and the decisions to make: every proposed decision on the PRD's requirements. Those are theirs to accept or reject.
3. When `ok` is false, or there was no result, give the problem too.
4. When a task isn't finished, say that running the build again takes up the same run.
5. Run `mason show <prd>`. For each of its requirements, name any task that implements it and isn't in the run: it is for another repository, and still to build.

Name the run's branch and worktree, and the workspace that holds its records (`branch`, `worktree` and `workspace` in what `start` printed). Merging the branch is the person's.
