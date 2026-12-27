---
name: part-intake
description: "Turn a datasheet into a part record, checking first whether the sheet is already held, then spot-checking its values. The request may also name the initiative the part is for and the role it fills there. Use when the user gives a datasheet path or URL, or asks to add, file or read up a part."
argument-hint: "<datasheet path or URL, or a part number> [initiative] [role it fills] [what the values are needed for]"
---

# Part intake

A part record keeps one part's datasheet facts together: ratings with their pages, package and pinout, errata, and what wasn't read. It belongs to no initiative, so any board can use it. A design's own numbers (a drop at our current, a margin against our supply, why we picked or rejected the part) don't go in it; they go in that design's records, which `mention` the part.

You run the cheap, exact steps here and leave the PDF to the agents, so the datasheet never fills this session's context: you render a page only to settle a value the spot check disputes, or one a reread changes or leaves out.

Several parts may be taken at once: the extract steps run in parallel, then the complete steps, then the write steps run in parallel in the same workspace. Parts that share a sheet are the exception: one is extracted before the others, and none is written until all are extracted ("Extract and write"). Each writer validates only its own record (`mason validate <id>`), so another writer's unfinished record doesn't hold it up.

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
3. **By name.** If a held sheet has the name you'd give this one but a different checksum, it is probably another version of the same document. Tell the user both versions (the dates or revisions printed on them) and ask whether to replace the held one. A revised sheet replaces the held one in place, under the same artifact: copy it over the old file, and `mason validate` then warns on the artifact, naming the records that cite it. Run `mason rehash <artifact> -m "<why>"` to record the new file's checksum; each part citing it is then flagged. A decimal marker on the artifact belonged to the old file, so take `conventions` off it before any part is read again. Re-read each of those ("Extract and write", revising the part record), then close its flag with `mason recheck <part> <artifact> -m "<why>"`. Don't hold two versions side by side.

**A part already filed,** found by its number or by its sheet's checksum: show its record. With no initiative and role, stop there. With them, go straight to "Add the part to the line": don't fetch or read the sheet for its values, and run no extract, write or spot check. When the user asks for the part to be read again, go to "Extract and write" instead, with that record as the one to revise. Naming an initiative and a role isn't such a request.

**When the sheet is missing and you need one,** say exactly which document (manufacturer, part number and the document's title), why it matters (which values, for which record), and give a direct link to the maker's page for it if you know one. Say if the link is a guess, or that you couldn't find one. Never ask just for "the datasheet". File nothing, and stop until the user gives the sheet.

## 2. File the sheet

1. Copy it to the datasheet folder, named as above.
2. `mason new artifact --title "<Manufacturer> <part or series> datasheet"`. In the new file set `kind: file`, `url:` (where it was downloaded, or `""` when someone supplied it), and `path:` (the workspace-relative path). Then run `mason rehash <artifact> -m "filed from <source>"`, which writes `sha256:`; don't compute the sum by hand.
3. `mason sync`, then `mason validate <the artifact ID>`. The artifact must check clean.

## 3. Extract and write

Run the `loremason:part-intake` agent for three steps, one step a run: Extract, Complete and Write. The step that writes the record never sees the datasheet. After Extract, you record the sheet's decimal marker on its artifact.

1. **Extract.** The brief says "Step: Extract" and names:
   - the datasheet's absolute path and its artifact ID;
   - which part to file, when the sheet covers a series (the exact part number);
   - what the values are needed for, if the user said, so it reads those sections first, without naming the initiative or the role;
   - the decimal marker the artifact already has (`decimal_marker` under `conventions`), if it has one;
   - its scratch folder.

   It returns the extraction file's path, the sheet's decimal marker and the values it flagged `check`. The marker is a point or a comma, and it says when it went by the sheet against the one in its brief. A marker that isn't settled comes with why: no number on the sheet shows it, or the sheet uses both and neither more than the other.

   With several parts from one sheet, marker recorded or not, run one Extract first and record or correct its marker on the artifact (next step). Then run the others, each briefed with the marker the artifact now has.
2. **Record the marker,** yourself, when an Extract returns and before Write starts. In the artifact's header, write `conventions: {decimal_marker: comma}` or `conventions: {decimal_marker: point}` with the Edit tool; it needs no `mason revise`. Then `mason sync` and `mason validate <the artifact ID>`, which must be clean. This holds for a sheet just filed, and for one already held whose artifact has no marker.
   - **Not settled:** leave `decimal_marker` out of the artifact, which already means that.
   - **The artifact has the same marker:** change nothing.
   - **The artifact has the other marker,** and Extract only kept the one in its brief, or had none there: leave the artifact as it is.
   - **The artifact has the other marker,** and Extract says it went by the sheet against the one in its brief: correct the artifact, and name in your report the other part records that link to it (`mason show <artifact>`), since their numbers may be misread.
3. **Complete.** A new run, never the one that extracted, since it looks for what that one missed. Its brief says "Step: Complete" and names only the datasheet's absolute path, the part, the extraction file and a new scratch folder. With several parts from one sheet, wait until all their Extracts have returned. Start it once the file's `decimal_marker` agrees with the artifact, as Write needs too. It adds to the file and returns what it added and flagged `check`. When it stops early, or names pages it didn't go through, run it again for those pages before Write. When a part is extracted again, complete it again.
4. **Write.** Start it only from an extraction whose `decimal_marker` agrees with the artifact (`null` agrees with an artifact that has none). When the artifact's marker is set or corrected after a part of this request was extracted with another one, or with none, extract that part again, briefed with the artifact's marker, before its Write starts. With several parts from one sheet, start no Write until all their Extracts have returned.

   **A filed part read again,** for whatever reason, keeps what relies on it. Before any Write starts, and so before its record changes: copy the record's file into scratch, outside Extract's folder; list the chains that cite it (the `chain` records among the links in that `mason show <part>` prints) and, with sparky installed, keep what `sparky margin <chain>` prints for each; and note which numbers the record says the user settled, the answers, and how the sheet prints them. None of this goes into an Extract, Complete or spot-check brief.

   Don't ask twice about a number. After Write returns, use an answer wherever the sheet's file is the same and prints the number the same way: put it back in the record as "Ask about held numbers" says, without asking. A replaced sheet is asked about afresh.

   Write is a new run, whose brief says "Step: Write" and names only the extraction file, the workspace path (it runs `mason` there with `LOREMASON_WORKSPACE`) and, when the part was already filed, the part record to revise. It runs `mason validate <id>` on its own record and reports it done only when that is clean; otherwise it reports the record's ID, path and validate's output, and says the record is not done. It returns the part record's ID. The record labels every value in one form, `min`, `typ`, `nom`, `max` or `unlabelled` before the number, and writes every number in one form, whatever the sheet's marker, except that a number that can be read two ways, and that neither the marker nor the evidence around it settles, is held: as printed, with a `?` straight after its digits, then its unit, and `(unsettled)` in brackets of its own at the end of a Value cell, as in `min 1,250? V (unsettled)`, with a line in Extraction that gives the row, the page, both readings and what was looked at. sparky can't pass on a held number. The part type's Ratings guide line is the one home of the label and both forms. Where the evidence around a number, not the marker, settled it, the record says why in a note that starts `read as`.
5. **Compare,** only for a part read again: set the record against your copy of the old one, before the spot check, so that what you put back can be sampled.
   - **Names:** a row that means what an old one did gets the old Item and Condition wording back if it lost it, its numbers in the one form.
   - **Values and facts:** where the two give different values for the same thing, or only the old one has a fact, render only the page cited for it (the new record's page, when it has one) and write what that page gives, under the rules for a number in "Act on the spot check", with Read from `image` unless it is held. Two readings off a graph that agree as closely as the eye can read it aren't different: keep the old one. What you can't confirm there, or has no page cited, stays out: it is dropped.
   - **"Not stated" and "Not read" lines:** one that only the old record has goes back when it is still true: a search of the sheet's text finds nothing on it, or nobody read that part this time either. Otherwise it is dropped.
   - **A replaced sheet:** no answer the user gave about the old one carries over.
   - Then `mason sync` and `mason validate <the part record's ID>`, which must be clean.

## 4. Spot-check

Start the `loremason:part-spot-check` agent with **only** the datasheet's absolute path, the part record's ID, the workspace path and the sheet's decimal marker: a point or a comma, as the artifact now has it (`decimal_marker` under `conventions`), or that it isn't settled when the artifact has none. Don't say how the marker was settled or which numbers were judged: the agent finds those in the record. Don't pass the extraction, the intake agent's reports or your own notes: the check is worth having because it doesn't see how the record was made.

It reports each value it sampled as confirmed, wrong (with what the sheet says and on which page) or not found on the cited page.

## 5. Act on the spot check

1. For each value reported wrong or not found, in its sample or outside it, render only that page, and the page a label's note names (`pdftoppm -f <page> -l <page> -r 150 -png <pdf> <scratch>/p`) and read it. Take these in order:
   - **Read the sheet's number,** and only then judge the difference. The decimal marker on the artifact is a guide, not a lock: the evidence around the number counts too, such as the other numbers in its table, drawing or page, the same value written clearly elsewhere in the sheet, the rest of its row, or only one reading being physically possible. Where that fits one reading and rules out the other, follow it. A number that reads only one way is read that way whatever the marker. One that can be read two ways, and that neither the marker nor the evidence around it settles, is held: don't guess it either. A held number is never wrong only for being unsettled. A reading that its `read as` note explains isn't wrong just because it goes against the marker; render another page only when the note's reason points to one. A number whose note says the user settled it (a line in Extraction, for a number in an Item, a Condition or the title) keeps the user's reading as long as the page prints the same digits: the spot check calling it wrong doesn't change it, and it is never held again or asked about again. If the page prints other digits, the answer doesn't cover them, and you read the number like any other.
   - **Judge the difference.** If your reading gives the record's value and only the digits are written differently, there is nothing to fix, except zeros that the sheet's tolerance depends on, which you put back. Two readings off a graph that agree as closely as the eye can read it are the same value. If it gives another value, the record is wrong: `1,250 V` on a sheet with a decimal point and nothing around it against that, against `1.25 V` in the record, is out by 1000 times.
   - **Correct the record and its note.** Fix the record where the spot check is right, except that a number the user settled keeps the user's reading, as above. A wrong value is never left in. A number you correct yourself goes in the form of the part template's Ratings guide line, or, when nothing settles it, in the held form with its Extraction line, and you add, correct or remove its `read as` note to match. A number needs one when the evidence, not the artifact's marker, settled it. The note stands in brackets of its own after the value and any other note, as in `max 1.25 A (read as 1.25 A: the other values in this table use a decimal comma)`, one to a cell. Its only numbers with a unit are the readings, exactly as the value has them, with no label word, `<` or `>`; give the evidence in words. Several readings go in the cell's order, separated by ", " and never as a range (which would label them min and max), then a colon and the reason they share, as in `read as 1 V, 1.25 V: <reason>`; readings with different reasons are each followed by their own, separated by "; ". For a number in an Item, a Condition or the title, the note goes in a line in Extraction that names the row, never in that place.
   - **Keep Extraction true.** When a correction shows that a page, table or drawing uses the other marker than the artifact's, or doesn't after all, add, correct or remove the line in the record's Extraction section that says where the sheet differs from its marker.
2. A value flagged `check` that the spot check confirmed becomes `image` (it was read from the rendered page). One exception: a number that can be read two ways, and that neither the marker nor the evidence around it settles, stays held and `check`, since seeing the same digits on the page doesn't settle the reading. When you find evidence that does settle it, as the spot check may point out even for a number it confirmed, read that page, write the number with its `read as` note as under "Correct the record and its note", and remove its `?`, its `(unsettled)` (unless another number in the cell is still held) and its Extraction line.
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

## 7. Ask about held numbers

Ask the user about every number still held in the part records you wrote or revised, of all the parts, in one go. For each, give the item, the page, both readings (such as 1.25 V or 1250 V) and what was looked at. You ask, never an agent, and you recommend neither reading. Nothing else waits for the answer: the records are already written and the parts are on their lines.

When an answer settles a number:

1. Run `mason revise <id> --breaking -m "<why>"` first, if the record is sealed.
2. Write the number in the one form, with the note `(read as 1.25 V: the user settled it)`, under the rules for `read as` notes in "Act on the spot check". Remove its `?`, and `(unsettled)` when no other number in the cell is held. Do the same wherever else in the record the number stands.
3. Change its line in Extraction to say that the user settled it, and how the sheet prints it. Its Read from becomes `image` when the page was seen, unless something else in the row still calls for `check`.
4. `mason sync`, then `mason validate <id>`, which must be clean.

**When the answers so far settle only some of a sheet's held numbers and all point to one marker,** tell the user what that implies for the rest, and ask them to confirm, in one last question for all sheets: "You read a decimal comma, which would make 2,000 ms 2 ms. Does the sheet write its other numbers that way?" Say that the sheet mixes markers when Extract or a record's Extraction section shows it does. Answers that point to different markers imply nothing. Apply nothing implied until they confirm it, and write what they confirm as above. Whenever they say how the sheet writes its numbers, not only what particular ones mean, and its artifact has no `decimal_marker`, record it there as "Record the marker" says, extracting nothing again, unless the sheet uses both and neither more than the other.

With no answer, or one that settles nothing, the number stays held.

## 8. Report

The part record and the datasheet artifact, each as `[title](file:///abs/path) (id)`; the sheet's decimal marker, or why it isn't settled, as Extract said or the user has since confirmed; the values still flagged `check`; each number still held, as unsettled, with both readings and the page, saying that sparky can't pass on it until it is settled; what the user settled; what the spot check found wrong and how it was fixed; and anything the sheet doesn't say that the user asked about.

For a part read again, add each fact dropped and why, and what became of each chain that cites it. Run `sparky margin` on each again, after the last change to the record, the user's answers included (run it once more if an answer arrives after the report). Give the result before and after for each chain whose result changed, and say which came out the same. Without sparky, say each chain wasn't run; when a run prints no result, say that chain wasn't checked and give the message. Name each chain whose `rating` or `condition` no longer matches a row. Leave every chain's record as it is.

For a part with an initiative and a role, name its line in the same form. When the part was already on the line, say so, with its entry's status, and that nothing changed. For a line you made, say that it is new, with quantity 1 and status `decide` for the user to adjust; with several parts on it, report it once as new, with each part added to it. When the part record isn't done, say why, and that the part wasn't added to the line you found, or that no line was made for it. For a part already filed and not read again, report only the part record and the line.

## Rules

- Write records only with `mason` and your own file edits: no scripts, heredocs or sed on record files.
- The initiative and the role never go in a part record, its title included, whether through an agent's brief or your own edits. Words the datasheet itself uses for the part are fine.
- Datasheet facts only in a part record, except a pin's standard meaning, marked `our reading`. A suggestion, a calculation or a substitute part is never written as a datasheet fact; check any substitute's own ratings before proposing it.
- Pages are PDF pages (the viewer's page number), not the printed footer, which often differs.
