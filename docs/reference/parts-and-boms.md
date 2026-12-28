# Rules for parts and bills of materials

These rules are for people and agents who write records for an electronics design in a loremason workspace. [Adding datasheets and checking a power path](../guide/parts-and-margin-checks.md) shows the steps. The rules for every record are in [Rules for records](records.md).

`mason validate` checks only some of them.

## What goes where

| Fact                                                   | Where it goes                                              |
| ------------------------------------------------------ | ---------------------------------------------------------- |
| What the datasheet says                                | the part record                                            |
| A reason that holds for any design, such as "obsolete" | the part record                                            |
| The datasheet file                                     | an artifact record, which the part's `datasheets` links to |
| Which part you chose, and why                          | the line of the bill of materials                          |
| This design's drops, margins and currents              | the line, or a [chain](margin-checks.md)                   |

A design record that isn't a line or a chain names a part with `mentions`. To state a rating as a belief, support it with evidence `from` the datasheet's artifact, not from the part.

## Part records

Create one with `mason new part`, or ask Claude to use the `loremason:part-intake` skill, which also files the datasheet.

- **It belongs to no initiative**, so that any design can use it.
- **The title** has the manufacturer and part number, because `mason find` searches only titles and body text. Fill in `manufacturer` and `part_number` too: `mason validate` warns if two parts have the same ones.
- **`lifecycle`** is `active`, `not_recommended`, `obsolete` or `unknown`. Edit it in the file.
- **Only facts from the datasheet** go in the body, except the standard meaning of a pin the sheet only names, marked `our reading`. What the sheet doesn't say goes under `## Not read or not stated`.

You can edit a part without `mason revise`. Nothing then lists the designs that use it: `mason show <part>` names them, so check those yourself.

### The Ratings table

| Column    | Holds                                                            |
| --------- | ---------------------------------------------------------------- |
| Item      | the rating's name, which chains cite as written                  |
| Value     | a label, then the number: `max 30 mΩ`, or `min 4.5 V, max 5.5 V` |
| Condition | when the value holds, such as `25 °C`, or nothing                |
| Page      | the page in the PDF viewer, not the number printed on it         |
| Read from | `text`, `image`, or `check` if it needs a second look            |

The labels are `min`, `typ`, `nom`, `max` and `unlabelled`. Use the one the datasheet gives, and never guess `typ`. A guideline or other fact with no value has no label. The template that `mason new part` writes has the full rule. Keep the Item, Value and Condition headings, because [the margin check](margin-checks.md) reads them.

Write the number in every value, wherever it stands in the record, in digits, with a point for decimals, nothing between groups of digits and no exponent: `1250 V`, `0.125 A`. Don't copy `1,250 V` or `1.5×10^3 ohm` as printed: sparky, which runs the margin check, doesn't read such a number. Leave out zeros at the end of the decimals, unless the sheet sets a tolerance by the number of decimals. Keep the unit, but write its symbols as `°C`, `µ` and `Ω`, whichever character the sheet uses.

If you can't tell whether a printed `1,250 V` means 1250 V or 1.25 V, don't guess. Copy the number with a `?` after its digits, as in `min 1,250? V (unsettled)`, and put `check` under Read from. Give both readings under `## Extraction`. sparky doesn't read this number either, until you settle it and rewrite it.

### What `sparky check` reads

`sparky check` compares a KiCad drawing with the records. It reads these from each selected part, and `mason validate` checks none of the rules for them. The first three stand under `## Package and pinout`:

- **Pins:** one table with the columns `Pin` and `Name`. A second table with a `Pin` column, or a pin table with no `Name` column, is a fault, and the drawing isn't compared until you fix it. Pins are checked by name only if a `Pin` cell is a number.
- **Packages:** table rows whose Item is `Package` or `Packages`, or list lines such as `- Package: SOIC-14`. A comma and a detail can follow the Item. A footprint for another package fails the check. If sparky can't tell, it only warns.
- **Order codes:** a drawing can give an order code that starts with the `part_number` in its place, but only one that the record lists. List it, outside brackets, in a row or list line whose Item starts with `Orderable`, `Ordering` or `Order code`. Listing doesn't help when the `part_number` ends in a digit and the code goes on with another, such as `RC0402FR-07` and `RC0402FR-0710KL`. sparky takes that code for another part number and reports a difference.
- **Datasheet link:** a link in the drawing has to match the `url` of an artifact in `datasheets`. If none matches but one has an empty `url`, or `datasheets` is empty, sparky only warns.

## Held files

A *held file* is a file, such as a datasheet, whose checksum loremason keeps so that it can notice a change. Its record is an artifact:

| Field         | Holds                                                                                                                                                                                    |
| ------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `kind`        | `file`                                                                                                                                                                                   |
| `path`        | the file's path from the workspace's top folder, or `<product>:<path>`                                                                                                                   |
| `url`         | where it came from, or `""`                                                                                                                                                              |
| `sha256`      | the checksum, which `mason rehash` writes                                                                                                                                                |
| `conventions` | how the file writes decimals: `{decimal_marker: point}` or `{decimal_marker: comma}`. Leave it out if that isn't clear. Part intake fills it in, and reads the file's other parts by it. |

- **Folder:** datasheets go in `datasheets/`, unless the workspace's `CLAUDE.md` names another.
- **Name:** `<manufacturer>-<part or series>.pdf`, in lowercase with hyphens.
- **One record for each file.** `mason validate` warns about a second with the same checksum in the same place.
- **A file in a product's repo** has a path such as `firmware:docs/pinout.pdf`. The [configuration](configuration.md) says where `firmware` is. Leave its `url` empty.

To file one:

1. Copy the file into place, and create the record with `mason new artifact`.
2. Fill in `kind`, `path` and `url`.
3. Run `mason rehash <artifact> -m "<where it came from>"`. Never work out the checksum yourself.
4. Run `mason sync`.

### When the file changes

A new version replaces the old file, under the same record. Don't keep both. `mason validate` warns when a held file is missing, can't be read or has changed.

1. Run `mason rehash <artifact> -m "<why>"`. `mason stale` then lists each part that links to it.
2. Remove `conventions` from the artifact, if it's there. It describes the old file, and part intake would read the new one by it.
3. Read the part's values again, and correct the record.
4. Run `mason recheck <part> <artifact> -m "<why>"`, then `mason sync`.

Beliefs that rest on the old file aren't listed. Find their evidence with `mason show <artifact>`, and check them yourself.

## Bills of materials

A bill of materials is the lines of one initiative. Each line is a role to fill, such as "input fuse", and a record of its own. Create one with `mason new bom_line`, or let [part intake](#candidates-that-part-intake-adds) make it.

| Field        | Holds                                                              |
| ------------ | ------------------------------------------------------------------ |
| `status`     | `have` (in hand), `need` (chosen, to buy) or `decide` (not chosen) |
| `quantity`   | how many the design uses                                           |
| `serves`     | the requirement it's for, if any                                   |
| `candidates` | the parts that might fill the role                                 |

A line looks like this when a part is chosen (shortened):

```yaml
title: Power jack
status: need
quantity: 1
candidates:
  - {id: c1, title: Lowest contact resistance, part: part_a1b2c3, status: selected}
  - {id: c2, title: Too tall for the case, part: part_d4e5f6, status: set_aside}
```

- **A candidate's `title`** is the reason for its status, in one line. Longer reasons go in the line's body.
- **A candidate's `status`** is `candidate`, `selected` or `set_aside`. Keep the ones you set aside, so that the reason isn't lost.
- **A candidate's `quantity`** is optional. `mason show <line>` prints it.
- **Select at most one.** `mason validate` warns about a second, and about a candidate that isn't a part.
- **Don't copy the part's `lifecycle`.** `mason show <line>` shows it.

Edit all of these in the file. `mason status` doesn't set a line's status, and no change here needs `mason revise`. If the requirement in `serves` changes, `mason stale` doesn't list the line.

`mason where <initiative>` lists the lines under "bill of materials".

### Candidates that part intake adds

Name an initiative and a role in a request to `loremason:part-intake`, and it adds the part to that initiative's line whose title is the role, ignoring case. If you name only one of the two, Claude asks for the other. With neither, no line is made or changed. A part already filed is added without reading its datasheet again. The report names the line.

A newly read part is added only once it is done:

- The spot check, which compares a sample of its values with the datasheet, is filed as evidence.
- The datasheet's artifact, that evidence and the part record each pass `mason validate`.
- The artifact's decimal marker, or its lack of one, is still what the record was written from. If not, the part is read again first.

If a part can't be done, it gets no entry and no new line, and the report says why.

The entry links the part. Its `status` is always `candidate`, even for a part read in only to rule it out, and its `title` gives the request's reason for reading the part in. If the request gives none, the title says just that: Claude is told not to invent a reason or ask for one. A part already on the line isn't added again, and its entry stays as it is.

If no title is the role but one is close, such as "Level-shifting buffer" for "level shifter", Claude names each close line and asks which you mean, or whether to make a new one. It asks before it writes anything, the part record included, and never adds to a close line without asking. A line you pick keeps its title.

If no title is close, or you ask for a new line, part intake makes one once the part is done, or straight away for a part already filed. The report says that the line is new. It starts with:

- **title:** the role as you worded it, without a leading "the", "a" or "an", and with a capital first letter
- **`quantity`:** 1
- **`status`:** `decide`
- **candidates:** that part alone, with the same entry as on any other line

Several parts for one new role share one line. Claude doesn't ask for the quantity or the status.

Selecting a part, setting one aside, and the line's `status` and `quantity` are left to you, on a new line too.
