# Keeping work up to date

When a requirement changes, the tasks and plans built on it may be wrong. loremason can list them for you, so that you or Claude can look at them again. [How loremason notices something is out of date](../internals/staying-current.md) explains how it knows.

The examples come from a project about `validate`, a program that checks files (not `mason validate`).

## See what is out of date

Ask Claude what is out of date, or run this in your workspace:

```text
mason stale
```

Each entry starts with the record that changed. Indented below it is the work that needs another look (shortened here):

```text
req_5txk3a  requirement  accepted  Unreadable files are reported clearly  r2
  implements  task_9w4hzd  task  accepted  Report unreadable files clearly  (stale)
```

`mason where <initiative>` shows the same list for one initiative, under "needs a re-check".

You have to ask. The everyday commands, `mason sync` and `mason validate`, don't show this list.

## Deal with the list

Ask Claude to "re-check what `mason stale` lists". Its skill for this, `loremason:recheck`, tells it to read each one against the change, then either record why the work is still right or revise it. It's told to leave changes to accepted decisions to you.

Revising a task can put its plan, such as a change contract, on the list next, so run `mason stale` again at the end. Read the reasons Claude gives, because loremason doesn't judge them.

## Change a requirement

Tell Claude what should change and that you want the requirement revised. To do it yourself, open a new revision before you edit:

```text
mason revise req_5txk3a --breaking --reopen
```

Now edit the `statement` in the requirement's file and run `mason sync`. If you edit first, `mason validate` reports an error once work is built on the requirement. Undo the edit, run `mason revise`, and make the edit again.

Tasks and plans are revised the same way, without `--reopen`. Commit them first, because only git keeps their old wording.

Use `--breaking` when work built on the old wording needs another look. Use `--non-breaking` when you only added or clarified something, and that work won't be listed. loremason doesn't check your choice, so use `--breaking` if you aren't sure.

`--reopen` is for a requirement in a PRD (product requirements document) that you've already accepted. It puts the PRD back to proposed. Read the new wording, then accept the PRD again:

```text
mason status accepted prd_4e8gam
```

## What to watch for yourself

**A done task stays done.** If you revise it, it's still marked `done`, and once the list is clear nothing shows that the change was never built. Set it back with `mason progress todo task_9w4hzd`.

**Revised work stays accepted.** A revised task or plan keeps its `accepted` status, even if you haven't seen the new text. Read it before it's built.

**Links nobody wrote.** loremason only follows links between records. If a task depends on a requirement but doesn't link to it, the task won't be listed. A `mentions` link doesn't count.

**Revised decisions.** Revising a decision puts nothing on the list. You have to work out what it affects.

**Changed datasheets and issues.** When a datasheet file or a task's GitHub issue changes, `mason validate` warns about the file, and `mason where` shows the issue. Once you've looked at it, confirm the change with `mason rehash <artifact> -m "<why>"`, where the artifact is the record that points to it. Only then does `mason stale` list the part or the plan. It never lists the designs that use the part, so check those yourself.
