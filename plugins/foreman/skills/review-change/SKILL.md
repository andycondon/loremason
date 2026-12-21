---
name: review-change
description: "Review a code change against its task, through the `loremason:reviewer` agent with foreman's checklist. Use after a task is built, before it merges. Pass the task's ID and the change (a branch, a commit range or a worktree path), and its report if there is one."
argument-hint: "<task id> <branch, commit range or worktree> [the change's report]"
---

# Review a change

This is foreman's lens on the core's `loremason:reviewer` agent: the reviewer reviews any change against its intent, and this skill adds the checks foreman knows about code.

1. **Check that the core plugin is installed.** If `loremason:reviewer` isn't among the agents you can start, say: "The loremason core plugin isn't installed, so there's no reviewer to run. Install it with `claude plugin install loremason@loremason`." Then stop: start no agent, report no review and write no record.
2. **Start the `loremason:reviewer` agent** with this brief, and nothing about why the author made their choices:
   - **Intent:** the task's Intent and Acceptance criteria, read with `mason show <task>`.
   - **What to read:** the change ($ARGUMENTS), the repository's development guide, and the change's report if one was given. If the task has an accepted change contract (an accepted plan record derived from it), name it as the approved change contract. When the change adds, moves or deletes a test, give the reviewer the `foreman:testing-method` skill's text, word for word, for how those tests are judged: load the skill in this session and paste it in, since the reviewer can't load a skill.
   - **Checklist**, word for word:
     1. Untyped data past the boundary (a map or raw string parsed again inside the code), and callers reaching through types to their fields' insides.
     2. A type or field name written as a string literal in generic code, where `types.yaml` could declare it.
     3. Tests: is each rule proven in the package that owns it; is an integration test the only proof of a rule; would a test still pass without its rule; does each test the change adds, moves or deletes follow the method in the `foreman:testing-method` skill, with the repository's development guide giving the repo's own departures from it (name each that departs, with the skill's section heading or the guide's file:line).
     4. Doc comments: true of today's code; say how it differs from its neighbours; name what callers need.
     5. Each acceptance criterion of the task has a verification in the change's report; name any that hasn't.
3. **Pass the reviewer's report back unchanged.** Don't fix anything it finds.
