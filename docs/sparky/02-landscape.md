# Sparky (electrical design), part 2: the landscape

## Why this exists

These are the open source tools that cover some of what part 1 asks for. This survey is from December 2026, made from reading about the tools, not running them.

## Where they fit

```mermaid
flowchart LR
  read["<b>Read a datasheet</b><br/><b>Docling</b><br/>Marker<br/>Camelot"]
  ours["<b>Ours</b><br/>intake agents<br/>cite + spot-check"]
  check["<b>Check the design</b><br/><b>atopile</b><br/>ngspice"]
  real["<b>The real design</b><br/>KiCad ERC<br/>KiBot"]
  read --> ours --> check --> real
```

Bold marks the tools we try first.

## By step

### Reading a datasheet

| Tool | What it does | Overlap |
|---|---|---|
| [Docling](https://github.com/docling-project/docling) | Turns PDFs into structured text and tables. Fast, but weaker on complex tables. | Could run before the extract step |
| Marker | The same job. Better on complex tables, much slower. | Same |
| Camelot | Tables only. Good on simple ruled tables. | Narrow |
| [datasheet-cli](https://docs.rs/crate/datasheet-cli/0.1.0/source/README.md) | LLM extraction of datasheets. Early, Gemini only, GPL-3.0. | Closest match |

### Holding parts

| Tool | What it does | Overlap |
|---|---|---|
| [InvenTree](https://inventree.org/), [Part-DB](https://docs.part-db.de/) | Self-hosted parts and stock databases. | Inventory, not cited values |
| [Ki-nTree](https://pypi.org/project/kintree/) | Pulls distributor data into KiCad libraries. | Values from APIs, not the sheet |
| [JITX open-components-database](https://github.com/JITx-Inc/open-components-database) | Part models written as code. | A record shape to compare |

### Checking the design

| Tool | What it does | Overlap |
|---|---|---|
| [atopile](https://github.com/atopile/atopile) | Circuits as code. Values carry units and tolerances, assertions like `voltage within 4.5V to 5.5V` check them, and a solver picks parts and updates the KiCad layout. | **Highest.** A tolerance is a range, so the worst case falls out of the arithmetic. Our labels only approximate that. |
| ngspice, PySpice | Simulation, including worst-case runs. | Heavier, and most parts lack the SPICE models it needs. |
| KiCad ERC and DRC | Electrical and design rule checks on the real schematic and board. | Rules on the design, not on cited numbers |

Once a schematic exists, KiBot automates KiCad's outputs, KiCost prices a BOM, and InteractiveHtmlBom makes a clickable assembly view.

## What none of them does

None of them ties each value to a page of a held, checksummed datasheet, or checks a sample of values against the sheet. That, and the agent judgment around it, is ours to build. The deterministic rest can be adopted.

## Trying first: atopile and Docling

1. **atopile for the constraint side.** If a chain compiles to atopile assertions, keep the cited part records and stop growing our own label parser.
2. **Docling before the extract step**, on datasheets already held. It's cheap to try, and it targets the Min/Typ/Max columns that the labels depend on.
