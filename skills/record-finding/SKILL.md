---
name: record-finding
description: Record a finding, something learned that a later session would want. Use when you learn a fact, constraint or surprise worth keeping, or the user asks you to note, record or save what was found.
---

# Record a finding

1. Work out which initiative the finding belongs to, from the conversation or by asking. Take its slug. (`LOREMASON_INITIATIVE`, when set in the environment, is only the fallback; pass the flag anyway.)
2. Run `mason new finding --title "<one-line statement of what was learned>" --initiative <slug>`. It attaches the finding to this session's activity, so the finding traces back to the initiative.
3. Edit the file's body: what was learned, how it was found, and what it affects. Say only what you saw. Don't invent detail.
4. Run `mason sync`, then `mason validate`. Fix what it reports about the record you just wrote. Report any other error without editing those records.
5. Report the new finding's ID.

If `mason new` fails with "the session's activity belongs to another initiative", the session already belongs to a different initiative than the one you passed. Don't drop the finding. Ask the user whether it belongs to the session's initiative, and if so rerun with that initiative's slug.

If `mason` prints a note that the finding isn't attached to a session, the record is still valid. Mention the note.

## Rules

- Write only with `mason` and your own file edits. No scripts, heredocs or `sed` on record files.
