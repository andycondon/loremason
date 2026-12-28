---
name: part-intake
description: "Turn a datasheet into a part record, checking first whether the sheet is already held, then spot-checking its values. The request may also name the initiative the part is for and the role it fills there. Use when the user gives a datasheet path or URL, or asks to add, file or read up a part."
argument-hint: "<datasheet path or URL, or a part number> [initiative] [role it fills] [what the values are needed for]"
---

# Part intake

A part record keeps one part's datasheet facts together: ratings with their pages, package and pinout, errata, and what wasn't read. It belongs to no initiative, so any board can use it. A design's own numbers (a drop at our current, a margin against our supply, why we picked or rejected the part) don't go in it; they go in that design's records, which `mention` the part.

You settle the initiative, the role and the line, check whether the sheet is already held, file it, start one `loremason:part-coordinator` agent for each part to be read, add parts to lines, ask the user the questions the coordinators return, pass the answers on and report. Each coordinator runs its part's intake, from the first read to the last validation, and writes the answers for its part, so the datasheet never fills this session's context: you read no sheet. Several parts may be taken at once.

## Before you start

- `pdftotext`, `pdftoppm` and `pdfinfo` (Homebrew's `poppler`) must be on PATH. If one is missing, say which and stop.
- Held sheets go in `datasheets/` at the workspace root, unless the workspace's CLAUDE.md names another folder, and are named `<manufacturer>-<part or series>.pdf`, lowercase, with hyphens.
- Once the initiative, the role and the line are settled (next section), make a scratch folder outside the workspace for downloads; coordinators make their own. A request that stops before then has made nothing.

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
2. **By content.** Get the file: a path the user gave, or a download of the URL into scratch (`curl -fL -o <scratch>/<name>.pdf <url>`). Then run `mason held <the file>` and go by its answer. With only a part number and no file there is nothing to run it on: item 1 and "When the sheet is missing and you need one" cover that.
   - **First, when it warns that the graph has errors and the answer isn't `held`:** don't go by the answer yet, and file nothing, since an artifact with an error may not have been matched. Run `mason validate`, put right the error of each artifact it names, run `mason held` again and go by the new answer. An empty or malformed `sha256` is put right only as "No checksum recorded" or "A malformed checksum" below says, whether or not a copy line names that artifact; it may hold another sheet, so run `mason held` again before you go on as for `held`. When how to put an artifact right isn't plain from the message and the file, show the error and stop for this sheet. Errors in other records don't hold the sheet up: once no artifact has an error, the answer counts.
   - **`held`:** the sheet is held. Name the artifact and the part records it lists. If one of them is this part's, it is already filed (see below); a record for another part of the same series doesn't make this part filed. Don't file the sheet twice: if no part record links to it for this part, go straight to "Start the coordinators" with that artifact.
   - **`no record holds it`, with a copy no artifact names:** name each copy. When the user asked for a sheet by part number, that copy is the sheet to file; don't ask for it. Go on to item 3 before filing anything, as for `not held`: the copy may be another version of a held sheet, and filing it unasked would overwrite that one.
   - **`no record holds it`, with a copy an artifact names:** that artifact's file is this sheet, so make no second artifact.
     - No checksum recorded: run `mason rehash <artifact> -m "<why>"` without asking, then go on as for `held`. It refuses an artifact with an error, so take an empty `sha256: ""` line out first.
     - A malformed checksum: it doesn't show that the file has changed. If the text is a checksum but for its capitals, write it in lowercase and run `mason held` again. Otherwise nothing says which version was recorded, so ask as for another checksum, and on a yes take the malformed line out before the `mason rehash`.
     - Another checksum recorded: the file has changed since. Tell the user so, and ask whether this version is to replace the recorded one. Only on a yes, do what item 3 says of a replaced sheet, bar the copying (`mason rehash`, the marker taken off, each part that cites it read again), then go on as for `held`. On a no, change nothing, file nothing and stop for this sheet.
   - **`no record holds it`, with a warning and no copy:** no artifact has it, but the search for copies wasn't complete. Pass the warning on, and go on as for a sheet that isn't held.
   - **`not held`:** go on to item 3.
   - **The command fails:** the answer isn't known. Show the message and stop; never take it as `not held`.
3. **By name.** If a held sheet has the name you'd give this one but a different checksum, it is probably another version of the same document. Tell the user both versions (the dates or revisions printed on them) and ask whether to replace the held one. A revised sheet replaces the held one in place, under the same artifact: copy it over the old file, and `mason validate` then warns on the artifact, naming the records that cite it. Run `mason rehash <artifact> -m "<why>"` to record the new file's checksum; each part citing it is then flagged. A decimal marker on the artifact belonged to the old file, so take `conventions` off it before any part is read again. Read each of those again ("Start the coordinators", with its record as the filed one): the part's coordinator closes its flag with `mason recheck`. Don't hold two versions side by side.

**A part already filed,** found by its number or by its sheet's checksum: show its record. With no initiative and role, stop there. With them, go straight to "Add the part to the line": don't fetch or read the sheet for its values, and start no coordinator. When the user asks for the part to be read again, go to "Start the coordinators" instead, with that record as the one to revise. Naming an initiative and a role isn't such a request.

**When the sheet is missing and you need one,** say exactly which document (manufacturer, part number and the document's title), why it matters (which values, for which record), and give a direct link to the maker's page for it if you know one. Say if the link is a guess, or that you couldn't find one. Never ask just for "the datasheet". File nothing, and stop until the user gives the sheet.

## 2. File the sheet

1. Copy it to the datasheet folder, named as above.
2. `mason new artifact --title "<Manufacturer> <part or series> datasheet"`. In the new file set `kind: file`, `url:` (where it was downloaded, or `""` when someone supplied it), and `path:` (the workspace-relative path). Then run `mason rehash <artifact> -m "filed from <source>"`, which writes `sha256:`; don't compute the sum by hand.
3. `mason sync`, then `mason validate <the artifact ID>`. The artifact must check clean.

## 3. Start the coordinators

Start one `loremason:part-coordinator` agent for each part to be read, and pass no model. A part already filed and not read again gets none.

Its brief names:

- the workspace's path;
- the datasheet's absolute path and its artifact ID;
- the exact part (the part number, when the sheet covers a series);
- when they apply: what the values are needed for, the filed record's ID for a part read again, and why its sheet was replaced.

It never names the initiative or the role.

- **Parts from different sheets** start together.
- **Parts that share a sheet,** marker recorded or not: start one and wait until it returns, since its read settles the marker; then start the others together. If it stopped before it had settled the marker or found that it can't be, the next part goes first in its place.
- **When all from a sheet have returned,** and before you ask about held numbers, compare the marker each record was written from with the artifact's `decimal_marker` now (none agrees with none). A part whose marker differs is read again by a new coordinator, briefed with its record's ID as a filed one. If the marker changes once more after that, start nothing again: those parts are not done, and the report says why. A marker you record from an answer starts no reading again.
- **A coordinator that stops early,** at its turn limit or on an error, is messaged once to go on. If it stops again, its part is not done, and the report says what it left.

## 4. When a part is done

The part's coordinator follows this section, and the main session only to run the end check after it records a marker ("Ask about held numbers").

A part is done when `mason validate` finds no errors in the datasheet's artifact, the evidence of this intake's spot check, or the part record as it stands after its last correction. This end check is for every part read in, a reread included. A part already filed and not read again has none.

- After the last change to any of the three, `mason file-spot-check` included (it writes the evidence and the part record, and neither syncs nor validates), run `mason sync`, then `mason validate <ID>` on each of the three, by its ID. The part is done when each exits 0. A warning doesn't hold it up.
- A change to any of the three after that means running it again for the part. When the artifact changes, such as its decimal marker, that goes for every part of this request read from it.
- Only these three results decide. A workspace-wide `mason validate` doesn't, nor does the exit code of `mason sync`, which also fails when it skips another record with errors. Another part's half-written record could fail either. Leave errors in other records alone.
- For a part read again because its sheet was replaced, the `mason recheck` that closes its flag comes before the end check.

**On an error,** fix it and run the end check again. A fix writes the record as "Rules" says, in place, whether or not the record is sealed. The one exception is when `mason validate` says that the meaning of a sealed revision changed: then undo that change, run `mason revise <id>` with `--breaking` or `--non-breaking`, and make the change again, as validate's own message says. A fix changes no datasheet fact: a value still comes only from the rendered page or the user.

- Evidence isn't edited once it is written. Fix an error in it only when that changes nothing it records, such as a link in its header, or undoing a change made to it by mistake. Otherwise report it.
- An error can't be fixed when what is right isn't plain, when the fix would break one of these rules, or when the same error is still there after a fix. Then the part is not done.
- Nor is a part done when `mason file-spot-check` still refuses in one of two ways: the report is refused again for the same reason after the spot check agent has put its form right, or another refusal remains once the part record validates and the command was given the right IDs. There is no evidence to validate: report the command's message.

The other parts of the request go on.

## 5. Add the part to the line

This is for a part with an initiative and a role, whether you found its line or it is to get a new one: once its coordinator says it is done and the markers of its sheet have been compared ("Start the coordinators"), or straight away for a part already filed and not read again, without waiting for any coordinator. A part that isn't done gets no entry on a line and no new line. Do it yourself, never through an agent, and one part at a time, since two writers on one line would lose an entry, and two making the same new line would leave it there twice. Finish each part before you start the next: its line found or made, its entry, and the last step below. A part that becomes ready while another is being added waits its turn: add it after the one in hand.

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

## 6. Ask about held numbers

Wait until every coordinator of the request has returned, those started again over a marker included. Then ask the user, in one go, about every number still held, of all the parts, and every other question the coordinators returned. For each number, give the item, the page, both readings (such as 1.25 V or 1250 V) and what was looked at. You ask, never an agent, you recommend neither reading, and silence is no answer. Don't ask about a number that an earlier answer settled. Parts go on their lines meanwhile, held numbers or not.

**Pass each part's answers on,** in the user's words and with the question each one answers, to the coordinator that last worked on the part, a replacement included, with `SendMessage`. If it can't be messaged, start a new `loremason:part-coordinator` with the usual brief ("Start the coordinators"), every return so far for that part, in order, and the answers: a later return can be a short one without the record's ID or the file paths. A part with no answer gets no message, and its numbers stay held. Write no answer in a record yourself. A new question in what a coordinator returns is asked the same way. A part that an answer leaves not done keeps its entry on a line as it is.

**Writing an answer** is the part's coordinator's work, for a new answer or an old one used again. When it settles a number:

1. Run `mason revise <id> --breaking` first, if the record is sealed.
2. Write the number in the one form, with the note `(read as 1.25 V: the user settled it)`, placed and worded as "The form of a `read as` note" below says. Remove its `?`, and `(unsettled)` when no other number in the cell is held. Do the same wherever else in the record the number stands.
3. Change its line in Extraction to say that the user settled it, and how the sheet prints it. Its Read from becomes `image` when the page was seen, unless something else in the row still calls for `check`.
4. An answer that changes the record reopens the part: run the end check again ("When a part is done"). When an error then can't be fixed, the part isn't done, even if it is already on a line.
5. When the answer changes an Item or a Condition, return each chain that cites that row by an earlier wording, with that wording and the final one, even a chain you returned before. This holds too for a chain that cites the held wording itself, which no command names: `mason show <part record's ID>` lists the part's chains (the `chain` records among its links in).

**The form of a `read as` note.** It stands in brackets of its own after the value and any other note, as in `max 1.25 A (read as 1.25 A: the other values in this table use a decimal comma)`, one to a cell. Its only numbers with a unit are the readings, exactly as the value has them, with no label word, `<` or `>`; give the evidence in words. Several readings go in the cell's order, separated by ", " and never as a range (which would label them min and max), then a colon and the reason they share, as in `read as 1 V, 1.25 V: <reason>`; readings with different reasons are each followed by their own, separated by "; ". For a number in an Item, a Condition or the title, the note goes in a line in Extraction that names the row, never in that place.

**When the answers so far settle only some of a sheet's held numbers and all point to one marker,** tell the user what that implies for the rest, and ask them to confirm, in one last question for all sheets: "You read a decimal comma, which would make 2,000 ms 2 ms. Does the sheet write its other numbers that way?" Say that the sheet mixes markers when a coordinator's return or a record's Extraction section shows it does. Answers that point to different markers imply nothing. Pass the first answers on without waiting for this one. Apply nothing implied until they confirm it, and pass what they confirm to each coordinator with a number it covers. Whenever they say how the sheet writes its numbers, not only what particular ones mean, and its artifact has no `decimal_marker`, record it there yourself as "Record the marker" in `${CLAUDE_PLUGIN_ROOT}/agents/part-coordinator.md` says, extracting nothing again, unless the sheet uses both and neither more than the other. Do it before you pass that on, since two coordinators could otherwise write it at once. Every part of the request read from that sheet then needs its end check again ("When a part is done"): a coordinator that you pass an answer to afterwards runs it, and for every other part you do.

## 7. Report

Report from the coordinators' last returns. What one returned after an answer stands over what it, or the coordinator before it, returned earlier, and the rest of the earlier return still holds. When an answer arrives after the report, pass it on and report what it changed.

The part record and the datasheet artifact, each as `[title](file:///abs/path) (id)`; the sheet's decimal marker, or why it isn't settled, as the coordinators returned it or you have since recorded it; where a coordinator corrected the artifact's marker, the other part records linked to it, since their numbers may be misread; the values still flagged `check`; each number still held, as unsettled, with both readings and the page, saying that sparky can't pass on it until it is settled; what the user settled; every value the spot check disputed, what was fixed, and what was left as it was or held and why; and anything the sheet doesn't say that the user asked about.

Name every part that isn't done as not done, with or without an initiative and a role. Say why, and give the ID and path of each record that has an error, with what `mason validate` said about it, or the message of the command that still refused, with its faults and that no record was written or changed.

For a part read again, add each fact or line dropped, whatever it came from, and each row not settled, with why and what became of each filed row in doubt, put back or dropped, and give the other rows only as a count for each outcome. Add each title rating no row gives, each entry the coordinator settled because a reading run didn't put it right, with what it did, each header change, old and new, such as a lifecycle that went from `active` to `obsolete`, and what became of each chain that cites it. The coordinator returns each chain's `sparky margin` result before the reread only. The result after is the main session's run, never a coordinator's, since coordinators write at the same time: once the last coordinator has returned, those you passed answers to included, run `sparky margin <chain>` yourself, once for each chain that cites a part this request read again or an answer changed. When an answer that arrives after the report changes a part, run the chains that cite it again. For a part that a second coordinator read, report what both returned, with the first one's results as those before. Give the result before and after for each chain whose result changed, and say which came out the same. Without sparky, say each chain wasn't run; when a run prints no result, say that chain wasn't checked and give the message. Name each chain that cites wording whose numbers the reread rewrote, with the old wording and the new, and say that the chain has to be updated to the new wording, under `accepts` as well where it has the old one. The old wording is what the chain still cites, as the command gave it or the coordinator found it. The new wording is the Item and Condition of that row in the part record as it stands after its last change: read it from the record at the time of the report, never from the command's output. When the new wording has a held number, say so, and say that the chain should wait for the user's answer before it is updated. When a second coordinator read the part, take these chains from both returns, since the second run starts from a record that already has the new wording and doesn't name them again. Report each citation once, with the one wording the record has now, and leave it out when it matches a row again. Also name each chain whose `rating` or `condition` no longer matches a row for any other reason. Nobody edits a chain during a reread or after an answer: no agent, and not the main session either.

For a part with an initiative and a role, name its line in the same form. When the part was already on the line, say so, with its entry's status, and that nothing changed. For a line you made, say that it is new, with quantity 1 and status `decide` for the user to adjust; with several parts on it, report it once as new, with each part added to it. For a part that isn't done, say that it wasn't added to the line you found, or that no line was made for it, or, when an answer reopened it after it was added, that it is already on the line. For a part already filed and not read again, report only the part record and the line.

## Rules

- Write records only with `mason` and your own file edits: no scripts, heredocs or sed on record files.
- The initiative and the role never go in a part record, its title included, whether through an agent's brief or your own edits. Words the datasheet itself uses for the part are fine.
- Datasheet facts only in a part record, except a pin's standard meaning, marked `our reading`. A suggestion, a calculation or a substitute part is never written as a datasheet fact; check any substitute's own ratings before proposing it.
- Pages are PDF pages (the viewer's page number), not the printed footer, which often differs.

A part record labels every value in one form, `min`, `typ`, `nom`, `max` or `unlabelled` before the number, and writes every number in one form, whatever the sheet's marker, except that a number that can be read two ways, and that neither the marker nor the evidence around it settles, is held: as printed, with a `?` straight after its digits, then its unit, and `(unsettled)` in brackets of its own at the end of a Value cell, as in `min 1,250? V (unsettled)`, with a line in Extraction that gives the row, the page, both readings and what was looked at. sparky can't pass on a held number. The part type's Ratings guide line is the one home of the label and both forms. Where the evidence around a number, not the marker, settled it, the record says why in a note that starts `read as`.
