# Foreman (delivery design), part 3: the seams

## Why this exists

The task side of loremason grew inside the core, and parts of it now reach into the graph's own code. This part says where the line falls, what crosses it today, and what delivery needs from the core.

## Where the line falls

```mermaid
flowchart LR
  subgraph fm[Foreman]
    agents["<b>Agents</b><br/>draft, plan, build"]
    tracker["<b>Tracker</b><br/>GitHub + issue cache"]
  end
  subgraph core[Core: loremason]
    gr["<b>Graph</b><br/>tasks and their shape<br/>plans, links, re-check"]
    ext["<b>Outside sources</b><br/>drift on tracked work"]
  end
  agents -->|reads and writes records| gr
  tracker -->|observed fingerprints| ext
```

- **Core:** the `task`, `plan` and `step` types and their links, because re-checks run through them, and `blocked_by` and `mason where` need them. The task's shape, its sections and template, stays with it. Also two general ideas that are tangled with issues today: a record whose content is *tracked elsewhere*, and an *outside source* whose content the graph remembers and checks for drift.
- **Delivery:**
  - the tracker and its cache, and the promotion commands;
  - the agents and skills that draft, group, plan and build.
- **The task's shape stays core.** It's an opinion, but splitting it from the type would need packs that reshape core types, and packs only add them.

## What crosses the line today

The tracker packages already know nothing of the graph (`packs/foreman/tracker`'s own doc says so). The leaks run the other way: the core knows about issues.

```mermaid
flowchart LR
  subgraph core[Core packages]
    g[graph.Node<br/>Promoted, TrackedURL, Observe,<br/>Drifted concern]
    p[pinning<br/>Hollow, Acknowledge]
    i[index]
    cmd[where, show, find, recheck]
  end
  ic[issuecache]
  is[issues]
  i -->|imports, hashes content| ic
  cmd -->|imports| is
  cmd -->|imports| ic
  ic -->|calls Observe| g
  p -.->|requires artifact kind issue| g
```

- **In the graph:** `Promoted`, `TrackedURL`, `Acknowledged`, `Observed` and `Observe` on nodes, and the promoted-task cases in `Progress` and `Unfinished` (`internal/graph/graph.go`, around line 630). They're general mechanics with issue names, but `Observe` exists only so the cache can push fingerprints in.
- **In the index:** `internal/index` imports `issuecache` and folds the cache's content hash into its own.
- **In pinning:** `Hollow` refuses any artifact that isn't `kind: issue`, and the `Recheck` plan writes the observed issue fingerprint back.
- **Already general:** `tracked_by` and `tracked_fp` are declarations in `types.yaml`, not code about tasks. The mechanism is mostly there; the names and the imports aren't.

## Outside sources: one idea, two uses

Held files and promoted issues do the same thing in different words. Both live on the `artifact` type. Today:

| | Held file | Promoted issue |
|---|---|---|
| Source | a file path | an issue URL |
| Acknowledged | `sha256` on the artifact | `issue_fp` on the task |
| Observed | read on every `validate` | read from the cache, fetched when it expires |
| Drift shows as | a `validate` warning | a `drifted` concern on links to the task |
| Acknowledge with | `mason rehash` | `mason recheck` |

The core's outside-source hook makes them one mechanism. The artifact names its source and holds the acknowledged fingerprint for both, so `issue_fp` moves from the task to the issue artifact. A provider supplies what the source is now: local files from the core, issues from foreman, and later a datasheet URL from sparky. Acknowledging a change updates the artifact, so every record linked to it goes stale through the existing pins. That also gives held files the dependents flag they lack today.

## How foreman splits out

1. **Fence.** The core's issue words become general ones (tracked, observed, acknowledged). The index and the commands read observed fingerprints through the provider interface, not the `issuecache` package. A test stops core packages importing foreman's.
2. **Pack.** Foreman's commands, skills and agents become a pack. It adds no types.
3. **Package.** `issue-body`, `hollow` and the issue sync move into the foreman package, compiled into `mason`. Users still run them as `mason` commands.

Swapping trackers already fits the `Tracker` interface, so the hard part is getting issue knowledge out of the graph. See [the build order](../packs.md#build-order).

## What delivery needs from the core

[The core and its packs](../packs.md#what-the-core-provides) provides all of these.

1. **No new types.** The task's shape stays core.
2. **A general outside-source hook:**
   - an artifact names its source and holds the acknowledged fingerprint, outside its meaning;
   - a provider supplies the observed one;
   - the core reports drift on links to it and lets a re-check acknowledge it.
   - Foreman's issue cache is one provider.
3. **"Tracked elsewhere" as a core record state:** no body beyond a pointer, no progress, never unfinished, and listed in its own `where` section. Today's `Promoted`, renamed.
4. **A provider seam that `where`, `show` and `find` can call,** so a tracked record shows its outside title, state and content without the core importing a tracker. Compiled into `mason`.
5. **A plugin split:** the core keeps the record skills and the generic `loremason:reviewer` agent, which foreman gives a lens for checking acceptance criteria. Foreman takes the agents `foreman:task-drafter`, `foreman:task-reviewer`, `foreman:planner` and `foreman:implementer`, and the grouping skill, `foreman:group-findings`.
6. **The record format as the contract,** versioned. Foreman's code that writes hollow records must agree with the core on those fields.

## Next step

See [the build order](../packs.md#build-order).
