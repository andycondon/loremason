---
id: part_000000
title: 'Reading files: safely'
manufacturer: ""
part_number: ""
lifecycle: unknown
datasheets: []
created: 2026-11-25
---

## Summary

_What the part is, in a sentence or two. Facts from the datasheet only: a design's role for it and its derived numbers belong to that design's records._

## Ratings

_One row per value. Page is the PDF page (the viewer's page number, not the printed footer). Read from: `text` (read from clean extracted text), `image` (read from a rendered page) or `check` (worth a second look: read from a drawing or graph and still unsure, unclear even when rendered, its condition is unclear, or its number can be read two ways and neither the sheet's decimal marker nor the evidence around it settles which). Value: each value comes after its label (`min`, `typ`, `nom`, `max` or `unlabelled`); several go in that order, separated by ", ", never as a range: `min 4.5 V, max 5.5 V`. The label is what the sheet prints for that value: a Min, Typ, Nom or Max column, or a word or sign next to the value or in its item name ("typical", "nominal", `<` or `≤` for max, `>` or `≥` for min); a column or word next to the value wins over a table heading; a sign wins over a column. With neither, a table heading that says maximum (such as Absolute Maximum Ratings), or calls its values absolute ratings or limiting values, makes it `max`, and one that says minimum makes it `min`. A range (a to b, a–b, a ~ b or a … b) with no label on its ends is `min` for the lower end and `max` for the higher, even under a heading that says maximum: `min -0.3 V, max 6.5 V`. Failing all of these, a label the sheet gives the same rating elsewhere counts, whether or not the number is repeated there, such as text that says "maximum ripple current"; a note gives that page. A point off a graph takes the label in the graph's title or legend, or else `typ` under a heading that says typical, unless the graph shows a limit, which is then `unlabelled`. `unlabelled` is a value nothing labels (no column, word, sign, heading, range or label elsewhere), and never `typ`. A fact with no value, such as a layout guideline, is a row too: Item names it, and Value is what the sheet says, with no label. A note follows in brackets: `max 9.2 V (falls to 8 V above 85 °C)`. Numbers, in every value anywhere in the record (ratings, notes, conditions, summary, title, package, errata): digits, a point for decimals with a digit before it, nothing between groups of digits, no exponent and no zeros left at the end of the decimals (they stay where the sheet sets a tolerance by the number of decimals, as a drawing can: `0.140 in`): `1250 V`, `0.125 A`, `1500 ohm`. Only the digits change: unit, prefix and sign stay, and nothing is rounded or converted. A symbol is written one way whichever character the sheet uses: `°C`, `µ`, `Ω`. A number that can be read two ways, and that neither the sheet's decimal marker nor the evidence around it settles, is held, the one exception to that form: the number as printed, a `?` straight after its digits (after the exponent of a power of ten), then its unit, and `(unsettled)` in brackets of its own after the value and any other note: `min 1,250? V (unsettled)`. It is flagged `check`. Its readings go in Extraction, never in a Value cell. In an Item, a Condition, the summary or the title it has only the `?`. Text that isn't a value stays as printed, such as part, document, pin, page, section, figure, table and standard numbers, versions, revisions and dates. The margin check reads this table: keep the Item, Value and Condition headings, and cite an Item as written._

| Item | Value | Condition | Page | Read from |
| --- | --- | --- | --- | --- |

## Package and pinout

_The package and the pinout, each value with its Page and Read from as in Ratings._

| Item | Value | Page | Read from |
| --- | --- | --- | --- |

| Pin | Name | Function | Page | Read from |
| --- | --- | --- | --- | --- |

## Errata

_Each erratum: what it is, the chip versions it applies to, the workaround, its page and Read from._

## Not read or not stated

_What the datasheet doesn't say, and what wasn't read._

## Extraction

_The datasheet's title and version or release date, the pages read, how they were read, and the spot check. Pages throughout are PDF pages._
