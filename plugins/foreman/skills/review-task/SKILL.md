---
name: review-task
description: "Review a task record against the intent-first shape, through the `foreman:task-reviewer` agent, without changing it. Use after a task is drafted or edited, before planning or promotion. Pass the task's ID."
argument-hint: "<task id>"
context: fork
agent: foreman:task-reviewer
---

Review task $ARGUMENTS and report findings; change nothing.
