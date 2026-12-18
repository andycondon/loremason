---
name: part-intake
description: Turn a datasheet into a part record. Checks whether the sheet is already held, files it with its checksum, has the `loremason:part-intake` agent extract and write the record, and has the `loremason:part-spot-check` agent confirm a sample of values. Use when the user gives a datasheet path or URL, or asks to add, file or read up a part.
argument-hint: "<datasheet path or URL, or a part number> [what the values are needed for]"
---

# Part intake

A part record keeps one part's datasheet facts together: ratings with their pages, package and pinout, errata, and what wasn't read. It belongs to no initiative, so any board can use it. A design's own numbers (a drop at our current, a margin against our supply, why we picked or rejected the part) don't go in it; they go in that design's records, which `mention` the part.

You run the cheap, exact steps here and leave the PDF to the agents, so the datasheet never fills this session's context: you render a page only to settle a value the spot check disputes.

Several parts may be taken at once: the extract steps run in parallel, then the write steps run in parallel in the same workspace. Each writer validates only its own record (`mason validate <id>`), so another writer's unfinished record doesn't hold it up.

## Before you start

- `pdftotext`, `pdftoppm` and `pdfinfo` (Homebrew's `poppler`) must be on PATH, and `shasum -a 256` or `sha256sum` for checksums. If one is missing, say which and stop.
- Held sheets go in `datasheets/` at the workspace root, unless the workspace's CLAUDE.md names another folder, and are named `<manufacturer>-<part or series>.pdf`, lowercase, with hyphens.
- Make a scratch folder outside the workspace for downloads, and one more inside it for the extract step.

## 1. Is it already held?

Do this before asking anyone for a sheet. Asking for a sheet the workspace already has wastes the person's time.

1. **By part.** `mason find` matches whole words, so try the part number as given, the base part number without its package or ordering suffix (for an ordering code such as `EX1234-TR`, also `EX1234`), and the manufacturer's name, and look at every record of type `part` in the results. A part record for the same part means it is already filed: show it and stop, unless the user wants it read again (then go to "Extract and write", with that record as the one to revise).
2. **By content.** Get the file: a path the user gave, or a download of the URL into scratch (`curl -fL -o <scratch>/<name>.pdf <url>`). Take its checksum, then `grep -rlE 'sha256: "?<sum>' graph/` to find a file artifact with it (a sum may be quoted or not; `mason rehash` writes it quoted). If one exists, the sheet is held: name the artifact, and the part records that link to it (`mason show <artifact>` lists links in). Don't file it twice: if no part record links to it, go straight to "Extract and write" with that artifact. If none exists, the sheet may still sit elsewhere in the workspace, unrecorded: hash the PDFs git knows of (`git ls-files -z -co --exclude-standard -- '*.pdf' '*.PDF' | xargs -0 shasum -a 256`, or `sha256sum`, which skips ignored folders) and name any copy you find. When the user asked for a sheet by part number, that copy is the sheet to file; don't ask for it.
3. **By name.** If a held sheet has the name you'd give this one but a different checksum, it is probably another version of the same document. Tell the user both versions (the dates or revisions printed on them) and ask whether to replace the held one. A revised sheet replaces the held one in place, under the same artifact: copy it over the old file, and `mason validate` then warns on the artifact, naming the records that cite it. Run `mason rehash <artifact> -m "<why>"` to record the new file's checksum; each part citing it is then flagged. Re-read each of those ("Extract and write", revising the part record), then close its flag with `mason recheck <part> <artifact> -m "<why>"`. Don't hold two versions side by side.

**When the sheet is missing and you need one,** say exactly which document (manufacturer, part number and the document's title), why it matters (which values, for which record), and give a direct link to the maker's page for it if you know one. Say if the link is a guess, or that you couldn't find one. Never ask just for "the datasheet". File nothing, and stop until the user gives the sheet.

## 2. File the sheet

1. Copy it to the datasheet folder, named as above.
2. `mason new artifact --title "<Manufacturer> <part or series> datasheet"`. In the new file set `kind: file`, `url:` (where it was downloaded, or `""` when someone supplied it), and `path:` (the workspace-relative path). Then run `mason rehash <artifact> -m "filed from <source>"`, which writes `sha256:`; don't compute the sum by hand.
3. `mason sync`, then `mason validate <the artifact ID>`. The artifact must check clean.

## 3. Extract and write

Start the `loremason:part-intake` agent twice, one step each, so the step that writes the record never sees the datasheet.

1. **Extract.** The brief says "Step: Extract" and names:
   - the datasheet's absolute path and its artifact ID;
   - which part to file, when the sheet covers a series (the exact part number);
   - what the values are needed for, if the user said, so it reads those sections first;
   - its scratch folder.

   It returns the extraction file's path and the values it flagged `check`.
2. **Write.** A new run, whose brief says "Step: Write" and names only the extraction file, the workspace path (it runs `mason` there with `LOREMASON_WORKSPACE`) and, when the part was already filed, the part record to revise. It runs `mason validate <id>` on its own record and reports it done only when that is clean; otherwise it reports the record's ID, path and validate's output, and says the record is not done. It returns the part record's ID. The record labels every value in one form, `min`, `typ`, `nom`, `max` or `unlabelled` before the number; the part type's Ratings guide line is the one home of that form.

## 4. Spot-check

Start the `loremason:part-spot-check` agent with **only** the datasheet's absolute path, the part record's ID and the workspace path. Don't pass the extraction, the intake agent's reports or your own notes: the check is worth having because it doesn't see how the record was made.

It reports each value it sampled as confirmed, wrong (with what the sheet says and on which page) or not found on the cited page.

## 5. Act on the spot check

1. For each value reported wrong or not found, render only that page (`pdftoppm -f <page> -l <page> -r 150 -png <pdf> <scratch>/p`) and read it. Fix the record where the spot check is right. A wrong value is never left in.
2. A value flagged `check` that the spot check confirmed becomes `image` (it was read from the rendered page).
3. Record the spot check as evidence: `mason new evidence --title "Spot check of <part>" --from <the datasheet artifact> --about <the part record>`. The body is the spot check's table as it reported it, and what you fixed. Evidence is never edited afterwards.
4. In the part record's Extraction section, say how many values were checked, how many were wrong, and name the evidence.
5. `mason sync`, then `mason validate <id>` for each record you wrote (a workspace-wide `mason validate` at the end of the whole run is fine). Fix what it reports about those records.

## 6. Report

The part record and the datasheet artifact, each as `[title](file:///abs/path) (id)`; the values still flagged `check`; what the spot check found wrong and how it was fixed; and anything the sheet doesn't say that the user asked about.

## Rules

- Write records only with `mason` and your own file edits: no scripts, heredocs or sed on record files.
- Datasheet facts only in a part record. A suggestion, a calculation or a substitute part is never written as a datasheet fact; check any substitute's own ratings before proposing it.
- Pages are PDF pages (the viewer's page number), not the printed footer, which often differs.
