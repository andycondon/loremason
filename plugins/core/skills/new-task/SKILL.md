---
name: new-task
description: Create a task record for a piece of work, with its intent, value, scope and Gherkin acceptance criteria. Use when the user wants to write one task now; when there is a conversation to draw on, use `foreman:draft-task`, from the foreman plugin, instead.
---

# New task

A task says what behavior is wanted, not how to build it.

1. Run `mason session`. If it prints an initiative, use it and say which one. If it prints nothing, ask the user which initiative the task belongs to, take its slug, and run `mason session <slug>`. If `mason session` fails because no session is named, ask the user which initiative it is and pass `--part-of <slug>` instead.
2. Get the title and the intent and value from the conversation, asking for what's missing. Don't invent content.
3. Run `mason new task --title "<title>"`. In a named session it also links the task to the session's activity (`generated_by`), as for a finding. Leave out `--initiative` and `--generated-by`. It files the task under the session's initiative, so leave out `--part-of` unless the user names a different initiative; then pass that one's slug. Add `--implements <requirement>` when the user names a requirement, and `--blocked-by <record>` for each record the task waits on (repeatable). A blocker that has no progress, such as a question or a decision, keeps the task blocked; to wait on a question, block on the task that settles it. `mason new task --help` lists every link flag.
4. Edit the body the template wrote. Replace each italic guide line with content:
   - `## Intent`: what will be true when it is done, and who it is for. What, not how.
   - `## Value`: why it is worth doing.
   - `## Scope`: In and Out lists, with each Out's reason.
   - `## Acceptance criteria`: Gherkin scenarios in the gherkin block, each something a person or agent can observe, naming no type, package or file.
   - `## Notes`: only what the builder needs that the criteria can't say. Delete the section if empty.

   Leave a section empty rather than guess, and ask the user for what's missing.

   Keep how the task was shaped (quotes, options weighed, why) out of the task. Put a decision (`loremason:record-decision` skill, proposed, for the user to accept) or a finding (`loremason:record-finding` skill) in its place, and link it with `mentions`.
5. Run `mason sync`, then `mason validate`. Fix what it reports about the record you just wrote. Report any other error without editing those records.
6. If `mason new` printed a note that the task isn't attached to a session, the task is still valid. Mention the note.
7. If `mason new` printed a warning that the initiative's requirements aren't accepted yet, the task is still created. Tell the user, and carry on.
8. Report the new task's ID.

## Rules

- Write only with `mason` and your own file edits. No scripts, heredocs or `sed` on record files.
