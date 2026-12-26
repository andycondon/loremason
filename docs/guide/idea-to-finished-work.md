# From an idea to finished work

On the way from an idea to merged code you agree to two things: the decisions behind the work, and a PRD (product requirements document), which says what will be built. [How an idea becomes finished work](../internals/idea-to-finished-work.md) explains what happens underneath.

You can [build a single task by hand](building-one-task.md) instead. A typo needs no task.

You need a [workspace](../../README.md#quick-start) and the loremason and foreman plugins. The examples are about `shelf`, a made-up program that lists your books.

## 1. Keep the idea

An *initiative* groups the records for one body of work. An idea commits you to nothing. Tell Claude:

```text
Start an initiative for my book list
Keep this as an idea: shelf should stop me buying a book I already own
```

## 2. Settle the choices

When you've made a choice, tell Claude:

```text
Record that decision: two books are the same if title and author match
```

Read the decision, with its options and their costs, then accept it:

```text
mason status accepted dec_fmvezc
```

## 3. Agree on the PRD

```text
Draft the PRD for book-list
Review the PRD for book-list
```

Claude is told to list what you haven't decided. Accept that, then ask again.

Tell Claude which problems to fix, then read the PRD and its *requirements*, the things the result must do. If it has an "Existing tools" section, check it: those picks are Claude's, and the build is told to use them. It asks you nothing after this. Accepting the PRD accepts its requirements too:

```text
mason status accepted prd_npse4s
```

## 4. Build it

```text
/foreman:build prd_npse4s shelf
```

This writes the tasks and builds them on a branch. Read [Building from a PRD](build-runs.md) first, for what to set up and what to do if a task stops.

## 5. Check, merge and mark it done

Before you merge, read `end-of-run.md`, the run's final list. It says what to look into and decide. Then try each requirement: nothing checks the result against the whole PRD.

Merge the branch, then mark the finished tasks done:

```text
mason progress done task_gamtgr task_0642kp
```

`mason where book-list` lists what is still missing, or says `every stage met`.

## Turn something down

Use `dropped` for an idea, and `rejected` for a decision, PRD, requirement or task:

```text
mason status dropped idea_whn5mh
```

If you reject a requirement, reject the tasks that serve only that one. Code already written stays.

To replace an accepted decision, record and accept a new one, then set the old one to `superseded`. Then ask Claude which requirements rested on it: they don't change by themselves.

## Change what was built

1. Tell Claude to [change the requirement](staying-current.md#change-a-requirement) and reopen the PRD. Read the new wording, then accept the PRD again.
2. Ask Claude to re-check what `mason stale` lists, and read the task if it was rewritten.
3. Run `mason progress todo task_gamtgr`, or the task still counts as done.
4. If the task has a change contract from before, reject it. Then [build the task by hand](building-one-task.md#2-agree-on-the-change), from step 2.

Don't use the build command here. Once every task has finished, it starts a new run of the whole PRD.

## Turn findings into tasks

A *finding* is a record of something learned. To act on the ones you have:

```text
Group the findings of book-list into tasks
```

`foreman:group-findings` is told to propose groups and draft a task for each one you pick. If there's a PRD, say which requirement each meets. Accept a task, then [build it by hand](building-one-task.md).
