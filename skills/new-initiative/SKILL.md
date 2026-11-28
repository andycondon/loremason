---
name: new-initiative
description: Create an initiative record for a new body of work. Use when the user wants to start, open or set up an initiative, project or workstream in the graph.
---

# New initiative

1. Get the title, purpose and goals from the user. If the purpose or goals weren't given, ask. Don't invent them.
2. Run `mason new initiative --title "<title>"`. It prints the new file's path. The initiative's `slug` is filled in from the title; read it back from the file.
3. Edit the file: set `purpose` to one or two sentences and `goals` to a list with one line per goal. Replace the template's placeholder body with any longer explanation the user gave, or delete it.
4. Run `mason sync`, then `mason validate`. Fix what it reports about the record you just wrote. Report any other error without editing those records.
5. Report the new record's ID and slug. Other skills take the slug in `--part-of` and `--initiative`.

## Rules

- Write only with `mason` and your own file edits. No scripts, heredocs or `sed` on record files.
