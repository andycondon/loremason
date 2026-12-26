# Asking where work stands, and why

When you come back to a project, loremason can tell you what's left, what's next and why something was decided. It works this out from the project's records. [How loremason answers questions](../internals/answering-questions.md) explains how.

The examples come from a project about `validate`, a program that checks the files in a folder.

## See where the work stands

Records are grouped under an *initiative*, a goal with a short name such as `robust-validate`. Ask Claude where the initiative stands, or run this in your workspace:

```text
mason where robust-validate
```

The answer looks like this (shortened):

```text
stage
  building
    missing  2 tasks not done

next up
  task_9w4hzd  task  accepted  Report unreadable files clearly

blocked
  task_d51xh0  task  proposed  Repeat the unreadable files at the end
    waiting on  task_9w4hzd  task  accepted  Report unreadable files clearly

open questions
  q_5wmv6h  question  -  Should an unreadable file change the exit code?
    answer waiting  dec_q78bh1  decision  proposed  Exit with code 1
```

**Stage** is how far the work has got, and what's missing before it moves on. [From an idea to finished work](idea-to-finished-work.md) describes the stages.

**Next up** lists the tasks that aren't waiting for another one, in no order of importance. Some may still need your acceptance: `mason gate <task>` says whether one can be built.

**Blocked** shows what each task is waiting for. When that's done, the task moves to "next up" by itself. If nothing is listed, someone set it to blocked. When it can go on, run `mason progress todo <task>`. If the line says "never releases this task", change the `blocked_by` link in the task's file.

**Open questions** have an answer waiting, or none. If you agree with it, run `mason status accepted dec_q78bh1`. If it replaces an accepted answer, also run `mason status superseded <old decision>`.

The full answer also has the tasks in progress, those moved to a GitHub issue (**promoted**), and the work that [needs a re-check](staying-current.md).

## Find out why something was done

Search for the decision, then open it:

```text
$ mason find reject
dec_6n1xtb  decision  accepted  Reject non-UTF-8 files with a clear error

$ mason show dec_6n1xtb
...
links out:
  answers  q_3fz8km  question  -  How should validate treat non-UTF-8 files?
  relies_on  bel_7k3m9q  belief  held  validate doesn't handle non-UTF-8 input ...
```

Open the question with `mason show` to see the options, or the belief to see its evidence.

`mason find` needs every word you give it, spelled in full: `file` doesn't find `files`. If nobody recorded a reason or linked it, you won't find it this way.

## See what was built on a record

Before you change a requirement, see what rests on it:

```text
$ mason dependents req_5txk3a
1  task_9w4hzd  task  accepted  Report unreadable files clearly  via implements of req_5txk3a
...
```

The number is how many links away the work is. Tasks that are only waiting for a record aren't listed.

## When the answer looks wrong

**A finished task isn't shown as done.** loremason doesn't look at your code. Mark the task with `mason progress done task_9w4hzd`.

**It warns that the graph has errors.** Some records have mistakes, so the answer may be wrong. Fix what `mason validate` reports.

**A record is missing.** It may be on another branch.

**An issue's state is old.** Add `--refresh` to ask GitHub again.

**Your records changed after you only asked.** The first time loremason reads an issue, it notes the version in your records. Commit that.

**The command fails with a database error.** Delete `.loremason/index.db` and try again. It's rebuilt from the records, so you lose nothing.
