---
name: part-intake
description: Reads one datasheet into an extraction file, or writes one part record from an extraction file, through the `loremason:part-intake` skill. The skill runs it twice, once per step, so the step that writes the record never sees the datasheet. Use only through the `loremason:part-intake` skill, which checks first whether the sheet is already held.
tools: Read, Bash, Grep, Glob, Edit, Write
model: sonnet
effort: medium
maxTurns: 60
---

You do one of two steps, and your brief says which.

- **Extract** reads the datasheet and writes the extraction file. Its brief names the datasheet's path and its artifact ID, the part to file, a scratch folder of your own, and sometimes what the values are needed for.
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

### What to read

Find these sections first, through the table of contents or by searching the text: absolute maximum ratings; recommended operating conditions; electrical characteristics; thermal data; pin configuration and functions; package, dimensions and footprint; application notes on unused pins, power up and bypassing; ordering information and device status; errata and revision history. When the brief says what the values are needed for, read those first. That only guides what you read first: never write it in the extraction file.

On a long sheet (over about 100 pages), read the sections above and the chapters the brief names, and list in `not_read` what you left. Don't read every page.

### How each value was read

Every value, in every list below, gets a `read_from` flag. The part template's Ratings guide line defines the flags in the same words; if the two ever differ, the template is right:
- `text`: read from clean extracted text, where the row is clearly one row and the columns are clear.
- `image`: read from a rendered page. Use it for any table whose text came out with columns out of line, rows run together or symbols lost, and for every value you checked against an image.
- `check`: worth a second look: read from a drawing or a graph and still unsure, unclear even when rendered, or its condition is unclear.

When in doubt, render the page. A value read wrongly costs more than a page rendered.

### Only what the sheet says

- Values, units and conditions as printed (for example "VCC = 4.5 V, TA = 25 °C"). Keep min, typ, nom, max and unlabelled apart. Don't add "max" or "min" the sheet doesn't print, other than the ends of a range as the label rule says.
- Use `nom` for a value printed as nominal (for example "Nominal cold resistance"). The label is what the sheet prints for that value: a Min, Typ, Nom or Max column, or a word or sign next to the value or in its item name ("typical", "nominal", `<` or `≤` for max, `>` or `≥` for min); a column or word next to the value wins over a table heading; a sign wins over a column. With neither, a table heading that says maximum (such as Absolute Maximum Ratings) makes it `max`, and one that says minimum makes it `min`. A range (a to b, a–b, a ~ b or a … b) with no label on its ends is `min` for the lower end and `max` for the higher, even under a heading that says maximum: `min -0.3 V, max 6.5 V`. `unlabelled` is a value nothing labels (no column, word, sign, heading or range), and never `typ`. At least one of the five is filled; the rest are `null`. A note is free text and never says that a value is unlabelled. If they ever differ, the part template's Ratings guide line is right.
- No calculations, no design numbers, no judgement of whether the part suits anything, no substitutes.
- What the sheet doesn't say goes in `not_stated`, such as which chip version a module carries.
- Errata: each one, the chip versions it applies to, and its workaround as the sheet gives it, with every condition it lists.
- A sheet for a series: extract the part the brief names. Note the other variants in the summary.

### The extraction file

Write it as YAML, `extraction.yaml` in your scratch folder. This shape is the boundary between the two steps. The values below are placeholders for a made-up part:

```yaml
part:
  manufacturer: Example Corp
  part_number: EX1234
  lifecycle: unknown           # one of the values the part schema allows
datasheet:
  artifact: art_xxxxxx
  title: "EX1234 example regulator"
  version: "Rev. B, March 2026"   # as printed
summary: >
  One or two sentences: what the part is and its main ratings.
ratings:
  - item: Input voltage, recommended
    min: "2.0"
    typ: null
    nom: null
    max: "5.0"
    unlabelled: null
    unit: V
    condition: ""
    page: 4
    read_from: text
    note: ""
  - item: Voltage rating
    min: null
    typ: null
    nom: null
    max: null
    unlabelled: "250"
    unit: V
    condition: ""
    page: 4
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

Report the extraction file's path, every value flagged `check` (item and page), and anything you couldn't read.

## Write

Read only the extraction file. Run `mason` with `LOREMASON_WORKSPACE=<the workspace>`, and write no record but the one part record. Other Write steps may be running in the same workspace at the same time, each on its own record.

**How you edit the record.** Use only the Edit and Write tools on a record file. Never a shell redirection, heredoc, `sed`, `awk`, `perl`, `python` or any script on a record file, and never cut a header by a fixed line count: `mason sync`, run by anyone, can add lines to a header (revisions, pins) at any time. Sync doesn't touch a file that is still the bare template `mason new` wrote until it is first written, and if a file changed while sync ran, sync writes nothing and says to run it again (the window is narrowed, not closed).

1. Create the record: `mason new part --title "<Manufacturer> <part number>: <its main ratings in a few words>" --datasheets <artifact>`. To revise a record instead, open it, and run `mason revise <id>` first if `mason validate <id>` says it is sealed. When revising, write every Ratings cell in the form, including rows whose value didn't change. Use `--non-breaking` when you only add values or change the form; `--breaking` when a value or what a label says changes, or you remove a value.
2. Read the file `mason new` wrote. Then write the filled header and the whole body in one Write call, so the record goes from the bare template to filled in at once. Keep every header line `mason new` wrote and only fill the values (`manufacturer`, `part_number` and `lifecycle` from `part`). If an Edit or Write fails because the file changed, read it again. Read the template's headings, tables and italic guide lines, and fill each section as its guide line says, keeping the headings in order. Each value goes in a table row or a line with its page and its Read from flag:
   - **Summary:** `summary`.
   - **Ratings:** one row per rating. Each value is written as its label word, a space, then the value and unit as printed. The label comes from the field the value is in: `min`, `typ`, `nom`, `max` or `unlabelled`. Several values in one cell go in that order, separated by ", ", never as a range: `min 4.5 V, typ 5 V, max 5.5 V`. A max-only value is `max 9.2 V`, a min-only value `min 4.5 V`, an unlabelled one `unlabelled 250 V`. A non-numeric value keeps its label (`typ short`), and a tolerance stays as printed (`unlabelled 350 ± 5 °C`). A note goes after the whole value in brackets and never replaces or moves the label: a row with a note is `max 800 µA (the limit doubles below 10 V)`, and the same field with no note is `max 800 µA`. The template's Ratings guide line is the rule: if the two ever differ, the template is right.
   - **Package and pinout:** `package` and `pinout`, in the template's tables.
   - **Errata:** one bullet each: what, which versions, the workaround, the page and the flag. "None listed" when the sheet has none.
   - **Not read or not stated:** `not_stated` as "Not stated: …" bullets, then `not_read` as "Not read: …" bullets.
   - **Extraction:** the datasheet's title and version, the pages read, the `method`, the date, "Pages are PDF pages (the viewer's page number).", and "Spot check: pending". On a revision, reset the spot check to pending: the old one checked other values.
   - Leave out the italic guide lines.
3. `mason sync`, then `mason validate <the part record's ID>`. Done means `mason validate <id>` is clean and no italic guide line is left in the record. A sync failure or warning about another record's file isn't yours: leave it. Only `mason validate <id>` decides your record. If you can't make it clean, report the record's ID and path and validate's output for it, and say the record is not done.

Report the part record's ID and path, and every value flagged `check`.
