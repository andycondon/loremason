# Tracking tasks on GitHub

You can move a task into a GitHub issue, so that people follow it there. foreman calls this *promoting* the task. [Asking GitHub](../internals/answering-questions.md#asking-github) explains how loremason reads the issue afterwards.

**Promoting wipes the task's text and progress from your workspace.** No `mason` command brings them back.

The examples come from a project about `validate`, a program that checks the files in a folder.

## Before you start

You need the foreman plugin, and `gh`, GitHub's command line tool, logged in. Then:

1. Finish the task's text. Its intent and acceptance criteria can't be empty.
2. Commit it, so that git keeps a copy.

## Promote it

In Claude Code, in your workspace, name the task and the repository:

```text
/foreman:promote-task task_9w4hzd acme/validate
```

Claude is told to show you the text and ask before it files anything. Look at the warnings too:

```text
mason: warning: task_9w4hzd: record ID req_5txk3a won't work in an issue
```

Change the text before you say yes. A later edit to the task isn't in the issue, and can be wiped.

Then compare the issue with what you approved. `mason hollow`, the command that empties the task, doesn't look at the issue. Commit the changed records.

**If it stops after filing the issue,** don't start again, or you get a second issue. Give Claude the issue's address and ask it to finish.

## Know what lives where

The issue holds the text, and says whether the work is done. The task's record keeps its ID, title, links and status, such as `accepted`.

Change the text in the issue's description, because loremason doesn't read comments.

`mason where` lists the task under "promoted". It can be [five minutes behind](../reference/configuration.md), so add `--refresh` to ask GitHub now.

## When the issue changes

`mason where <initiative> --refresh` says so:

```text
its issue changed since it was last acknowledged; acknowledge it with mason rehash art_09rv04
```

1. Run `mason rehash art_09rv04` to see what changed.
2. If you agree with it, give a reason:

   ```text
   mason rehash art_09rv04 -m "Every file was always meant"
   ```

3. `mason stale` now lists the work built on the task, such as its plan. [Re-check each one](staying-current.md#deal-with-the-list).

Do this before anyone builds the task. Until step 2, `mason gate`, the check before building, lets the old plan through with the new text.

Don't edit `acked_fp` in the record by hand: that hides the change and keeps no reason. Nothing compares the issue with the requirement, so do that yourself.

## When the issue is closed

The task counts as done, and tasks that wait for it are free to start. loremason doesn't look at why it was closed: "not planned" counts as done too. If you dropped the work, also run `mason status rejected task_9w4hzd`.

Rejecting a task doesn't close its issue.

## When GitHub can't be reached

loremason uses the last copy it fetched, and says so:

```text
shown from the copy fetched 2h ago; GitHub couldn't be reached
```

A computer that has never fetched the issue shows only its title. There, `mason gate` refuses the task until GitHub answers.

## When the issue is gone

If the issue was deleted, or your account can't see it, `mason where` says it "couldn't be found or read", and `mason gate` refuses the task. First check that `gh` uses the right account.

If it really is gone, look for the text in two places: the last commit before you promoted the task, and `.loremason/cache/issues/` on a computer that has read the issue. That folder isn't in git.
