---
id: part_000000
title: 'Example Corp EX1234: 5 V, 1.25 A linear regulator'
manufacturer: Example Corp
part_number: EX1234
lifecycle: active
datasheets:
  - art_7k3m9q
created: 2026-12-27
---

## Summary

A linear regulator that gives 5 V at up to 1.25 A and is rated for 2,500? h.

## Ratings

| Item | Value | Condition | Page | Read from |
| --- | --- | --- | --- | --- |
| Input voltage | min 6 V, max 12 V | a \| b | 4 | text |
| Output current | unlabelled 1.25 A (read as 1.25 A: the other values in this table use a decimal comma) |  | 4 | text |
| Reverse voltage | min 1,250? V (unsettled) |  | 5 | check |
| Capacitor placement | as close to the input pin as possible |  | 9 | text |

## Package and pinout

| Item | Value | Page | Read from |
| --- | --- | --- | --- |
| Package | an 8-pin package, 1,250? mm high (unsettled) | 1 | text |

| Pin | Name | Function | Page | Read from |
| --- | --- | --- | --- | --- |
| 1 | EN 1.8V | enable above 1.5 V, off below 1,250? V (read as 1.5 V: the drawing beside it) | 3 | image |

## Errata

- E1: the output overshoots at start-up by 1,250? V; applies to: revision A; workaround: raise the enable pin only after the input has settled; page 14; read from: text

## Not read or not stated

- Not stated: which revisions are still made
- Not read: pages 18 to 24: packaging

## Extraction

- Datasheet: EX1234 example regulator
- Version: Rev. B, March 2026
- Pages read: 1-17
- Method: pdftotext -layout
- Departs from the decimal marker: the ratings table on page 4 uses a decimal comma
- Unsettled: Ratings row "Reverse voltage", page 5: 1.25 V or 1250 V; looked at: the rest of the row, which fits both
- Unsettled: Package row "Package", page 1: 1.25 mm or 1250 mm; looked at: the package drawing
- Pin "1" (EN 1.8V), page 3: read as 1.8V: the pin table beside it
- Unsettled: Pin "1" (EN 1.8V), page 3: 1.25 V or 1250 V; looked at: the text on page 3
- Unsettled: Erratum "E1", page 14: 1.25 V or 1250 V; looked at: the figure with the erratum
- Summary: read as 5 V: the table it comes from uses a decimal comma
- Unsettled: Title: 2.5 h or 2500 h; looked at: the text on page 1
- Date: 2026-12-27
- Pages are PDF pages (the viewer's page number).
- Spot check: pending
