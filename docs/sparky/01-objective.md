# Sparky (electrical design), part 1: the objective

## Why this exists

loremason was built for the context around software projects, and those projects often include a board. A few electrical mechanics now live in loremason. This short series is for deciding where they go next. It isn't an implementation plan.

## The objective

Design a board the way loremason handles software decisions:

- Every number the design relies on traces back to a page of a datasheet that is held and checksummed.
- Checks over those numbers say when the design no longer holds.
- Part records and held datasheets are shared across projects. Chains and checks belong to one board's design.

```mermaid
flowchart LR
  pdf[Datasheet PDF] -->|hold + checksum| held[Held datasheet]
  held -->|extract| ext[Extraction]
  ext -->|write| part[Part record<br/>cited values]
  held -.->|spot-check a sample| part
  part --> chain[Chain<br/>supply to load]
  chain -->|sparky margin| report[Margin report]
  part --> bom[BOM lines]
  bom -.->|later| kicad[KiCad netlist + BOM]
```

The solid arrows exist today. The dotted line to KiCad doesn't yet.

## What exists today

| Piece | What it does |
|---|---|
| Held datasheets | Each datasheet is filed with a checksum, so a value can cite the exact file it came from. |
| Part records | Each value in a part's Ratings cites a datasheet row and carries a label: `min`, `typ`, `nom`, `max` or `unlabelled`. |
| Part intake | Extract the sheet, write the record from the extraction alone, then spot-check a sample of values against the sheet. |
| Chains and `sparky margin` | A series power path from supply to load, checked for voltage margin and current against cited worst-case values. |
| Bill of materials (BOM) lines | BOM entries, plus links to design files kept in a product's own repository. |

## What the tools should do

1. Read a datasheet into a part record whose values cite their page.
2. Check a design's numbers against those cited values. Voltage margin works today. Power dissipation, thermal, branching paths and electrical rule checks (ERC) over the records follow, in an order set when building; atopile may cover several.
3. Agree with the real design: check the KiCad netlist and BOM against the records.
4. Say what to re-check when a part, a sheet or a requirement changes.

## Principles

- **Cited, not copied.** A number without a source is a warning, not a fact.
- **Worst case by default.** A check uses the bound that hurts, and says so when it can't.
- **Text first.** Records are plain files. Tools read and check them; they don't own them.
- **Community tools for the deterministic parts, ours for the reasoning.** Adopt stable tools for parsing PDFs, solving constraints and reading KiCad files. Build our own where agents judge, cite and spot-check (part 2).
- **One maintainer.** Small tools that each do one job (part 3).

## Next steps

1. **A Docling spike** on the datasheets already held. It passes if every value the existing part records cite turns up in Docling's tables, in the right Min, Typ or Max column. It answers:
   - *Feed or replace the extract step?* Feed it if it saves the agent work with no new errors. Replace part of it only if it matches the records with no misses.
   - *Does the held checksum still cover what the agent reads?* Yes, if a pinned Docling version gives the same output from the same file twice. Otherwise its output gets held too.
2. **An atopile spike** on one existing chain. It passes if:
   - the chain compiles to atopile assertions that give the same verdict as `sparky margin`;
   - every value in the atopile source names its part record and datasheet row;
   - a written mapping covers `min`, `max`, a value with one bound, and a `typ` with none, and a value it can't map is reported, not guessed.

   It also reports whether atopile can check numbers without owning the KiCad files.
3. **The core pieces, with foreman:** see [the build order](../packs.md#build-order).

## The other parts

- [Part 2: the landscape](02-landscape.md): open source tools for each step, and what none of them does.
- [Part 3: the seams](03-seams.md): where the electrical code splits from loremason, and what it needs from the core.
