# Building from a PRD

A build run takes a PRD (product requirements document) you've accepted and builds it without stopping to ask you anything. You get a branch to merge, and a list of what still needs you. [How a build run works](../internals/build-runs.md) explains what happens in between. You can also [build one task by hand](building-one-task.md).

## Before you start

You need the foreman plugin in Claude Code and an accepted PRD. Then check three things about the product:

- **It's in `.loremason/config.yaml`** in your workspace, with its folder. foreman has toolsets only for `go`, `javascript` and `markdown`, so leave `toolsets` out for another language. Only the `go` one checks formatting and compiling.

  ```yaml
  products:
    myapp: ../myapp
  toolsets:
    myapp:
      - toolset: go
        paths: [.]
  ```

- **Its development guide gives the command that runs all the tests.**
- **Its default branch is checked out,** and your work is committed. To start from another branch, add `--from-branch <branch>`.

## Start it

In Claude Code, in your workspace:

```text
/foreman:build prd_3ynd38 myapp
```

You can ask Claude how the run is going. It's told to say where each task stands, such as `building` or `finished`.

If the run is interrupted, give the same command again. It continues from what it saved.

## Read the final list

Claude is told to sum up `end-of-run.md`, which is in the run's folder under `.loremason/runs/`. If your workspace is a git worktree, look in its main checkout. A shortened example:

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

**Stopped.** If the code is broken, fix it in the run's own copy of it, under `.worktrees/`, and commit the fix. If the task conflicts with something you accepted, or goes past the PRD, change one of them. A PRD you revise has to be accepted again. Then give the build command again.

**Left open.** A brief is one part of a task. If one failed twice, that part may be missing even though the task finished. Building again won't retry it, so ask Claude to finish it on the branch. Do the same for slow tests that failed. Other entries, such as review findings that weren't fixed, are for you to judge.

**Decisions to make.** Where the PRD can be read two ways, the run is told to pick one, build it and propose the decision. Accept it with `mason status accepted dec_2709z7`. If you reject it, the code has to change.

## Check before you merge

**Missing work.** `mason where <initiative>` lists requirements that no task implements. Nothing checks that the tasks cover all of the others, so compare those with what you got.

**Late fixes.** Fixes made after the code review are tested but not reviewed, so read them.

**Stopped tasks.** Their code is on the branch too, and merging brings it in.

**Other repositories.** A run builds in one repository. If a requirement needs another one, you still have to get that part built. Claude is told to name the task.

## Merge

Merge the branch yourself, then mark the finished tasks done:

```text
mason progress done task_qngvz5
```

Once every task has finished, don't give the build command again. It would start a new run of the whole PRD.
