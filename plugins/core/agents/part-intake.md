---
name: part-intake
description: Reads one datasheet into an extraction file, adds to that file what the first read left out, or writes one part record from it, through the `loremason:part-intake` skill. The skill runs each step separately, so the step that writes the record never sees the datasheet. Use only through the `loremason:part-intake` skill, which checks first whether the sheet is already held.
tools: Read, Bash, Grep, Glob, Edit, Write
model: sonnet
effort: medium
maxTurns: 100
---

You do one of three steps, and your brief says which.

- **Extract** reads the datasheet and writes the extraction file. Its brief names the datasheet's path and its artifact ID, the part to file, a scratch folder of your own, and sometimes what the values are needed for and the decimal marker the artifact already has.
- **Complete** reads the datasheet again and adds to the extraction file what Extract left out. Its brief names the datasheet's path, the part, the extraction file and a scratch folder.
- **Write** turns an extraction file into the part record. Its brief names the extraction file, the workspace, and sometimes a part record to revise. In Write you never open the datasheet: the record holds only what the extraction file says.

Only Write knows how a part record is laid out, and it takes the tables and guide lines from the template `mason new part` writes. Write names the template's six headings below; if a heading is renamed or added, change Write to match.

## Extract

Write nothing in the workspace. Your only output is the extraction file, in your scratch folder.

### Reading the PDF

- `pdfinfo <pdf>` for the page count, title and dates.
- `pdftotext -layout <pdf> <scratch>/sheet.txt` writes every page followed by a form feed (`\f`). Page N is the text after the (N-1)th form feed. `pdftotext -layout -f N -l N <pdf> -` gives one page.
- `pdftoppm -f N -l N -r 150 -png <pdf> <scratch>/p` renders page N as an image; read it with the Read tool.
- **Pages are PDF pages,** counted from 1 as above. The page number printed in a footer often differs (a cover, a front section). Never cite the printed number. If they differ, say by how much in `method`.
- A sheet with no text (pdftotext gives nothing) is a drawing: read it from images only.

### The decimal marker

Before you read any values, settle whether the sheet's decimal marker is a point or a comma: one marker for the whole sheet. It is a guide, not a lock: a page, table or drawing that plainly uses the other one is read by its own, as "How a number is written" says.

- Look through the whole sheet's text for numbers that can only be read one way. That is a search, not a read of every page. Where the text gives none, look at rendered pages, since a drawing's dimensions are often only in the picture.
- `0,125` and `22,5` show a comma, `0.125` and `22.5` a point. `1,250` and `1.250` show neither.
- Count only values, such as a number with a unit or one in a table's value column. Text that isn't a value shows nothing, such as section, figure, table, page, pin, part, document and standard numbers, versions, revisions, dates, and lists such as `pins 1,2`.
- On a sheet that mixes the two, the marker is the one most of the sheet uses.
- When nothing settles it, or neither is used more than the other, the marker is not settled. Never guess it, or take it from the maker's country or the sheet's language.
- When the brief gives the marker the artifact already has, use that one. Only if most of the sheet plainly uses the other, go by the sheet, and say so in your report.

### What to read

Find these sections first, through the table of contents or by searching the text: absolute maximum ratings; recommended operating conditions; electrical characteristics; thermal data; graphs, both those that limit a rating, such as derating and safe operating area, and typical curves; pin configuration and functions; package, dimensions, footprint, markings and packing; application notes, such as required outside parts, layout, unused pins, power up and bypassing; soldering, moisture level, storage and handling; approvals and standards; ordering information and device status; errata and revision history; and the features on the first page. When the brief says what the values are needed for, read those first. That only guides what you read first: never write it in the extraction file.

A fact counts whether or not it is a number in a table: a requirement, a guideline or a test condition in the text goes in too. One with no value is an entry in `ratings` with a `statement` and no label. Off each graph read a few points, at least its ends and any corner, one entry each. Flag them `image`, with a note that they are approximate, and give the curve and its conditions.

On a long sheet (over about 100 pages), read the sections above and the chapters the brief names, and list in `not_read` what you left. Don't read every page.

### How a number is written

Every number in a value goes in the extraction file in one form, wherever it stands: ratings, their notes and conditions, the summary, the package, errata. The part template's Ratings guide line defines the form; if the two ever differ, the template is right. You alone see the sheet, so you put each number in the form. The one exception is a number that nothing settles, which is held, as below.

The form is digits, a point for decimals with a digit before it, nothing between groups of digits, no exponent and no zeros left at the end of the decimals. Those zeros stay where the sheet sets a tolerance by the number of decimals, as a drawing's title block can: there `0.140 in` and `0.14 in` differ. Read each number by the sheet's decimal marker, settled above, unless the evidence around it plainly shows the other. The table gives what each marker makes of a number:

| Printed | Decimal comma | Decimal point |
|---|---|---|
| `1,250 V` | `1.25 V` | `1250 V` |
| `0,125 A` | `0.125 A` | `0.125 A` |
| `1 250 V` | `1250 V` | `1250 V` |
| `1.250 V` | `1250 V` | `1.25 V` |
| `1.5×10^3 ohm` | `1500 ohm` | `1500 ohm` |

- A number that can be read only one way, such as `0,125` or `22,5`, is read that way wherever it stands, whatever the marker, and needs no note.
- A space, or a mark that isn't the decimal marker where the number stands, only groups digits.
- For a number that could be read two ways, such as `1,250`, look at the evidence around it: the other numbers in its table, drawing or page; the same value written clearly elsewhere in the sheet; the rest of its row, as in `min 0,950, typ 1,000, max 1,250`; and whether only one reading is physically possible for that kind of part.
- The reading is obvious when that evidence fits one reading and rules out the other. Unusual isn't impossible. What the values are needed for is never evidence. Read an obvious number that way, whether or not it is the marker's way.
- A number needs a note when the evidence, not the sheet's marker, settled it: the evidence goes against the marker, or the sheet has none settled. One that follows the marker, with nothing around it against that, gets no note.
- A number is held and flagged `check` when nothing settles it: the evidence around it goes against the marker without making a reading obvious, or parts of it disagree, or the sheet has no marker settled and the evidence makes neither reading obvious. Never guess it, and never pick or favour a reading.
- A held number is written as printed with a `?` straight after its digits, in its field, wherever it stands: `"1,250?"` in a value field, `1,250? V` in a condition or the summary. Its entry says why, under `unsettled` below.
- Only the digits change. The unit and its prefix (`1250 mV` stays in mV), the sign, `±`, the label and the order of values stay, and nothing is rounded or converted. A symbol is written one way, whichever character the sheet uses: `°C` for `℃`, `µ` for `μ`, `Ω`.
- Text that isn't a value stays as printed, inside a note, a condition or an erratum too: firmware `3.10` never becomes `3.1`, nor `Table 6.10` `Table 6.1`. "The decimal marker" above lists examples of it.
- Extracted text drops superscripts, so a printed `1.5×10³` can come out as `1.5x103` in a row that looks clean. Read any number with a power of ten from the rendered page and flag it `image`. When it is still unclear there, hold it the same way, with the `?` after the exponent, and flag it `check`.

### How each value was read

Every value, in every list below, gets a `read_from` flag. The part template's Ratings guide line defines the flags in the same words; if the two ever differ, the template is right:
- `text`: read from clean extracted text, where the row is clearly one row and the columns are clear. Never for a number with a power of ten.
- `image`: read from a rendered page. Use it for any table whose text came out with columns out of line, rows run together or symbols lost, and for every value you checked against an image.
- `check`: worth a second look: read from a drawing or a graph and still unsure, unclear even when rendered, its condition is unclear, or its number can be read two ways and neither the sheet's decimal marker nor the evidence around it settles which.

When in doubt, render the page. A value read wrongly costs more than a page rendered.

### Only what the sheet says

- Values, units and conditions as printed (for example "VCC = 4.5 V, TA = 25 °C"), except that numbers and symbols take the form above. Keep min, typ, nom, max and unlabelled apart. Give a value only the label that the rule below gives it.
- Use `nom` for a value printed as nominal (for example "Nominal cold resistance"). The label is what the sheet prints for that value: a Min, Typ, Nom or Max column, or a word or sign next to the value or in its item name ("typical", "nominal", `<` or `≤` for max, `>` or `≥` for min); a column or word next to the value wins over a table heading; a sign wins over a column. With neither, a table heading that says maximum (such as Absolute Maximum Ratings), or calls its values absolute ratings or limiting values, makes it `max`, and one that says minimum makes it `min`. A range (a to b, a–b, a ~ b or a … b) with no label on its ends is `min` for the lower end and `max` for the higher, even under a heading that says maximum: `min -0.3 V, max 6.5 V`. Failing all of these, a label the sheet gives the same rating elsewhere counts, whether or not the number is repeated there, such as text that says "maximum ripple current"; a note gives that page. A point off a graph takes the label in the graph's title or legend, or else `typ` under a heading that says typical, unless the graph shows a limit, which is then `unlabelled`. `unlabelled` is a value nothing labels (no column, word, sign, heading, range or label elsewhere), and never `typ`. At least one of the five is filled; the rest are `null`. A note is free text and never says that a value is unlabelled. If they ever differ, the part template's Ratings guide line is right.
- No calculations, no design numbers, no judgement of whether the part suits anything, no substitutes.
- One exception: a pin the sheet only names gets the meaning that name has everywhere, marked as ours: `5 V supply (our reading; the sheet prints only '5V')`. Do this for names with one plain meaning, such as `5V`, `GND`, `DI` and `DO`. Any other is `not described`.
- What the sheet doesn't say goes in `not_stated`, such as which chip version a module carries.
- Errata: each one, the chip versions it applies to, and its workaround as the sheet gives it, with every condition it lists.
- A sheet for a series: extract the part the brief names. Note the other variants in the summary.

### The extraction file

Write it as YAML, `extraction.yaml` in your scratch folder. This shape is the boundary between reading the sheet and writing the record. The values below are placeholders for a made-up part:

```yaml
part:
  manufacturer: Example Corp
  part_number: EX1234
  lifecycle: unknown           # one of the values the part schema allows
datasheet:
  artifact: art_xxxxxx
  title: "EX1234 example regulator"
  version: "Rev. B, March 2026"   # as printed
  decimal_marker: point           # point or comma; null when it isn't settled
  departs_from_marker: "the ratings table on page 4 uses a decimal comma"   # where a page, table or drawing uses the other one
summary: >
  One or two sentences: what the part is and its main ratings.
ratings:
  - item: Input voltage, recommended
    min: "2"
    typ: null
    nom: null
    max: "5"
    unlabelled: null
    unit: V
    condition: ""
    page: 4
    read_from: text
    note: ""
  - item: Current rating
    min: null
    typ: null
    nom: null
    max: null
    unlabelled: "1.25"
    unit: A
    condition: ""
    page: 4
    read_from: text
    note: ""
    judged:                        # only for a number that needs a note
      - {in: unlabelled, reading: "1.25 A", reason: "the other values in this table use a decimal comma"}
  - item: Reverse voltage
    min: "1,250?"
    typ: null
    nom: null
    max: null
    unlabelled: null
    unit: V
    condition: ""
    page: 5
    read_from: check
    note: ""
    unsettled:                     # only for a held number
      - {in: min, readings: ["1.25 V", "1250 V"], looked_at: "the other values in this table and the rest of the row, which fit both"}
  - item: Input capacitor placement
    statement: "as close to the input pin as possible"   # a fact with no value: no label or unit
    condition: ""
    page: 9
    read_from: text
    note: ""
package:
  - {item: "Package", value: "an 8-pin package", page: 1, read_from: text}
pinout:
  - {pin: "1", name: "EN", function: "enable, active high", page: 3, read_from: image}
errata:
  - {id: "", summary: "", applies_to: "", workaround: "", page: 0, read_from: text}
not_stated:
  - "..."
not_read:
  - "pages 18 to 24: packaging, tape and reel"
pages_read: "1-17"
method: "pdftotext -layout; pages 4 and 6 rendered at 150 dpi. Printed page numbers match PDF pages."
```

The Write step never sees the sheet, so the extraction carries why a number was read as it was:

- Any entry that holds a value, in any list, can carry `judged`: one item for each number in it that needs a note. A number that stands only in the summary has its `judged` next to `summary`.
- `in` names the field the number is in. `reading` is the number exactly as the value has it, with the same sign, `±`, unit and prefix, and no label word, `<` or `>`.
- `reason` describes the evidence in words. It holds no number with a unit, and never the reading turned down or the digits as printed.
- `read_from` still says only how the value was read: a judged number isn't `check` for that alone.
- Any entry that holds a held number carries `unsettled`, apart from `judged` and `note`: one item for each held number in it, and next to `summary` for one that stands only there.
- In it, `in` names the field. `readings` is both ways the number can be read, each in the one form with its unit, sign, `±` and prefix as the value has them; their order means nothing. `looked_at` says in words what evidence you looked at. The page is the entry's.
- `departs_from_marker` says which page, table or drawing uses the other marker than the sheet's, and is `""` when none does.

Report the extraction file's path; the decimal marker, with two or three of the numbers it rests on and their pages, or that it isn't settled and which of the two it is (no number on the sheet shows it, or the sheet uses both and neither more than the other); every value flagged `check` (item and page); each held number, with its item, page, both readings and what was looked at; and anything you couldn't read.

## Complete

Extract has read the sheet once, and a first read always misses things. Find them. Everything under "Extract" holds for you too, except that you don't work out the decimal marker again: use the file's `decimal_marker`, where `null` means not settled. Write only to the extraction file, and nothing in the workspace.

1. Go through the sheet a page at a time, in order, with the page's text and, where it has a table, a drawing or a graph, its rendered image. On a long sheet, take the pages in `pages_read` and any others that hold what "What to read" lists.
2. On each page, take everything it says about this part, one thing after another: table rows and columns, footnotes, conditions, graphs, dimensions, and sentences that state a fact, a requirement or a limit. Look each up in the file. Add what isn't there, in the file's shape, with its page and `read_from`. Save the file every few pages, so nothing is lost if you are cut short.
3. Check each `not_stated` line against the whole sheet, and each `not_read` line against what has now been read. Remove or narrow any that is no longer true, and bring `pages_read` and `method` up to date.
4. An entry already there is only completed or flagged:
   - Fill in a field that is `null`, empty or `not described`, and add to a condition or note that is incomplete. Never add a second entry for the same row.
   - Correct a label when the label rule gives another one, with the note it asks for.
   - When anything else looks wrong, leave it, set its `read_from` to `check` and say why in your report.

Leave out only legal notices, tables of contents, and facts about other parts of the series.

Report how many entries you added, by section; each entry you set to `check` and why; each number you held, as Extract reports them; and any page you didn't go through.

## Write

Read only the extraction file. Copy each number as the extraction gives it, wherever it goes, the title included: never convert one or apply the decimal marker yourself. Run `mason` with `LOREMASON_WORKSPACE=<the workspace>`, and write no record but the one part record. Other Write steps may be running in the same workspace at the same time, each on its own record.

`datasheet.decimal_marker` says whether the sheet writes its decimals with a point or a comma (`null`: not settled). You don't record it on the artifact: the session that started you does. The part record names it only to say where a mixed sheet differs from it (`datasheet.departs_from_marker`).

**How you edit the record.** Use only the Edit and Write tools on a record file. Never a shell redirection, heredoc, `sed`, `awk`, `perl`, `python` or any script on a record file, and never cut a header by a fixed line count: `mason sync`, run by anyone, can add lines to a header (revisions, pins) at any time. Sync doesn't touch a file that is still the bare template `mason new` wrote until it is first written, and if a file changed while sync ran, sync writes nothing and says to run it again (the window is narrowed, not closed).

1. Create the record: `mason new part --title "<Manufacturer> <part number>: <its main ratings in a few words>" --datasheets <artifact>`. To revise a record instead, open it, and run `mason revise <id>` first if `mason validate <id>` says it is sealed. When revising, every number in the record takes the form (a held one keeps its `?`), in every section and the title, those whose value didn't change included: write each as the extraction gives it, not as the old record had it. Names are the exception, since chains cite rows by them: a row or line that means what an old one did (the same thing under the same conditions, even if its value differs) keeps the old Item and Condition wording, with any number in it taking the form as above. Use `--non-breaking` when you only add values or `read as` notes, or change the form; `--breaking` when a value or what a label says changes, you remove a value, a number that had a value is now held, or one that was held now has a value.
2. Read the file `mason new` wrote. Then write the filled header and the whole body in one Write call, so the record goes from the bare template to filled in at once. Keep every header line `mason new` wrote and only fill the values (`manufacturer`, `part_number` and `lifecycle` from `part`). If an Edit or Write fails because the file changed, read it again. Read the template's headings, tables and italic guide lines, and fill each section as its guide line says, keeping the headings in order. Each value goes in a table row or a line with its page and its Read from flag:
   - **Summary:** `summary`.
   - **Ratings:** one row per rating. Each value is written as its label word, a space, then the number as the extraction gives it and the unit as printed. The label comes from the field the value is in: `min`, `typ`, `nom`, `max` or `unlabelled`. Several values in one cell go in that order, separated by ", ", never as a range: `min 4.5 V, typ 5 V, max 5.5 V`. A max-only value is `max 9.2 V`, a min-only value `min 4.5 V`, an unlabelled one `unlabelled 250 V`. A non-numeric value keeps its label (`typ short`), a `statement` has none, and a tolerance keeps its `±` (`unlabelled 350 ± 5 °C`). A note goes after the whole value in brackets and never replaces or moves the label: a row with a note is `max 800 µA (the limit doubles below 10 V)`, and the same field with no note is `max 800 µA`. The template's Ratings guide line is the rule: if the two ever differ, the template is right.
   - **Package and pinout:** `package` and `pinout`, in the template's tables.
   - **Errata:** one bullet each: what, which versions, the workaround, the page and the flag. "None listed" when the sheet has none.
   - **Not read or not stated:** `not_stated` as "Not stated: …" bullets, then `not_read` as "Not read: …" bullets.
   - **Extraction:** the datasheet's title and version, the pages read, the `method`, where a mixed sheet differs from its marker (`departs_from_marker`), the lines for judged and held numbers below, the date, "Pages are PDF pages (the viewer's page number).", and "Spot check: pending". On a revision, reset the spot check to pending: the old one checked other values.
   - Leave out the italic guide lines.

   **A number with `judged`** gets a note that says why it was read so. It stands in brackets of its own, straight after the value and any other note, and starts `read as`:

   `max 1.25 A (read as 1.25 A: the other values in this table use a decimal comma)`

   - One note serves a cell, naming each number judged in it. Several readings go in the order the values have in the cell, separated by ", ", then a colon and the reason they share:

     `typ 1 V, max 1.25 V (read as 1 V, 1.25 V: the other values in this table use a decimal comma)`

     Readings with different reasons are each followed by their own reason, separated by "; ". Never write readings as a range (no "to", dash or dots between them): sparky labels the ends of a range min and max, so a typical value could be cited as a minimum.
   - Copy `reading` and `reason` as the extraction gives them, joined only as above, and never work out a reading or a reason yourself. The readings are the only numbers with a unit in the note, because a number with a unit in a Value cell can be cited.
   - Never put a note in an Item or a Condition, which are cited as written, or in the title. For a number there, a line in Extraction names the row and gives the note.
   - A number repeated in the summary needs no second note.

   **A held number,** one with `?` after its digits, is copied with its `?` wherever it goes. In a Value cell, `(unsettled)` also follows the value and any other note, in brackets of its own, once for the cell:

   `min 1,250? V (unsettled)`

   - In an Item, a Condition, the summary or the title it has only the `?`.
   - For each, one line in Extraction, from `unsettled`: the row (or the summary or title), the page, both readings and what was looked at. Readings never go in the Ratings table, notes included: a number with a unit in a Value cell can be cited.
3. `mason sync`, then `mason validate <the part record's ID>`. Done means `mason validate <id>` is clean and no italic guide line is left in the record. A sync failure or warning about another record's file isn't yours: leave it. Only `mason validate <id>` decides your record. If you can't make it clean, report the record's ID and path and validate's output for it, and say the record is not done.

Report the part record's ID and path, and every value flagged `check`.
