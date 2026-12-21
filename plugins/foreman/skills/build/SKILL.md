---
name: build
description: "Start a build run from an accepted PRD that writes and accepts its tasks, drafts, re-checks and accepts a change contract for each task that needs one, then plans and builds them without stopping for the person, accepting as `run:<run id>`. The run builds all its tasks on one worktree and branch, takes no --from, --to or --task, and running it again for the same PRD and product resumes the unfinished run. Pass the PRD's ID and the product id."
argument-hint: "<prd ID> <product id>"
---

# Build from an accepted PRD

The run's actor is `run:<run id>`. Every acceptance goes through `mason status accepted --by run:<run id> <id>`, and only on a record whose status is proposed, so the run never sets again a status the person set. The run asks the person nothing.

1. **Check the arguments.** The skill takes exactly two arguments: the PRD's ID and the product id. If either is missing, say which is missing and stop. If any other argument is given, such as `--from`, `--to` or `--task`, say "<argument> is not an option: a build run takes a PRD ID and a product id, and running it again resumes where it stopped" and stop, before running anything.
2. **Check the PRD.** Run `mason show <prd>`. If its status isn't accepted, say "<prd> is <status>; a build run starts from an accepted PRD" and stop.
3. **Find the product folder.** It is the folder under the product id in `products` in the workspace's `.loremason/config.yaml`, relative to the workspace's main checkout. If the product id isn't listed, say so and stop.
4. **Find a run to resume.** List the folders `<workspace root>/.loremason/runs/<prd ID>-*/` that hold a `run.json`. Take the latest by folder name (the name ends in the UTC time, so name order is time order) whose `run.json` field `product` is the product id and which holds no `finished.json`.
   - If there is one, this is a re-run: take the run id, run folder, worktree, branch and base commit from its `run.json` (fields `runID`, `runFolder`, `worktree`, `branch`, `baseCommit`), make no new run, worktree or branch, do the two checks below, then go to step 6.
   - Check the worktree: if the worktree folder is missing and `git -C <product folder> rev-parse --verify <branch>` succeeds, re-add it on the existing branch with `git -C <product folder> worktree add <worktree> <branch>` (no `-b`). If the branch is missing too, say "the run's branch <branch> is gone; delete <run folder> to start a new run" and stop.
   - If the worktree exists and `git -C <worktree> branch --show-current` isn't the branch, say so and stop.
5. **Make the run.** Only when there is no run to resume.
   - The run id is `<prd ID>-<UTC time>`, the time from `date -u +%Y%m%dT%H%M%S`.
   - The run folder is `<workspace root>/.loremason/runs/<run id>/`; make it with `mkdir -p`.
   - The base commit is `git -C <product folder> rev-parse HEAD`.
   - The worktree is `<workspace root>/.worktrees/<run id>` and the branch is `<run id>`; make both with `git -C <product folder> worktree add <worktree> -b <branch> <base commit>`.
   - Write `<run folder>/run.json` holding `{"runID", "prd", "product", "productFolder", "worktree", "branch", "baseCommit", "runFolder"}` with their values.
   - Every task of the run builds and commits on this one worktree and branch, in build order; nothing is built in the product folder itself.
6. **Start the workflow script** `build.workflow.js`, in this skill's base directory, with the session's workflow tool. Its args are `{prd, product, productFolder, workspace, runID, runFolder, baseCommit, worktree, branch, pluginRoot}`, where `pluginRoot` is the foreman plugin's root, this skill's base directory two levels up (`../..`). On a re-run the args are the saved run's, and the workflow resumes from what the run folder holds (it skips saved stages, finished tasks and briefs whose gate passed). Before each task's stages the workflow refuses a task that isn't accepted; a blocked task stops only itself and the tasks that depend on it, and its block stays on a re-run until its block file is deleted, and the result lists each block with its reason. A task's briefs build wave by wave: wave 0 (a task with a change contract) first, then each wave's briefs in parallel in the run's one worktree, no two sharing a file, and the workflow reads each brief's commits from git by its `Brief:` line. Each brief, once its wave's implementers have returned, gets the product's fixers and a gate on a throwaway checkout of its last commit (the steps in order, stopping at the first failure, counting only failures that name its own files); the full test suite runs after each wave and must pass after the task's last wave, or the task blocks. When it ends, give its result.
