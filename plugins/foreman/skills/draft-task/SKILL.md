---
name: draft-task
description: "Draft a task record from the work discussed in this conversation, through the `foreman:task-drafter` agent. Use when the user wants a task written up and there is a conversation to draw on. Pass as arguments what the person said about the work, in their own words where they matter (not a summary), the initiative slug, and the IDs of records to link."
argument-hint: "<what was said> <initiative slug> <records to link>"
context: fork
agent: foreman:task-drafter
---

# Draft a task

The agent drafts one task from the brief below.

## The brief

$ARGUMENTS

## For the calling session

The agent runs in a fork and doesn't see this conversation. The calling session must put the person's own words about the work, the initiative slug and the records to link into the brief. Never pass an empty brief or call it empty: the agent drafts nothing without an account of the work and a slug.

After the agent reports, show the person its open questions and the proposed decision or finding it listed. When they agree, create them through the usual record skills (a decision with `loremason:record-decision`, which writes it as `proposed`; a finding with `loremason:record-finding`) and link each from the task with `mentions`. If the agent reports that the task isn't attached, tell the person; `mason session <slug>` attaches the next one. If it reports the warning that the initiative's requirements aren't accepted yet, pass it on to the person: the task is drafted, and may need rework once the requirements are accepted.
