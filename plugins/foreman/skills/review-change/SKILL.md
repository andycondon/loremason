---
name: review-change
description: Review a code change against its task, through the core plugin's `loremason:reviewer` agent with foreman's checklist (untyped data past the boundary, string-literal type names, tests that prove each rule, true doc comments, and a verification for each acceptance criterion). Use after a task is built, before it merges. Pass the task's ID and the change (a branch, a commit range or a worktree path), and the change's report when there is one.
argument-hint: "<task id> <branch, commit range or worktree> [the change's report]"
---

# Review a change

This is foreman's lens on the core's `loremason:reviewer` agent: the reviewer reviews any change against its intent, and this skill adds the checks foreman knows about code.

1. **Check that the core plugin is installed.** If `loremason:reviewer` isn't among the agents you can start, say: "The loremason core plugin isn't installed, so there's no reviewer to run. Install it with `claude plugin install loremason@loremason`." Then stop: start no agent, report no review and write no record.
2. **Start the `loremason:reviewer` agent** with this brief, and nothing about why the author made their choices:
   - **Intent:** the task's Intent and Acceptance criteria, read with `mason show <task>`.
   - **What to read:** the change ($ARGUMENTS), the repository's development guide, and the change's report if one was given. If the task has an accepted code model (a plan record it is `derived_from`), name it as the approved model.
   - **Checklist**, word for word:
     1. Untyped data past the boundary (a map or raw string parsed again inside the code), and callers reaching through types to their fields' insides.
     2. A type or field name written as a string literal in generic code, where `types.yaml` could declare it.
     3. Tests: is each rule proven in the package that owns it; is an integration test the only proof of a rule; would a test still pass without its rule.
     4. Doc comments: true of today's code; say how it differs from its neighbours; name what callers need.
     5. Each acceptance criterion of the task has a verification in the change's report; name any that hasn't.
3. **Pass the reviewer's report back unchanged.** Don't fix anything it finds.
