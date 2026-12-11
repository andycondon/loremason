---
name: record-finding
description: Record a finding, something learned that a later session would want. Use when you learn a fact, constraint or surprise worth keeping, or the user asks you to note, record or save what was found.
---

# Record a finding

1. Run `mason session`. If it prints an initiative, use it and say which one. If it prints nothing, ask the user which initiative the finding belongs to, take its slug, and run `mason session <slug>`. If `mason session` fails because no session is named, tell the user the finding can't be traced to an initiative without one, and record it unattached only if they agree.
2. Run `mason new finding --title "<one-line statement of what was learned>"`. It attaches the finding to this session's activity, so the finding traces back to the session's initiative. Leave out `--initiative`.
3. Edit the file's body: what was learned, how it was found, and what it affects. Say only what you saw. Don't invent detail.
4. Run `mason sync`, then `mason validate`. Fix what it reports about the record you just wrote. Report any other error without editing those records.
5. Report the new finding's ID.

If `mason new` fails with "the session's activity belongs to another initiative", you passed `--initiative` for a different initiative than the session's. Don't drop the finding. Ask the user whether it belongs to the session's initiative, and if so rerun without the flag.

If `mason` prints a note that the finding isn't attached to a session, the record is still valid. Mention the note.

## Rules

- Write only with `mason` and your own file edits. No scripts, heredocs or `sed` on record files.
