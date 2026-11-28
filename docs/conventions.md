# Working conventions

A short guide to working in a loremason workspace. It says what to do and when; the rules behind it live in the design, which this page links to rather than repeats: [the model](context-graph/01-model.md) and [the implementation](context-graph/03-implementation.md). The record types, their fields and which edges propagate are in [`schema/types.yaml`](../schema/types.yaml) and the JSON Schemas beside it.

## Records and IDs

Every record is a markdown file in `graph/<type>/`, with a YAML header that tools read and a body that people read. Its ID is a type prefix, an underscore and six random characters, such as `bel_7k3m9q`. IDs need no coordination, so parallel branches never collide.

| Type | Prefix | Type | Prefix |
|---|---|---|---|
| `actor` | `who_` | `initiative` | `ini_` |
| `artifact` | `art_` | `prd` | `prd_` |
| `activity` | `actv_` | `requirement` | `req_` |
| `evidence` | `ev_` | `decision` | `dec_` |
| `belief` | `bel_` | `design_doc` | `dd_` |
| `finding` | `fnd_` | `task` | `task_` |
| `question` | `q_` | `plan` / `step` | `plan_` / `step_` |

- Sub-records add a slash: `bel_7k3m9q/s1` (a support link), `q_3fz8km/o1` (an option).
- A revision adds `@`: `plan_k2x8wd@r2`. A bare ID means the latest revision.
- Create records with `mason new <type>`, which picks the ID. Don't invent IDs by hand.
- Wherever an ID is shown to a person, show its title too.

## Links: bare and pinned

Write links bare: `relies_on: [bel_7k3m9q]`. Never type a revision or fingerprint. `mason sync` turns each new link that propagates into a pinned link, which records the target's revision and fingerprint at that moment. A pinned link is stale when its target's fingerprint no longer matches. Links that don't propagate (`part_of` an initiative, `mentions`, `answers`) stay bare. A citation is not a dependency: use `mentions` to refer to a record without ever raising a re-check.

A commitment names only its load-bearing beliefs, the ones that would change it if they fell. Name them when you write the commitment.

## Revising a record

A revision can be edited freely until it is sealed, which happens when something relies on it through a pinned link that propagates, or when its status says it is in force (see the sealing table in the implementation part, section 5). Until then, edit and run `mason sync`.

Once sealed, a change of substance (a claim, a criterion, wording that changes meaning) needs a new revision, and the revision comes first:

1. `mason revise <id> --breaking` or `mason revise <id> --non-breaking`. It needs one flag.
2. Edit the record.
3. `mason sync`.

- **Breaking:** what was built on it needs a re-check. Removing or narrowing something is breaking. When unsure, choose breaking.
- **Non-breaking:** links to it are re-pinned quietly by `mason sync`. Adding something is usually non-breaking.
- Status changes, new support links and formatting are not substance. Edit them in place; no revision.
- If `validate` says a sealed record changed without a revision, undo the edit, run `mason revise`, then make the edit again.

## Syncing

Run `mason sync` after writing or editing records. It writes missing revisions and fingerprints, pins new links, re-pins across non-breaking revisions and regenerates the initiative pages. The pages under `initiatives/` are generated; never edit them by hand. `mason sync --dry-run` shows what it would do.

Run `mason validate` before committing. It only reads, and exits 1 on any error.

## Re-checking stale work

`mason stale` lists the links that need a re-check, grouped by the record that changed. Re-check one step at a time, starting at the record directly built on what changed. There are two outcomes:

- **Still holds:** write evidence saying why, and move the pin to the target's current revision with `via` naming that evidence. The record gets no new revision, so nothing below it is touched.
- **Needs to change:** revise the record (`mason revise`), edit it, and sync. What was built on it is now stale, one step further down.

Record "still holds" only after reading the record against the change. If it is a judgement call, treat it as needing to change.

## Who decides

- **Only the person who decides accepts a decision or answers a question.** An agent records its proposal with status `proposed`, lays out the options, and waits. A decision moves to `accepted` only when that person chooses it, and a question is settled only by their accepted decision.
- Settle late: use `leaning` for a tentative yes, and accept once the design is cohesive.
- **Findings never decide.** A finding is prose that informs a decision or a belief. It has no edges that commit anyone to anything. If something in a finding should be relied on, draw it out as a belief backed by evidence.
- Evidence never changes once written. A correction is new evidence.

## Commands

Run `go run ./cmd/mason --help` (or `mason --help` once installed) for the full list, and `mason <command> --help` for a command's arguments. In short:

| Command | Use it to |
|---|---|
| `new` | create a record with a fresh ID |
| `revise` | open a new revision before changing a sealed record's meaning |
| `sync` | pin links, record fingerprints, regenerate pages |
| `validate` | check every record |
| `find`, `show` | look a record up by words or ID |
| `dependents` | see what is built on a record |
| `stale`, `reopened` | see what needs a re-check |
| `where` | see where an initiative stands |

The workspace is the nearest folder, here or above, with a `.loremason/` folder; set `LOREMASON_WORKSPACE` to use another. Set `LOREMASON_SESSION` and `LOREMASON_INITIATIVE` so that `mason new` attaches the findings and evidence it writes to the session (see the implementation part, section 6).
