# Building from a PRD

A build run takes a PRD (product requirements document) you've accepted and builds it without stopping to ask you anything. You get a branch to merge, and a list of what still needs you. [How a build run works](../internals/build-runs.md) explains what happens in between. You can also [build one task by hand](building-one-task.md).

## Before you start

You need the foreman plugin in Claude Code and an accepted PRD. Then check three things about the *product*, the repo to build in:

- **It's in `.loremason/config.yaml`** in your workspace, with its folder. A [toolset](../reference/configuration.md#toolsets) names a language's tools. There are only `go`, `javascript` and `markdown`, so leave `toolsets` out for another language.

  ```yaml
  products:
    myapp: .  # or ../myapp, if your records have their own repo
  toolsets:
    myapp:
      - toolset: go
        paths: [.]
  ```

- **Its development guide gives the command that runs all the tests.**
- **Its default branch is checked out,** and your work is committed. To start from another branch, add `--from-branch <branch>`.

Add `.worktrees/` to your workspace's `.gitignore`: a run keeps its copy of the code there.

## Start it

In Claude Code, in your workspace:

```text
/foreman:build prd_3ynd38 myapp
```

Ask Claude where each task stands.

If it's interrupted, give the same command again to continue.

## Read the final list

Claude is told to sum up `end-of-run.md`, which is in the run's folder under `.loremason/runs/`. A shortened example:

```text
1 of 3 tasks finished, 1 stopped, 1 not built.

## Stopped
- Say why a file can't be read (task_6mrea1): the code is broken, while in review. …

## Left open
### Name the unreadable file (task_qngvz5)
- brief: B2 failed twice: test failed: the file name is missing from the output

## Decisions to make
- A folder with no files is not an error (dec_2709z7)
```

**Own code in place of a tool the PRD names.** The tasks it names depart from the PRD you accepted, so check them before you merge. Planners are only told to report this, so a case can go unlisted.

**Stopped.** Fix broken code in the run's copy, under `.worktrees/`, and commit the fix. If the task conflicts with something you accepted, or goes past the PRD, change one of them. Accept a revised PRD again. Then build again.

**Left open.** A brief is one part of a task. If one failed twice, that part may be missing though the task finished. Building again won't retry it, so ask Claude to finish it on the branch. Do the same for slow tests that failed. Judge the rest yourself.

**Decisions to make.** Where the PRD can be read two ways, the run builds one and proposes the decision. Accept it with `mason status accepted dec_2709z7`. If you reject it, the code has to change.

## Check before merging

**Missing work.** `mason where <initiative>` lists requirements that no task implements. Nothing checks that tasks cover the others, so compare those with what you got.

**Docs.** An agent corrects what the run made wrong in them. Claude reports pages, what is left and any failing tests. If they weren't checked, say "recheck the docs".

**Late fixes.** Nobody reviews fixes made after the review, so read them.

**Stopped tasks.** Merging brings in their code too.

**Other repositories.** A run builds in one. Claude is told to name tasks for others, still to build.

## Merge

Merge the branch, then mark the finished tasks done:

```text
mason progress done task_qngvz5
```

Once every task has finished, don't build again: it would start a new run of the whole PRD.
