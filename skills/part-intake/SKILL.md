---
name: part-intake
description: Turn a datasheet into a part record. Checks whether the sheet is already held, files it with its checksum, has the part-intake agent extract and write the record, and has the part-spot-check agent confirm a sample of values. Use when the user gives a datasheet path or URL, or asks to add, file or read up a part.
argument-hint: "<datasheet path or URL, or a part number> [what the values are needed for]"
---

# Part intake

A part record keeps one part's datasheet facts together: ratings with their pages, package and pinout, errata, and what wasn't read. It belongs to no initiative, so any board can use it. A design's own numbers (a drop at our current, a margin against our supply, why we picked or rejected the part) don't go in it; they go in that design's records, which `mention` the part.

You run the cheap, exact steps here and leave the PDF to the agents, so the datasheet never fills this session's context.

## Before you start

- `pdftotext`, `pdftoppm` and `pdfinfo` (Homebrew's `poppler`) and `shasum` must be on PATH. If one is missing, say which and stop.
- The datasheet folder is `datasheets/` at the workspace root, unless the workspace's CLAUDE.md names another. Held sheets are named `<manufacturer>-<part or series>.pdf`, lowercase, with hyphens.
- Work in a scratch directory outside the workspace for downloads and the extraction file.

## 1. Is it already held?

Do this before asking anyone for a sheet. Asking for a sheet the workspace already has wastes the person's time.

1. **By part.** `mason find <part number>`. A part record of type `part` for the same part means it is already filed: show it and stop, unless the user wants it read again (then go to step 3 with that record as the one to revise).
2. **By content.** Get the file: a path the user gave, or a download of the URL into scratch (`curl -fL -o <scratch>/<name>.pdf <url>`). Run `shasum -a 256 <file>`, then `grep -rl "sha256: <sum>" graph/` to find a file artifact with that checksum. If one exists, the sheet is held: name the artifact, and the part records that link to it (`mason show <artifact>` lists links in). Don't file it twice. If none exists, the sheet may still sit in the workspace unrecorded, such as in a board's own sources folder: hash the PDFs already there (`find . -name '*.pdf' -not -path './.worktrees/*' -exec shasum -a 256 {} +`) and name any copy you find. When the user asked for a sheet by part number, that copy is the sheet to file; don't ask for it.
3. **By name.** If a held sheet has the name you'd give this one but a different checksum, it is probably another version of the same document. Tell the user both versions (the dates or revisions printed on them) and ask whether to replace the held one. A revised sheet replaces the held one in place, under the same artifact: copy it over the old file, and `mason validate` then warns on the artifact, naming the records that cite it. Re-read each of those (step 3, revising the part record), then update the artifact's `sha256`. Don't hold two versions side by side.

**When the sheet is missing and you need one,** say exactly which document (manufacturer, part number and the document's title), why it matters (which values, for which record), and give a direct link to the maker's page for it if you know one. Say if the link is a guess. Never ask just for "the datasheet".

## 2. File the sheet

1. Copy it to `datasheets/<manufacturer>-<part or series>.pdf`.
2. `mason new artifact --title "<Manufacturer> <part or series> datasheet"`. In the new file set `kind: file`, `url:` (where it was downloaded, or `""` when someone supplied it), `path:` (the workspace-relative path) and `sha256:` (from step 1).
3. `mason sync`, then `mason validate`. The artifact must check clean.

## 3. Extract and write

Start the `loremason:part-intake` agent. Its brief names:
- the datasheet's workspace path and its artifact ID;
- which part to file, when the sheet covers a series (the exact part number);
- what the values are needed for, if the user said, so it reads those sections first;
- the workspace path (it runs `mason` there with `LOREMASON_WORKSPACE`);
- a scratch path for its extraction file;
- the part record to revise, when the part was already filed.

It returns the part record's ID, the extraction file's path, and the values it flagged `check`.

## 4. Spot-check

Start the `loremason:part-spot-check` agent with **only** the datasheet path, the part record's ID and the workspace path. Don't pass the extraction, the intake agent's report or your own notes: the check is worth having because it doesn't see how the record was made.

It reports each value it sampled as confirmed, wrong (with what the sheet says and on which page) or not found on the cited page.

## 5. Act on the spot check

1. For each value reported wrong or not found, render the page yourself (`pdftoppm -f <page> -l <page> -r 150 -png <pdf> <scratch>/p`) and read it. Fix the record where the spot check is right. A wrong value is never left in.
2. A value flagged `check` that the spot check confirmed becomes `image` (it was read from the rendered page).
3. Record the spot check as evidence: `mason new evidence --title "Spot check of <part>"`, with `from:` the datasheet artifact and `about:` the part record. The body is the spot check's table as it reported it, and what you fixed. Evidence is never edited afterwards.
4. In the part record's Extraction section, say how many values were checked, how many were wrong, and name the evidence.
5. `mason sync`, then `mason validate`. Fix what they report about the records you wrote.

## 6. Report

The part record and the datasheet artifact, each as `[title](file:///abs/path) (id)`; the values still flagged `check`; what the spot check found wrong and how it was fixed; and anything the sheet doesn't say that the user asked about.

## Rules

- Write records only with `mason` and your own file edits.
- Datasheet facts only in a part record. A suggestion, a calculation or a substitute part is never written as a datasheet fact; check any substitute's own ratings before proposing it.
- Pages are PDF pages (the viewer's page number), not the printed footer, which often differs.
