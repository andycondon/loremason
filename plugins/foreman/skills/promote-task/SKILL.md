---
name: promote-task
description: Promote a task to a GitHub issue. The issue takes the task's content and the task keeps a link to it. Run only when the user asks to promote or file a task.
disable-model-invocation: true
---

# Promote a task to a GitHub issue

Promoting moves the task's content into an issue. The task is hollowed to its title, its links and one line linking the issue, and its progress is wiped. The issue is then the source of truth, and an `artifact` record tracks it. Tell the user this before filing.

1. Run `mason issue-body <task>`. If it fails, stop and report what it says: the task is already promoted, or it names the sections still to write. Create nothing. Take the repo from the user as `owner/repo`; if they gave none, `gh` uses the one the current checkout resolves to.
2. Show the user the body it printed, and any warnings it wrote to stderr. A warning names a record ID or a relative link that won't work in an issue. Say so, and let the user edit the task first if they want. After any edit made here, go back to step 1 and run `mason issue-body <task>` again: the body to file, the warnings and the readiness check may all have changed.
3. Ask the user to confirm filing this body as an issue. Don't go on until they say yes.
4. Write the body to a file outside the workspace's `graph/` directory, such as a temporary file. Read the task's title from the first line of `mason show <task>`, which is its ID, type, status and title. Run `gh issue create --title "<task title>" --body-file <file>`, adding `--repo <owner/repo>` when given. `gh` prints the issue's URL; its number is the end of that URL.
5. Run `mason new artifact --title "<owner/repo>#<n>"`, using the repo `gh` created the issue in. Edit the artifact: set `kind: issue` and `url` to the issue's URL.
6. Run `mason hollow <task> --tracked-in <artifact>`. It empties the task, adds the `tracked_in` link and re-pins what depends on it.
7. Run `mason show <task> --refresh`. It fetches the new issue into this checkout's cache and records its content as acknowledged on the issue's artifact (`acked_fp`). If it prints a notice that the issue couldn't be fetched, report the notice and go on: the first `mason where` that reaches GitHub records it.
8. Run `mason sync`, then `mason validate`. Fix what it reports about the records you just wrote. Report any other error without editing those records. `mason show <task>` now lists the issue.
9. Report the issue's URL and the artifact's ID. Remind the user that the local task no longer holds the content: changes go to the issue.

## Rules

- Only this skill creates issues. `mason where`, `show`, `find`, `pages` and `gate` read them through `gh`; `mason issue-body` and `mason hollow` are local.
- A skill that changes an issue afterwards runs `mason show <task> --refresh`.
- If `gh issue create` fails, stop and report. Create nothing: no artifact, and no `mason hollow`.
- If a `mason` step fails after the issue exists, report the issue's URL along with the failure, so the issue isn't lost or filed twice. Never run `gh issue create` again for the task. Create the artifact if it is missing, then run `mason hollow`.
- Write only with `mason`, `gh` and your own file edits. No scripts, heredocs or `sed` on record files.
