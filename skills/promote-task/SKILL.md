---
name: promote-task
description: Promote a task to a GitHub issue and record the issue in the graph. Run only when the user asks to promote or file a task.
disable-model-invocation: true
---

# Promote a task to a GitHub issue

The task stays whole in the graph. The issue is a copy for a repo's workflow, tracked by an `artifact` record.

1. Read the task with `mason show <task>`. Take the repo from the user as `owner/repo`; if they gave none, `gh` uses the one the current checkout resolves to.
2. Run `gh issue create --title "<task title>" --body "<task body>"`, adding `--repo <owner/repo>` when given. The body is the task's Outcome and Approach. `gh` prints the issue's URL; its number is the end of that URL.
3. Run `mason new artifact --title "<owner/repo>#<n>"`, using the repo `gh` created the issue in. Edit the artifact: set `kind: issue` and `url` to the issue's URL.
4. Edit the task: add the artifact's bare ID under `tracked_in`, as a block list item. Leave the rest of the task as it is.

   ```yaml
   tracked_in:
     - art_xxxxxx
   ```

5. Run `mason sync`, then `mason validate`. Fix what `validate` reports. `mason show <task>` now lists the issue.
6. Report the issue's URL and the artifact's ID.

## Rules

- If `gh issue create` fails, stop and report. Don't create the artifact.
- Write only with `mason`, `gh` and your own file edits. No scripts, heredocs or `sed` on record files.
