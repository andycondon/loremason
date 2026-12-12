---
name: capture-idea
description: Record an idea from the conversation as an open idea record, part of an initiative. Use when the user voices a loose thought worth keeping before the PRD, or asks to capture, note or keep an idea.
---

# Capture an idea

Run this in the main session: it needs the conversation. It writes one idea, `open` and part of one initiative. An idea is a loose thought that may feed a PRD. It is never accepted, and only the person drops it.

1. Find the initiative. An idea always belongs to one, so write nothing until you have it. Run `mason session`.
   - If it prints an initiative and the user named none, or named that one, use it and say which one.
   - If it prints an initiative and the user named another slug, run `mason where <slug>` and pass `--part-of <slug>` in step 3. Say which initiative you used.
   - If it printed nothing or failed, and the user gave a slug, run `mason session <slug>`. If that fails because no session is named, run `mason where <slug>` and pass `--part-of <slug>` in step 3. Say which initiative you used.
   - If `mason session <slug>` or `mason where <slug>` fails because no record has that slug, tell the user no initiative has the slug `<slug>`, and stop: write nothing.
   - If the user gave none and `mason session` printed nothing or failed, ask the user which initiative the idea belongs to, and write nothing until they answer. Then go on as for a slug they gave. If they name none, tell them an idea needs an initiative, and stop: write nothing.
2. Take the thought from the conversation, without inventing any of it: the person's own words, quoted exactly, and a one-line summary of them for the title. If the conversation holds more than one thought, ask which to keep; capture each as its own idea only when the user asks.
3. Run `mason new idea --title "<one-line summary of the thought>"`. It files the idea under the session's initiative and attaches it to the session's activity, so leave out `--part-of` unless step 1 said to pass it. Never pass `--initiative`.
4. Write the body, and nothing else:

   ```markdown
   Said by <person> on <date>: "<their words>".
   ```

   `<person>` is the name the conversation gives whoever said it; if it gives none, write `the user`. Don't guess a name.

   Add a line on what it came up in, only when the conversation makes that plain. Don't add options, a plan, or your own view of the idea.
5. Run `mason sync`, then `mason validate`. Fix what it reports about the record you just wrote. Report any other error without editing those records.
6. Report the new idea's ID and title, and the initiative it is part of. Say it is `open`: the person drops it with `mason status dropped <id>`, and a PRD takes it in by linking to it with `draws_on`.

If `mason` prints a note that the idea isn't attached to a session, the record is still valid. Tell the user the idea isn't attached to a session.

## Rules

- Write only `open`. Never drop, accept or otherwise change the idea's status, and never link a PRD to it.
- Don't change any record but the idea you write. `mason session` and `mason new` may write the session's activity; that is theirs.
- Write only with `mason` and your own file edits. No scripts, heredocs or `sed` on record files.
