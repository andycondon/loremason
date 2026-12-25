---
name: build
description: "Start a build run from an accepted PRD that writes and accepts its tasks, then plans, builds and reviews each in turn without stopping for the person, on one worktree and branch. Running it again resumes the unfinished run. Pass the PRD's ID, the product id and, if wanted, a branch to start from."
argument-hint: "<prd ID> <product id> [--from-branch <branch>]"
---

# Build from an accepted PRD

A build run asks the person nothing. `mason run` keeps its state in a run folder; a workflow script starts the thinking agents. You start it, record its transcripts, end it and report.

## Starting

1. **Check the arguments.** The PRD's ID and the product id are required; if one is missing, say which and stop. The person may name the branch a new run starts from, as `--from-branch <branch>` or in their own words. For any other argument, such as `--from`, `--to` or `--task`, say "<argument> is not an option: a build run takes a PRD ID, a product id and optionally a branch to start from, and running it again resumes where it stopped" and stop before running anything.
2. **Check the PRD.** Run `mason show <prd>`. If its status isn't accepted, say "<prd> is <status>; a build run starts from an accepted PRD" and stop.
3. **Start the run.** From the workspace, run `mason run start --prd <prd> --product <product id>`, adding `--from-branch <branch>` only when one was named. Keep its printed JSON whole. If it refuses (say, the folder isn't on the default branch), give its message as is and stop: never pick or switch a branch, or retry. When `tasks` is empty, tell the person it started from `baseBranch` at `baseCommit`; with no `baseBranch`, give the commit alone, not the run's `branch`.

## Resuming

Take the same steps. `mason run start` takes up an unfinished run instead of making one; it keeps the commit it began from, even when a branch is named. It puts a missing worktree back, clears what a cut-off pass left uncommitted and prints where every task stands. The workflow goes on:

| A task that was | Keeps | Does again |
|---|---|---|
| waiting or planning | nothing | the plan and its review |
| building | the plan and the briefs that passed | the other briefs |
| built, in review | the plan and all its briefs | the code review and its fixes |
| stopped | as for where it stopped | the rest |
| finished | everything | nothing |

A run's records go to the same checkout, wherever you start it again.

## Running

1. **Copy the script.** Copy `build.workflow.js` from this skill's base directory into the run folder, replacing any earlier copy. The workflow tool won't run it from the plugin's install folder.
2. **Start the workflow** on that copy with the session's workflow tool. Its args object: `run`, the JSON `mason run start` printed, as an object; and `pluginRoot`, the foreman plugin's root, two levels above this skill's base directory.
3. **Record the pass.** As soon as the tool reports where it keeps the agents' transcripts, run `mason run log-pass --run <run folder> --transcripts <that folder>`.

What the workflow does:

- When the run has no tasks, one agent writes them with their blockers, accepts them as `run:<run id>` and saves them.
- One agent plans each task, in briefs without code. One review checks for a missed scenario, overlap, contradiction or lost data. Briefs are built in parallel waves, each retried once, on a stronger model.
- The full test suite runs on the built task, with one repair, then mutation testing of its changes. The code gets one review and one round of fixes, none if every finding is wording or taste.
- A task stops only when it contradicts something accepted, goes past the PRD's scope, changes a public interface the PRD doesn't call for, has code broken after the repair, or has a step that fails twice. Its commits stay, the tasks blocked by it wait, and the others are built.

**Status updates.** Asked how the run is going, run `mason run status --run <run folder>` and report each task by its `state`, in those words. Never call a task done or finished unless its state is `finished`.

## Reporting

The workflow returns `ok`, `problem` and `runFolder`. When it returns, or ends without a result:

1. Run `mason run end --run <run folder>`. It writes `<run folder>/end-of-run.md` and the run's line of stats, and marks the run finished only when every task is, so the others can still be taken up.
2. Read `end-of-run.md` and tell the person from it what stopped and why, what that holds back, what was left open, and the decisions to make: every proposed decision on the PRD's requirements. Those are theirs to accept or reject.
3. When `ok` is false, or there was no result, give the problem too.
4. When a task isn't finished, say that running the build again takes up the same run.
5. Run `mason show <prd>`. For each of its requirements, name any task that implements it and isn't in the run: it is for another repository, and still to build.

Name the run's `branch`, `worktree` and `workspace` (its records), from what `start` printed. Merging the branch is the person's.
