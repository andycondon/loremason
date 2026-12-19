# Sparky (electrical design), part 3: the seams

## Why this exists

loremason is a general context graph, and electrical rules are domain code most of its users won't need. This part says where the electrical code splits off, and what it needs from the core to do that.

## Where the line falls

```mermaid
flowchart LR
  subgraph core[Core: any project with parts]
    pdf[Datasheet] -->|hold + checksum,<br/>part intake| part[Part record<br/>cited values]
    part --> bom[BOM lines]
  end
  subgraph sp[Sparky: electrical only]
    chain[Chain<br/>supply to load] -->|sparky margin| report[Margin report]
  end
  part -->|"cited worst-case values"| chain
```

The core turns a datasheet into a part record with cited values, and that's useful to any project with parts. Sparky starts where electrical rules start: a chain of parts from supply to load, checked for margin.

- **Electrical-specific:** the margin check (`packs/sparky/margin`) and the `chain` type.
- **Generic:** part records, held datasheets, BOM lines, product file references, reading a table out of a record, and part intake. A software project uses these too, and a mechanical pack would need part intake as well: fasteners and bearings have datasheets.
- **The seam already exists in code.** `packs/sparky/margin` depends only on the graph, record, registry and check packages, and `sparky margin` is a thin wrapper around it.

## How sparky splits out

1. **Fence.** Already in place: `packs/sparky/margin` imports only core packages. The depguard rules in the golangci-lint config keep it that way.
2. **Pack.** Done: the `chain` type and the margin check are the sparky pack.
3. **Binary.** Done: the `sparky` binary (`cmd/sparky`) takes `margin`, and `mason` no longer has it. It will take later electrical commands, such as power systems. `mason` keeps only the `chain` schema. Sparky is the first pack to split out, because it splits cleanly.

See [the structure](../packs.md#the-structure) and [the build order](../packs.md#build-order).

## What electrical needs from the core

[The core and its packs](../packs.md#what-the-core-provides) provides all of these.

- **Type packs** that add a type (`chain`). `part` and `bom_line` stay in the core, because software projects use them too.
- **An outside-source hook.** A held datasheet already pins a checksum on its artifact. A changed sheet flags the part records that cite it, not just warns.
- **A plugin split.** The sparky plugin starts with a reviewer lens: every value cited, worst case used. Part intake and the spot check go in the core plugin.
- **The record format as a versioned contract.**

## Next step

See [the build order](../packs.md#build-order).
