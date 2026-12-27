---
name: part-intake
description: "Turn a datasheet into a part record, checking first whether the sheet is already held, then spot-checking its values. The request may also name the initiative the part is for and the role it fills there. Use when the user gives a datasheet path or URL, or asks to add, file or read up a part."
argument-hint: "<datasheet path or URL, or a part number> [initiative] [role it fills] [what the values are needed for]"
---

# Part intake

A part record keeps one part's datasheet facts together: ratings with their pages, package and pinout, errata, and what wasn't read. It belongs to no initiative, so any board can use it. A design's own numbers (a drop at our current, a margin against our supply, why we picked or rejected the part) don't go in it; they go in that design's records, which `mention` the part.

You run the cheap, exact steps here and leave the PDF to the agents, so the datasheet never fills this session's context: you render a page only to settle a value the spot check disputes.

Several parts may be taken at once: the extract steps run in parallel, then the write steps run in parallel in the same workspace. Each writer validates only its own record (`mason validate <id>`), so another writer's unfinished record doesn't hold it up.

## Before you start

- `pdftotext`, `pdftoppm` and `pdfinfo` (Homebrew's `poppler`) must be on PATH, and `shasum -a 256` or `sha256sum` for checksums. If one is missing, say which and stop.
- Held sheets go in `datasheets/` at the workspace root, unless the workspace's CLAUDE.md names another folder, and are named `<manufacturer>-<part or series>.pdf`, lowercase, with hyphens.
- Once the initiative, the role and the line are settled (next section), make a scratch folder outside the workspace for downloads, and one more inside it for the extract step. A request that stops before then has made nothing.

## Which initiative, and what role

A request can say which initiative a part is for, meaning whose bill of materials (BOM), and what role it is to fill there, as in "read in the SN74LV4T125 for <initiative>, as the level shifter". Both are optional. The initiative may be for hardware, mechanical or software work. The role is what the part is to do in the design; what the values are needed for is not a role, and by itself raises no question. A leading article (the, a or an) isn't part of the role: "an input fuse" is the role "input fuse".

Settle both before you look for a held sheet, download anything or write anything.

**When an initiative is given,** check that it exists, and use the ID that `mason where` prints from then on:

1. Run `mason where "<name>"`, which takes a slug or an ID. Always pass the name: without one, it shows the session's initiative. When it fails, go by its message, not its exit code: a workspace that can't be read exits 1 too. No initiative goes by the name when the message is "no record is called `<name>`" (a suggestion may follow) or "<id> is a <type>, not an initiative" ("an" before some types): go on to the title check below. On any other failure, "more than one initiative is called `<slug>`" included (it names their IDs), show the message, stop and write nothing.
2. A title counts too. When `mason where` has no such initiative, run `mason find "<name>"` and look for a record of type `initiative` whose whole title is the name, ignoring case. If exactly one is, it is the initiative meant: run `mason where` with its ID. If several are, stop the whole request and write nothing, name each with its ID and ask which is meant.
3. If none is, stop the whole request: say that no initiative has that name, and write nothing (no artifact, no part record, no BOM line). If `mason where` suggests a slug, you may pass the suggestion on, but never use it unasked.

**Then settle what is missing:**

- **Only an initiative** (once you have found it) **or only a role:** ask for the other, and start nothing until the user answers. Don't guess it or take it from `mason session`. Check an initiative given in the answer as above. If the user answers that there is none, go on as for neither.
- **Neither:** make no BOM line, change none, and ask for neither.

**With several parts,** each ends up with both an initiative and a role, or with neither. One given once for the whole request holds for every part; a role given for one part is that part's only. Settle every part, asking all your questions in one go, before you start on any.

**Then find the line** for each part with both, before anything is downloaded or written. `mason where <initiative ID>` lists the initiative's lines under "bill of materials". The part's line is the one whose whole title is the role, ignoring case. If two or more match, name them with their IDs and ask which is meant, along with your other questions.

If no line's title is the role, look through the lines' titles for close ones. A title is close when the two could name the same job in the design: other words for it, another spelling or word form, or one wider or narrower than the other, such as "Level-shifting buffer" for "Level shifter". One shared word that leaves two different jobs isn't close. When in doubt, it is close.

- **A title is close:** name each close line with its ID, and ask which is meant or whether to make a new one. Never add to a close line unasked. Wait for the answer before anything is downloaded or written, the artifact and the part record included. This holds for a part already filed too.
- **The answer names a line:** that is the part's line, and its title stays as it is.
- **The answer is a new line, or no title is close:** the part gets a new line, made later ("Add the part to the line").

With several parts, ask these questions along with your others. An answer that gives a missing initiative or role can raise one more question; ask it before you start on any part. Parts with the same new role, ignoring case, share one new line. If two new roles in the request are close to each other, ask whether they are one role and, in the same question, which wording to use if they are. If they are one, the wording the user picks is the role of both parts from then on, and they share one new line. If they are two, each gets its own line.

## 1. Is it already held?

Do this before asking anyone for a sheet. Asking for a sheet the workspace already has wastes the person's time.

1. **By part.** `mason find` matches whole words, so try the part number as given, the base part number without its package or ordering suffix (for an ordering code such as `EX1234-TR`, also `EX1234`), and the manufacturer's name, and look at every record of type `part` in the results. A part record for the same part means it is already filed (see below).
2. **By content.** Get the file: a path the user gave, or a download of the URL into scratch (`curl -fL -o <scratch>/<name>.pdf <url>`). Take its checksum, then `grep -rlE 'sha256: "?<sum>' graph/` to find a file artifact with it (a sum may be quoted or not; `mason rehash` writes it quoted). If one exists, the sheet is held: name the artifact, and the part records that link to it (`mason show <artifact>` lists links in). If one of them is this part's, it is already filed (see below); a record for another part of the same series doesn't make this part filed. Don't file the sheet twice: if no part record links to it for this part, go straight to "Extract and write" with that artifact. If none exists, the sheet may still sit elsewhere in the workspace, unrecorded: hash the PDFs git knows of (`git ls-files -z -co --exclude-standard -- '*.pdf' '*.PDF' | xargs -0 shasum -a 256`, or `sha256sum`, which skips ignored folders) and name any copy you find. When the user asked for a sheet by part number, that copy is the sheet to file; don't ask for it.
3. **By name.** If a held sheet has the name you'd give this one but a different checksum, it is probably another version of the same document. Tell the user both versions (the dates or revisions printed on them) and ask whether to replace the held one. A revised sheet replaces the held one in place, under the same artifact: copy it over the old file, and `mason validate` then warns on the artifact, naming the records that cite it. Run `mason rehash <artifact> -m "<why>"` to record the new file's checksum; each part citing it is then flagged. Re-read each of those ("Extract and write", revising the part record), then close its flag with `mason recheck <part> <artifact> -m "<why>"`. Don't hold two versions side by side.

**A part already filed,** found by its number or by its sheet's checksum: show its record. With no initiative and role, stop there. With them, go straight to "Add the part to the line": don't fetch or read the sheet for its values, and run no extract, write or spot check. When the user asks for the part to be read again, go to "Extract and write" instead, with that record as the one to revise. Naming an initiative and a role isn't such a request.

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
   - what the values are needed for, if the user said, so it reads those sections first, without naming the initiative or the role;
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

## 6. Add the part to the line

This is for a part with an initiative and a role, whether you found its line or it is to get a new one: once its part record is written and validates, or at once for a part already filed. A part whose record isn't done makes no line. Do it yourself, one line and one part at a time, never in parallel and never through an agent, since two writers on one line would lose an entry.

**For a part that is to get a new line,** first run `mason where <initiative ID>` again. If a line now has the role as its title, made for an earlier part of this request or by another session, that is the part's line: go on to the steps below. Otherwise make one:

1. Run `mason new bom_line --title "<role>" --part-of <initiative ID>`. Always name the initiative: without it, mason files the line under the session's initiative. The title is the role as the request words it, without any leading article (the, a or an) and with a capital first letter.
2. Leave the quantity 1 and the status `decide` that mason writes, and don't ask for either. Delete the template's italic guide line from the body.
3. Add the part as the line's only candidate by the steps below.

**To add the part to its line:**

1. Read the line's file afresh. If a candidate already links to the part, change nothing in the file, whatever that entry's status.
2. Otherwise add one entry to `candidates`:
   - `id`: one the line doesn't use yet, such as `c1`;
   - `part`: the part record's ID;
   - `status: candidate`, even when the part was read in only to rule it out;
   - `title`: the reason, one line saying why the part was read in, as the request says it, what the values are needed for included. When the request gives no reason, the title says just that: don't invent one or ask for one.
3. Change nothing else on the line: not its status, quantity, body or other candidates. Edit the file with the Edit tool; it needs no `mason revise`.
4. `mason sync`, then `mason validate <the line's ID>`. Fix only what your new entry caused, and report the rest.

## 7. Report

The part record and the datasheet artifact, each as `[title](file:///abs/path) (id)`; the values still flagged `check`; what the spot check found wrong and how it was fixed; and anything the sheet doesn't say that the user asked about.

For a part with an initiative and a role, name its line in the same form. When the part was already on the line, say so, with its entry's status, and that nothing changed. For a line you made, say that it is new, with quantity 1 and status `decide` for the user to adjust; with several parts on it, report it once as new, with each part added to it. When the part record isn't done, say why, and that the part wasn't added to the line you found, or that no line was made for it. For a part already filed and not read again, report only the part record and the line.

## Rules

- Write records only with `mason` and your own file edits: no scripts, heredocs or sed on record files.
- The initiative and the role never go in a part record, its title included, whether through an agent's brief or your own edits. Words the datasheet itself uses for the part are fine.
- Datasheet facts only in a part record. A suggestion, a calculation or a substitute part is never written as a datasheet fact; check any substitute's own ratings before proposing it.
- Pages are PDF pages (the viewer's page number), not the printed footer, which often differs.
