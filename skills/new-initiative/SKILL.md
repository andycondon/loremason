---
name: new-initiative
description: Create an initiative record for a new body of work. Use when the user wants to start, open or set up an initiative, project or workstream in the graph.
---

# New initiative

1. Get the title, purpose and goals from the user. If the purpose or goals weren't given, ask. Don't invent them.
2. Run `mason new initiative --title "<title>"`. It prints the new file's path. The initiative's `slug` is filled in from the title; read it back from the file.
3. Edit the file: set `purpose` to one or two sentences and `goals` to a list with one line per goal. Replace the template's placeholder body with any longer explanation the user gave, or delete it.
4. Run `mason sync`, then `mason validate`. Fix what it reports about the record you just wrote. Report any other error without editing those records.
5. Report the new record's ID and slug. Say whether the new initiative is now the session's initiative, or which initiative the session keeps. A new initiative takes over from `LOREMASON_INITIATIVE`: with a named session and no activity initiative, it binds even when the variable is set. An initiative the session already has is kept. `mason new` prints a note on stderr when the session is named, and nothing when it isn't. Other skills take the slug in `--part-of` when the work belongs to a different initiative than the session's.

## Rules

- Write only with `mason` and your own file edits. No scripts, heredocs or `sed` on record files.
