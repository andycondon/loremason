---
name: promote-task
description: Promote a task to a GitHub issue and record the issue in the graph. Run only when the user asks to promote or file a task.
disable-model-invocation: true
---

# Promote a task to a GitHub issue

The task stays whole in the graph. The issue is a copy for a repo's workflow, tracked by an `artifact` record.

1. Read the task with `mason show <task>`. If it already has `tracked_in`, stop and report the issue it points to; don't file it twice. Take the repo from the user as `owner/repo`; if they gave none, `gh` uses the one the current checkout resolves to.
2. Write the issue body to a file outside the workspace's `graph/` directory, such as a temporary file. The body is the task's own body: its Intent, Value, Scope and Acceptance criteria, and Notes when it has them. Run `gh issue create --title "<task title>" --body-file <file>`, adding `--repo <owner/repo>` when given. `gh` prints the issue's URL; its number is the end of that URL.
3. Run `mason new artifact --title "<owner/repo>#<n>"`, using the repo `gh` created the issue in. Edit the artifact: set `kind: issue` and `url` to the issue's URL.
4. Edit the task: add the artifact's bare ID under `tracked_in`, as a block list item. Leave the rest of the task as it is.

   ```yaml
   tracked_in:
     - art_xxxxxx
   ```

5. Run `mason sync`, then `mason validate`. Fix what it reports about the record you just wrote. Report any other error without editing those records. `mason show <task>` now lists the issue.
6. Report the issue's URL and the artifact's ID.

## Rules

- If `gh issue create` fails, stop and report. Don't create the artifact.
- If a `mason` step fails after the issue exists, report the issue's URL along with the failure, so the issue isn't lost or filed twice.
- Write only with `mason`, `gh` and your own file edits. No scripts, heredocs or `sed` on record files.
