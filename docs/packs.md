# The core and its packs

## Why this exists

loremason splits into a core and packs: sparky for electrical design and foreman for delivery. This page describes that split, and what both packs build on. The [sparky](sparky/01-objective.md) and [foreman](foreman/01-objective.md) series cover each pack.

## Names

Each pack is a tradesperson on `mason`'s crew. A pack's one name covers its folder, plugin, design series and, when it has one, its binary.

| Pack | Discipline | Folder, binary, plugin | Design series |
|---|---|---|---|
| Core | Records, links, re-checks, tasks, parts | `mason` | `docs/` |
| Sparky | Electrical: chains, margins, a board's circuit and KiCad drawing, part swaps, later power systems | `sparky` | [`docs/sparky/`](sparky/01-objective.md) |
| Foreman | Delivery: trackers, the build agents | `packs/foreman/` (in `mason`), `foreman` | [`docs/foreman/`](foreman/01-objective.md) |
| Wright (later) | Mechanical: fits, tolerances, loads | `wright` | none yet |

The build that foreman's agents run has its own design series, [`docs/build/`](build/01-model.md).

**Wright is one pack for all mechanical design.** It covers machine design (gears, shafts, bearings, linkages) and enclosures and structure (chassis, cases, brackets, frames). Both halves share the CAD tools, tolerances and fits, materials, fasteners and datasheet-backed parts. It splits only when their checks diverge enough that a chassis project never touches the gear checks.

## The shape

```mermaid
flowchart LR
  subgraph sp[Sparky]
    chain["<b>Chain</b><br/>margin check"]
  end
  subgraph fm[Foreman]
    tracker["<b>Tracker</b><br/>GitHub + issue cache"]
    agents["<b>Agents</b><br/>draft, plan, build"]
  end
  subgraph core[Core: mason]
    types["<b>Types</b><br/>task, plan, step, part, ..."]
    gr["<b>Graph</b><br/>links, re-check, where"]
    ext["<b>Outside sources</b><br/>drift on tracked work"]
  end
  chain -->|adds a type| types
  chain -->|reads parts| gr
  agents -->|reads and writes records| gr
  tracker -->|observed fingerprints| ext
```

The core holds everything more than one pack uses: the `task` type with its shape (sections and template), `plan` and `step`, `part` and `bom_line`, part intake, and the generic `loremason:reviewer` agent.

## What the core provides

1. **Type packs.** A pack adds types as YAML data. It never reshapes a core type: a pack that wants a different shape adds its own type, such as a `build_plan` linked to the core plan. Sparky adds `chain`. Foreman adds none.
2. **Outside sources.** An artifact names its source (a held file, an issue URL, later a datasheet URL) and holds its acknowledged fingerprint. A provider supplies the observed one. When they differ, links to the artifact show drift. Acknowledging the change updates the artifact, so every record linked to it goes stale through the pins that already exist. A changed datasheet flags the parts that cite it.
3. **Tracked elsewhere.** A record whose content lives outside, such as a promoted task, holds only a pointer and has no progress.
4. **A plugin split.** The core plugin keeps the record skills, part intake and its spot check, and the generic `loremason:reviewer` agent. A pack specializes the reviewer with a *lens*: a checklist the caller hands it. A pack ships its own reviewer only when the job differs, as `foreman:task-reviewer` does.
5. **The record format as a versioned contract.** Every binary that uses records uses the same ones. That matters more than any Go API.

## The structure

**Schemas in, commands out.** `mason` reads and checks every record, so it carries every pack's schema, which costs it almost nothing because schemas are data. Of the packs' commands, it runs only foreman's.

```mermaid
flowchart LR
  subgraph cmd[cmd/]
    mason
    sparky
    foreman
  end
  subgraph sp[packs/sparky/]
    sps[schema: chain]
    spc[margin, circuit, drawing and part swap checks]
  end
  subgraph fm[packs/foreman/]
    fmc[issues, toolsets, build runs, docs]
  end
  core["<b>internal/</b><br/>graph, record<br/>registry, check, ..."]
  g[(graph/)]
  mason -.-> sps
  mason --> fm
  sparky --> sp
  foreman --> fm
  cmd --> core
  sp & fm --> core
  core --> g
```

Dashed: schema only. Foreman's package is compiled into `mason`, for the commands that use records, and into a binary of its own, for those that don't. The binaries live in one Go module and share `internal/` directly, so there's no public API.

- **Import rules, in the golangci-lint config:** core never imports a pack; packs never import each other; `mason` imports a pack's schema, never its code, except foreman's, which it compiles in. The depguard lists in `.golangci.yml` that hold them are written per pack: a new pack adds its own pack-, cmd- and schema- lists, modelled on sparky's, adds its folders to the exclusions of `unlisted-pack` and `cmd-other`, and adds its schema (`packs/<pack>/schema$` and `packs/<pack>/schema/`) to `cmd-mason`'s allow list. Until then `unlisted-pack` refuses its every pack import, its own included.
- **Plugins:** `plugins/core`, `plugins/sparky` (a reviewer lens and the `swap-part` skill), `plugins/foreman`. [Commands and skills](reference/commands-and-skills.md) lists what each holds.
- **Install:** `make install` from a clone.

| Before | After |
|---|---|
| `init`, `new`, `validate`, `sync`, `revise`, `recheck`, `rehash`, `find`, `show`, `dependents`, `stale`, `reopened`, `where`, `session` | `mason` |
| `margin` | `sparky margin` |
| `issue-body`, `hollow`, the issue sync | `mason`, from the foreman package |

Later electrical commands land in `sparky`, so `mason --help` doesn't grow with each pack.

**Issue state in `mason where`.** `where`, `show` and `find` show a promoted task's issue title and state, and `pages` its state, through a provider interface. Foreman's provider is compiled into `mason`, and the core reaches it only through that interface.

## Build order

1. **Fence.** The core's issue words become general ones (tracked, observed, acknowledged), the issue cache goes behind the provider interface, and the import rules land (held today by depguard in `.golangci.yml`). `packs/sparky/margin` is already fenced.
2. **Type packs and the plugin split.** Sparky's `chain` is the first pack type.
3. **The outside-source hook.** The acknowledgement moves onto the artifact (`issue_fp` moves from tasks to issue artifacts), and a held file's drift flags its dependents.
4. **The `sparky` binary.** `margin` moves into it. Done.
5. **The foreman package.** Foreman's commands and tracker code move into `packs/foreman/`, compiled into `mason`. Done.

Foreman's lifecycle work runs alongside: see [its next steps](foreman/01-objective.md#next-steps).
