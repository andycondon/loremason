---
name: new-task
description: Create a task record for a piece of work. Use when the user wants to add, capture or plan a task in an initiative.
---

# New task

A task says what behavior is wanted, not how to build it.

1. Run `mason session`. If it prints an initiative, use it and say which one. If it prints nothing, ask the user which initiative the task belongs to, take its slug, and run `mason session <slug>`. If `mason session` fails (no session is named, or `LOREMASON_INITIATIVE` names nothing), ask the user which initiative it is and pass `--part-of <slug>` instead.
2. Get the title and the intended outcome from the conversation, asking for what's missing. Don't invent content.
3. Run `mason new task --title "<title>"`. It files the task under the session's initiative, so leave out `--part-of` unless the user names a different initiative; then pass that one's slug. Add `--implements <requirement>` when the user names a requirement, and `--blocked-by <record>` for each record the task waits on (repeatable). `mason new task --help` lists every link flag.
4. Edit the file's body:
   - `## Outcome`: what will be true when the task is done, in terms of behavior someone can observe.
   - `## Approach`: how the user wants it done, if they said. Leave it empty rather than guess, and keep it to direction, not code.
5. Run `mason sync`, then `mason validate`. Fix what it reports about the record you just wrote. Report any other error without editing those records.
6. Report the new task's ID.

## Rules

- Write only with `mason` and your own file edits. No scripts, heredocs or `sed` on record files.
