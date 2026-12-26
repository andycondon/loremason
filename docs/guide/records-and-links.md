# Adding and changing records

loremason keeps what a project knows and has decided as *records*. Each is a markdown file about one thing, such as a question or a task, with links to other records. [How records and links work](../internals/records-and-links.md) explains what's behind them.

The examples come from a project about `validate`, a program that checks files (not `mason validate`).

## Ask Claude to add one

With the loremason plugin in Claude Code, say what you want to keep:

| What you have | What to ask |
|---|---|
| A question to settle later | "Capture this question" |
| A choice you've made | "Record this decision" |
| Something you learned | "Record this finding" |
| A loose thought | "Capture this idea" |
| Work to be done | "Create a task for this" |

Claude gives you the record's ID. Read what it wrote: loremason can't tell whether it makes sense.

A decision or task starts as `proposed`. If you agree with it, accept it with `mason status accepted <id>`.

## Find and read one

```text
mason find unreadable
mason show req_5txk3a
```

`mason find` searches titles and the text below the header, not a question's wording. `mason show` prints one record, then its links in both directions (shortened here):

```text
req_5txk3a  requirement  accepted  Unreadable files are reported clearly

links out:
  part_of  prd_4e8gam  prd  accepted  A validate that never crashes

links in:
  implements  task_9w4hzd  task  accepted  Report unreadable files clearly
```

## Add one by hand

1. Create the file. `mason new task --help` lists the flags for links.

   ```text
   mason new task --title "Say how many files were unreadable" \
     --part-of robust-validate --implements req_5txk3a
   ```

   `robust-validate` is the short name of an *initiative*, a goal that groups the work.

2. Open the file it names and replace the template with your text.
3. Run `mason sync`, which fills in the parts loremason looks after.
4. Run `mason validate`, which reports mistakes.

When you edit a file yourself, nothing runs the last two for you.

## When `mason validate` complains

Each line says where the problem is (wrapped here):

```text
graph/task/task_2m6ze4.md:4: error: `status` is `approved`; it must be one of
  proposed, leaning, accepted, rejected, deprecated, superseded
graph/task/task_2m6ze4.md:8: error: unknown field `implemets`; did you mean
  `implements`?
```

Correct the errors and run `mason sync` again, because it skips a file with errors like these. A warning may be fine as it is.

## Change one

Edit the file, then run `mason sync` and `mason validate`. [Rules for records](../reference/records.md) says what each type needs.

If other work is built on the record, or it's an accepted decision or requirement, `mason validate` may say that "the meaning changed, but revision 1 is sealed". Undo the edit and open a revision first, as [Keeping work up to date](staying-current.md) shows.

To drop a task, decision, plan, PRD (product requirements document) or requirement, run `mason status rejected <id>`. For an idea, use `dropped`. Don't delete the file, because links to it would break.

## What could cost you work

**The Requirements list in a PRD.** `mason sync` writes it from the requirement records and replaces what you typed there. Change the requirement's own file instead.

**Pages under `initiatives/`.** `mason pages` writes them from the records, so your edits there are lost.

**A task moved to a GitHub issue.** Its text is only in the issue. Change it there.

**Merging branches.** Git can merge cleanly and still leave a link to a record that one branch deleted. After each merge, run `mason sync`, `mason validate` and `mason stale`.
