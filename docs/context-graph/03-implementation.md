# Context graph design, part 3: the implementation

## Why this exists

Part 1 defined the model: small, typed, linked records that separate what we believe and why from what we chose to do, and that know what to reopen when a belief turns out wrong. Part 2 compared it with how others solve the same problems. This part turns the model into something a tool can store, check and query.

Its value:

- **Records stay plain files.** They can be read in an editor, reviewed in a pull request and merged like code. The tool can be thrown away and the knowledge stays.
- **Mistakes are caught when they're written.** A misspelt field or edge is an error with a suggested fix, so a dependency can't silently go missing.
- **Staleness is a query, not a chore.** Every link remembers what it was built against. Asking "what needs a re-check?" is one lookup, and the answer is the same every time the index is rebuilt.
- **Drafting stays cheap.** A record can change freely until something is built on it. Only then do its changes start to matter.
- **There's a path from today's folders.** Each kind of record in today's initiative folders has a place to go, and initiatives can move one at a time.

**How to read this.** Section 1 shows the layout of a workspace. Sections 2–3 cover what a record file looks like and how its fields are checked. Sections 4–5 cover links, pins, revisions and fingerprints, which are the heart of this part. Section 6 is the index and its queries, and section 7 the generated pages. Section 8 covers moving today's initiatives over, and section 9 traces one change end to end. Section 10 lists what can safely come later. Commands are written as `mason <command>`.

## 1. The layout

```
workspace/
├── .loremason/
│   ├── config.yaml        # the workspace's settings: the loremason version, allowed files, review command
│   ├── .gitignore         # ignores index.db, lock, cache/, build-stats.jsonl and runs/
│   ├── index.db           # the SQLite index, rebuilt from graph/
│   └── lock               # the write lock, held by commands that write
├── graph/
│   ├── belief/
│   │   └── bel_7k3m9q.md
│   ├── evidence/
│   │   └── ev_p4n2xa.md
│   ├── bom-line/
│   │   └── bom_c5r1tw.md
│   └── …                  # one folder per record type
└── initiatives/
    └── search-redesign/
        └── README.md      # generated, never edited by hand
```

- **`.loremason/` marks the workspace.** Tools find the workspace by walking up from the current folder until they see it, the way git finds `.git`. An environment variable can point at a workspace explicitly. The same folder holds the pinned version and the index, so one marker does three jobs.
- **`graph/` holds every record**, one file each, in one folder per record type. The folder name is the type in kebab-case: `bom_line` records live in `bom-line/`. The graph is shared by the whole workspace. Records aren't filed under an initiative, because knowledge outlives the effort that formed it (part 1, section 3.4).
- **Filenames are the ID only.** A filename built from the title would go stale whenever a revision changed the wording.
- **`initiatives/` holds generated pages**, so browsing an initiative on GitHub still starts at `initiatives/<name>/README.md` (section 7).
- **`index.db` is never committed.** The files are the truth, and any tool can rebuild the index from them.

### IDs

An ID is a short type prefix, an underscore, and six random characters. The characters come from a 32-letter alphabet of digits and lowercase letters, without `i`, `l`, `o` and `u` so that IDs can't be misread. That gives about a billion IDs per type, generated without coordination.

| Type | Prefix | Type | Prefix |
|---|---|---|---|
| `actor` | `who_` | `initiative` | `ini_` |
| `artifact` | `art_` | `prd` | `prd_` |
| `activity` | `actv_` | `requirement` | `req_` |
| `evidence` | `ev_` | `decision` | `dec_` |
| `belief` | `bel_` | `task` | `task_` |
| `finding` | `fnd_` | `plan` / `step` | `plan_` / `step_` |
| `question` | `q_` | `bom_line` | `bom_` |
| `part` | `part_` | `chain` (sparky pack) | `chain_` |
| `idea` | `idea_` | | |

Sub-records add a slash and a local part: `bel_7k3m9q/s1` is a support link and `q_3fz8km/o1` an option. A revision adds `@`, as in `plan_k2x8wd@r2`.

Steps are records of their own rather than sub-records of their plan. That's what lets a step keep its ID across plan revisions and be re-pinned or revised on its own (part 1, section 5).

## 2. Anatomy of a record

Every record is a markdown file that opens with a YAML header (between `---` lines). **The header holds everything a tool reads; the body holds what a person reads.** Tools never parse the body. They only fingerprint it (section 5). When a tool updates a header, it rewrites only the fields it owns (link lists and `revisions`) and leaves every other line exactly as written, comments and spacing included.

A belief:

```markdown
---
id: bel_7k3m9q
title: validate doesn't handle non-UTF-8 input
claim: validate doesn't handle non-UTF-8 input
status: held
asserted_by: agent
support:
  - {id: s1, evidence: ev_p4n2xa, direction: supports}
  - {id: s2, evidence: ev_h8c1rt, direction: supports}
created: 2026-11-22
---

Both failures are on files that aren't UTF-8 (one Latin-1, one
UTF-16), and both fail at the same read call.
```

A task, with a link pinned to that belief:

```markdown
---
id: task_9w4hzd
title: Report unreadable files clearly
status: accepted
part_of: ini_2m8vqe
implements:
  - {to: req_5txk3a, rev: 1, fp: "fp1:7d0e2a91c4b3"}
relies_on:
  - {to: bel_7k3m9q, rev: 1, fp: "fp1:3a9c0e1b77d2"}
created: 2026-11-22
---

## Intent
validate names any file it can't read and the encoding it expected,
then carries on with the rest.

## Value
…

## Scope
…

## Acceptance criteria
…
```

Fields every record has:

| Field | Meaning |
|---|---|
| `id` | Must match the filename. The type comes from the prefix, so there's no `type` field. |
| `title` | One line a person sees wherever the ID appears. |
| `created` | Date written. When it last changed comes from git. |
| `aliases` | Optional. Other names that resolve to this record, such as an ID from before migration (section 8). |
| `revisions` | On revisable types only (section 5). |
| `extra` | Optional. A free-form area for anything the schema doesn't know yet (section 3). |

Type-specific fields follow the model in part 1. Edges are fields named after the edge, such as `relies_on` or `part_of`, on the record that makes the claim. Sub-records, such as a belief's `support` list or a question's `options`, are lists inside their parent's header, each entry with its own short `id`.

Some types put their main content in the body:

| Type | What the body holds |
|---|---|
| `evidence` | The verbatim quote or observation. Never edited. |
| `finding`, `idea`, `prd` | The document itself. |
| `task` | Intent, value, scope and Gherkin acceptance criteria. |
| `plan`, `step` | A task's change contract (once called its code model), and each step's exact instructions. |
| `belief`, `decision`, `question` | Optional reasoning. The claim, choice and wording are header fields. |
| `initiative` | Purpose and goals. |
| `part` | The datasheet facts: ratings with pages, package and pinout, errata, what wasn't read. |
| `chain` (sparky pack) | What the chain is for and anything the elements can't say: what is left out, and why the full-load current is what it is. |
| `bom_line` | This design's own numbers for the line (drops, margins, currents), and what a candidate's one-line reason can't hold. |

## 3. Schemas

Each record type has a schema, written in JSON Schema (a widely used standard for describing the shape of JSON and YAML data). Alongside the schemas, a small **type registry** (`types.yaml`) records what JSON Schema can't express:

```yaml
belief:
  prefix: bel
  layer: knowing
  revisable: true
  revisions_inline: true      # keep old wording in the file (section 5)
  meaning: [claim]            # fields that are fingerprinted
  identity: [claim]           # fields that suggest a duplicate
  edges:
    answers: {to: [question], propagates: false}
task:
  prefix: task
  layer: committing
  revisable: true
  revisions_inline: false
  meaning: [title, body]
  edges:
    part_of:      {to: [initiative], propagates: false}
    implements:   {to: [requirement], propagates: true, pinned: true}
    relies_on:    {to: [belief], propagates: true, pinned: true}
```

- **Meaning fields** are the ones a fingerprint covers (section 5).
- **`document: true`** marks a type as a document: prose we wrote, quotable as evidence. It's set on `finding`, `idea`, `prd` and `plan`. A document type must have the shape: revisable (`revisions_inline: false`, so old text stays in git), with `title` and `body` among its meaning fields, `generated_by` (to `activity`) and `attributed_to` (to `actor`) edges, and both as fields in its schema. The registry checks this when it loads, so the next document type needs one line, and a type with the wrong shape is refused. It's the same idea as `commitment`: a shared shape, never stored as a type. An edge's `to` may name `document` beside types and `any`, meaning every document type. Evidence's `from` is `{to: [actor, artifact, document], propagates: false, pinned: true}`.
- **`formerly`** names the folder and ID prefixes a type's records had under a name it no longer has, as `formerly: {folder: memo, prefixes: [mm]}`; no shipped type declares it. An ID under a former prefix names the type as its own prefix does, so records keep their IDs and no link or pin changes. A record still in the former folder loads as the type's; `validate` warns, and the first `mason sync` moves it to the type's own folder, with the files named after it (a review thread `<id>.md.comments.json`), refusing, with nothing written, when a file is already where any of them goes. A record that is a symlink moves as a link to the same file. The former folder isn't a type's folder, so `mason new` with the former name is refused as no type. The registry refuses a former folder or prefix that any type has, own or former, core or pack.
- **Identity fields** let `validate` warn that a new record looks like an existing one and suggest using that instead. This mainly helps sources: two `artifact` records with the same URL are probably the same thing, and two `activity` records with the same `session` (section 6) are the same session.
- **`propagates`** says whether a change in the target means this record needs a re-check. Part 1, section 3.2 lists those edges. Writing it down per edge type is how the "per-edge propagation" in part 1, section 8 starts.
- **Statuses with a meaning** are data too, each list checked against the type's schema:
  - `fallen` lists a type's statuses that mean the record no longer holds;
  - `closed` lists the statuses that mean a record is no longer in force, for any type (for a belief, `withdrawn`; section 6);
  - `sealed` lists the statuses at which the record's current revision is sealed (section 5): for a decision, `accepted`, `rejected`, `deprecated` and `superseded`. A question has no status, so for it the key is "settled"; for a step, which has no status of its own, it is its plan's status, and for a requirement its PRD's. `status_from` says where a record whose own status is empty or in force takes its status from: an `edge` (a step's or a requirement's `part_of`), the target types `to` that hold it (a requirement's PRD), the status read `otherwise`, with no such target (a requirement with no PRD is proposed), and what changing the record `reopens` (an accepted PRD goes back to proposed when `mason new` or `mason revise` changes one of its requirements, with a trail naming it and no PRD revision). The same rule locks the holder: at one of those statuses, `mason revise` on it or on a record that takes its status from it, and `mason new` of such a record, refuse without `--reopen`, and revising the holder itself reopens it too. A closed or fallen own status stands. The record's in-force state and `sealed` key follow the status it reads; `mason sync` removes a stored in-force status from a record that takes its status from another, and validate warns about one until then, and errors on a record with two such targets;
  - on an edge, `target_status` lists the statuses the target should be in (`supersedes` to `superseded`). It applies only when the source is in force and sealed by its status (for a decision, `accepted`), so a draft that isn't yet in force isn't warned about;
  - on an `answers` edge, `settles` lists the source's statuses in which it settles the question (a decision at `accepted`, a belief at `held`), and `pending` lists those in which it is an answer still waiting (a decision at `proposed` or `leaning`).
  - `outdated_links` on a type names an edge, a target type and statuses: a record in force whose links by the edge to that type all lead to one of the statuses has drifted, and `validate` warns. `requirement` and `task` set `{edge: mentions, to: decision, status: [superseded]}`. Rejected and deprecated decisions don't count, and one mention of a decision in another status keeps the record quiet.
  - `list` on a type declares the list of member records `mason sync` writes into its body: `{type, edge, field, heading}`. `prd` sets `{type: requirement, edge: part_of, field: statement, heading: Requirements}`. The list sits between `<!-- mason: list of requirement records; edit those, then run mason sync -->` and `<!-- mason: end of list -->`, one line `- <id>: <statement>` per requirement in force that is `part_of` the PRD, in ID order, or `_No requirements yet._`. A requirement filed on the initiative isn't listed. A PRD in force with no markers gets `## Requirements` and the list at the end of its body, or in place of a `## Requirements` section kept by hand; when that section belongs to a sealed revision, sync leaves it and warns to run `mason revise --non-breaking` first. The list and its heading are outside the fingerprint (section 5), so writing it opens no revision and moves no pin. `validate` errors on a PRD in force whose list is missing or out of date, and `mason sync` repairs it. Sync leaves the list, and `validate` reports why, where writing it would change a sealed revision, where one marker has lost the other, and where the body ends inside fenced code; while a requirement's file can't be read, both leave the list alone. `mason new prd` writes the empty list;
  - `requires_link` on a type names an edge and a type: a record should have a link by the edge once a record it is `part_of` has a member of that type in force. `task` sets `{edge: implements, scope_has: prd}`. `validate` warns about a task in force, not done, with no `implements` link that counts, in an initiative with a proposed or accepted PRD. A link counts when it leads to a requirement in force under a PRD in force; a task whose links lead only elsewhere (a superseded requirement, one filed only on the initiative) warns too. `mason where` reads the same rule at the tasks stage. A promoted task counts as done when the cached copy of its issue is closed; validate never asks the tracker.
  - `taken_in_by` on a type names a record type and that type's edge to it: `{type, edge}`. A record of `type` in force that links to a record of the declaring type by `edge` takes it in, and a record in force that none takes in is loose. `idea` sets `{type: prd, edge: draws_on}`, so an open idea is taken in while a PRD in force, in any initiative, draws on it, and is loose otherwise; a dropped idea is out of force. `mason where` lists the initiative's loose ideas. Loading refuses a `type` that isn't a record type, an `edge` that type lacks or that can't lead to the declaring type, and a second type declaring it.
  - `code_model` on a type names a record type and that type's edge to it: `{type, edge}`. A record of `type` that links to a record of the declaring type by `edge`, in any status, is its code model. `task` sets `{type: plan, edge: derived_from}`. `mason gate` reads it (section 6). Loading refuses a `type` that isn't a record type, or an `edge` that type lacks or that can't lead to the declaring type.
- **`spec`**, a top-level key that only the core's `types.yaml` holds, names the types `mason where` reads an initiative's stage from (`spec: {work: task}`); the `types.yaml` header says what each part means.
- **`sections`** lists the level-2 headings a type's body must have: for `task`, Intent, Value, Scope and Acceptance criteria. `validate` reports an error at the body's first line for each one missing from a record in force whose `progress` isn't `done`, so closed and finished records aren't checked, and neither is a promoted task (see `promoted`). A heading counts even with nothing under it, so a fresh `mason new task` passes, and a `#` line inside a fenced code block or an HTML comment isn't a heading. Headings are matched by name without case or surrounding space, in one place, so every rule that reads a section by name agrees. The type's `body` template writes every listed heading, and a test keeps the two in agreement. On a record of any type, `validate` warns about a heading whose name repeats an earlier one's at the same level, since a rule that reads a section by name sees only the first; the warning says to run `mason revise` first on a sealed record, and to leave a fixed record or replace it.
- **`ready_sections`** and **`optional_sections`** name sections of a type's body. `ready_sections` (for `task`, Intent and Acceptance criteria) must each be one of `sections` and must hold written text before the record's content can leave the graph, which `issue-body` checks. `optional_sections` (for `task`, Notes) are the ones the template says to delete when empty, which `issue-body` leaves out while they hold only the template. Names are matched without case; a name can't repeat within a list or be in both.
- **`progress`**, **`tracked_by`**, **`ack_field`**, **`ack_via_field`**, **`old_ack_field`**, **`drop_field`** and **`session_attached`** say where a type keeps behaviour that tools would otherwise name by type. `progress` is `{field, done}`: the header field holding how far the work has got (it must be a schema field that lists its values) and the values meaning it is finished (at least one, each one the schema allows, none twice); `task` has `field: progress, done: [done]`. `tracked_by` names an edge of the type: a record with a link by it has its content and state elsewhere (`task`: `tracked_in`). `ack_field` names a header field holding the fingerprint of the content tracked at the record's url, as last acknowledged (`artifact`: `acked_fp`, for an issue's title and body). `ack_via_field` names the field holding the evidence for the current acknowledgement (`artifact`: `acked_via`); `rehash -m` writes it with the fingerprint. `old_ack_field` names where older workspaces kept the acknowledgement, on the tracked record (`task`: `issue_fp`); it needs `tracked_by`, and every type that edge leads to declares an `ack_field`. Only `sync`'s one-time move and `validate` read it. All three are outside the record's meaning, so writing them opens no revision; loading refuses one the schema has no field for, or that is a meaning field. `watches: true` on an edge makes a link record its target's acknowledgement (`acked`) and need a re-check when that moves; the target type holds a file (`held_file`) or declares `ack_field` (`part`'s `datasheets`). `drop_field` names the header field whose presence means the record was given up on (`question`: `dropped`), and must be a schema field. `session_attached: true` (`finding`, `idea`, `evidence`, `task`) means `mason new` attaches the record to the session's activity; loading refuses one with no `generated_by` edge to `activity` taking one link. All are optional, and loading refuses a name the schema or edges don't have.
- **`promoted`** checks a promoted task, one with a `tracked_in` link. It reports a body of more than one non-blank line, a `progress` field, and a `tracked_in` target that is an artifact but not of kind `issue`. A missing or non-artifact target is left to the link checks. These are Content errors, not errors that break the file, because the fix is an edit to a record that may be sealed, so `revise` and `sync` must still work on it.
- **`status_field`** names the header field that holds a type's (or a sub-record kind's entry) status when it isn't `status` (a part's `lifecycle`). It must be an enum in the schema, and the schema must not also have a `status` field. Everything that reads a status (closed, fallen, sealed, an edge's status lists) reads it through `Node.Status()`.
- **`at_most_one`**, on a sub-record kind, lists entry statuses that, counted together, at most one entry of a record may have: at most one entry has any of them (a bill-of-materials line's `selected` candidate). Only a sub-record kind can declare it. `validate` warns on a second, naming the list, the count and the entries, and counts only entries with an id.
- **`warn_other_types`**, on an edge, makes a link to a type outside `to` a warning rather than an error (a candidate's `part` link).
- **`where`** is a heading. `mason where` lists an initiative's records of that type in force under it, each with its status, when it has any; sections come in type-name order. No two types share a heading, and none is one of `mason where`'s own (stage, loose ideas, in progress, next up, blocked, promoted, open questions, needs a re-check, notes).
- **`shown`** lists fields `mason show` prints as a name and a value, in this order: header fields on a type, entry fields on a sub-record kind. Each must be a single value in the schema, not a link or a list of sub-records, and not `id`, `title` or the status field, which `show` prints already.
- **`held_file`** names the fields of a type that say which file the workspace holds; artifact: `{path, sha256}`. A path is either relative to the workspace root or `<product>:<path>`, a file in a product's checkout; the product id (`graph.ProductID`) is what comes before the first colon when it has the id's form, so a workspace path can't have a colon before its first `/`. A URL (`https://…`) or a drive-letter path (`C:/…`) is read as a workspace path, and is an error. A held `path` that isn't a clean path from its root (the workspace's or the product's) is an error: absolute, containing a backslash, a `..` segment, a `.` segment, an empty segment (a doubled or trailing `/`), or spaces around it. A path of only spaces, tabs or line breaks (the characters the schema's `line` rule counts as space) holds nothing, and the schema reports it; a path of any other whitespace, such as a no-break space, is held and reported as having spaces around it. The same `sha256` on two records in the same place (the workspace, or one product) is a warning, since one file is probably held twice; the same file in two products isn't reported.

The disk pass is separate. Only `mason validate` runs it (`check.HeldFilesOnDisk`), reading each held file through `os.Root` so a path can't leave the workspace or its product's checkout. The checkouts come from `products` in `.loremason/config.yaml`, resolved from the workspace's main checkout (`vcs.MainCheckout`) so a worktree finds the same folders. The pass reads files through `check.Disk`, which `mason rehash` also uses, so the two report a file's trouble in the same words. It warns when a held file is missing, can't be read inside its root, names a product the workspace doesn't configure, is in a checkout that can't be opened (never reported as unchanged), has no `sha256`, or has changed since the checksum was written. A changed file's warning names the records that cite it, so they can be re-read, leaving out evidence and other fixed records, which are never re-read.

**Where work stands is separate from how settled it is.** A task's `status` says how settled the commitment is. Its `progress` says where the work is: `todo` (the default, so a task without the field is `todo`), `in_progress`, `blocked` or `done`. A task names what it waits on in `blocked_by`, a list of links to any record. For a task in force whose progress is `todo` or `blocked`, `mason where` reads them: a link is satisfied when its target is in force and its type's progress is done (today, only a task has progress), or when its target is a promoted task whose issue is closed. A promoted blocker counts once its issue is closed, from a cached copy too; one in another initiative is judged on what is held and never fetched, even with `--refresh`. The task is blocked while any link is unsatisfied, and next up once all are. The link stays as history, the record is never edited, and other views show the recorded progress. A question has no status: it is open until an answer settles it, or until it is marked `dropped:` with the reason. Answering a question never edits it. Neither progress nor dropping is part of a record's meaning, so neither makes a link stale.

**Strict fields, plus a free-form area.** A field the schema doesn't list is an error, and `validate` suggests the closest known one ("unknown field `relies_om`; did you mean `relies_on`?"). Edge names follow the same rule. Anything can go under `extra:` without being checked:

```yaml
extra:
  confidence: 0.7               # an experiment; not part of the schema yet
  inspired_by: [fnd_a1b2c3]     # an experimental edge: indexed, never propagates
```

A field that proves useful is promoted into the schema later. That's an addition, so records already written stay valid. Edges under `extra:` show up in queries but never carry staleness or invalidation, which keeps propagation predictable.

Why strict: a warning lets a typo such as `relies_om` silently drop a dependency, and then invalidation never reaches that record. Warnings that are usually harmless also teach people to ignore them. The free-form area keeps experiments possible without forking the schemas. Kubernetes works the same way, with strict fields beside free-form labels and annotations.

## 4. Links and pins

A link appears in one of two forms:

| Form | Written as | Used for |
|---|---|---|
| **Bare** | `relies_on: [bel_7k3m9q]` | What a person or agent writes. Also every link that doesn't propagate (`part_of` an initiative, `mentions`, `answers`). |
| **Pinned** | `{to: bel_7k3m9q, rev: 1, fp: "fp1:3a9c0e1b77d2"}` | What a link that propagates becomes, and evidence `from` a document. It records the target's revision and fingerprint at the moment the link was made or last checked. |

**People never type fingerprints.** They write bare links, and `mason sync` pins each new link that propagates, and each new evidence `from` a document, to its target's current state. A bare link that propagates is valid but not yet watched, so it can never be stale. `mason sync` runs as part of the skills that write records, so in practice links are pinned within the same change.

A pinned link can carry one more field: `via: ev_…`. It names the evidence recording the last re-check that concluded "still holds" (section 5), so the reason for a re-pin is one click away.

Some edges never propagate. `part_of` to an initiative, `involves`, `answers`, `draws_on` and `mentions` are always bare. Evidence `from` a document (a finding, idea, PRD or plan) is pinned, so the quote can be traced to the revision it was taken from, but it doesn't propagate and it doesn't seal that revision (section 5): revising a document doesn't make its old quotes wrong.

## 5. Revisions, fingerprints and re-checks

### Revisions in the file

A revisable record (beliefs, questions, findings, steps and every commitment) keeps a `revisions` list in its header. The last entry is the current revision:

```yaml
revisions:
  - rev: 1
    date: 2026-11-22
    fp: "fp1:3a9c0e1b77d2"
    claim: validate doesn't handle non-UTF-8 input    # old wording, kept inline
  - rev: 2
    date: 2026-11-29
    fp: "fp1:91bd04e6c2a8"
    change: breaking
```

- **`change`** says whether the revision is `breaking` or `non_breaking` compared with the one before. If it's left out, the revision counts as breaking. Removing or narrowing something is breaking; adding something isn't.
- **Old text is kept inline for short records** (beliefs, questions, requirements, steps), so a reference to `@r1` can be read without git.
- **For long documents, the old text stays in git.** That covers findings, ideas, PRDs, tasks, plans and decisions. Their entries hold a `commit` instead of the old text, so a file doesn't fill up with old drafts. Staleness never needs the old text, only the fingerprints, which are always in the file.
- **A record with no `revisions` list is at revision 1.** That's how a new record starts, so `@r1` can be named straight away. `mason sync` writes the entry, with its date and fingerprint, once the file is written (a file that is still the bare template `mason new` wrote is left alone).

### Drafting stays cheap: a revision is sealed when something relies on it

A revision can be edited freely until it is sealed. `mason sync` keeps its recorded fingerprint up to date, and no new revision is made. Two things seal a record's current revision:

| Type | What seals it |
|---|---|
| belief, finding, PRD, requirement, task, plan | The first propagating pin on it (a link that propagates and names this revision) |
| decision | A propagating pin, or its status reaching `accepted` (and after: `rejected`, `deprecated`, `superseded`) |
| question | A propagating pin, or being settled |
| step | A propagating pin, or its plan's status reaching `accepted` |
| idea | Nothing: no link that propagates points at an idea, and a PRD's `draws_on` doesn't propagate, so an idea stays free to edit |
| requirement | A propagating pin, or its PRD's status reaching `accepted`; its own once rejected, deprecated or superseded |

A status seals a revision only once `mason sync` has recorded its fingerprint, so a revision `mason revise` has just opened can still be edited until the next sync. Until then `validate` warns that the status will seal it once it is written down.

Which statuses seal is data, the `sealed` key in `types.yaml`. The status rule makes "in force" mean "unchangeable in place": settling a decision is a visible act, and after it a change of meaning is a new revision. Once a revision is sealed, a change of substance needs a new revision. **The revision comes first, then the edit:**

1. `mason revise <id> --breaking` (or `--non-breaking`) keeps the current wording inline, or for long records the commit that holds it, and opens the next revision. It needs one of the two flags, so an agent never meets a prompt.
2. Edit the record.
3. `mason sync` records the new revision's fingerprint, since nothing seals it yet.

Doing it in that order means the old wording is always still in the file when it's kept, with no need for git. If someone changes a sealed record's substance without a revision, `validate` fails and says to undo the change, run `mason revise`, then make it again. `revise` refuses to run in that state, so the changed wording can't be kept by mistake as the old one.

**Quotes pin but don't seal.** The one pinned link that doesn't propagate is evidence `from` a document. Its pin records the revision and fingerprint at the moment of quoting. It doesn't force a revision, but it lets you make one: sealed means you must revise, quoted means you may.

- It doesn't seal the revision, so the document stays free to edit. `mason sync` keeps refreshing the unsealed revision's fingerprint as before.
- It's never stale, and `sync` never moves it forward.
- `validate` warns when the quote's recorded fingerprint no longer matches the quoted revision's text, since the document was edited after the quote was taken. The warning says to run `mason revise <id>` before editing (undo the change first), so the quoted revision is kept. Doing so keeps that revision's wording and fingerprint, the quote keeps naming it, and the warning clears. If the quoted revision is already past, the warning says to restore the text or write new evidence.
- The quote stays traceable. The evidence holds the verbatim text, and the pin's revision plus git history (the document as it was when the evidence was written) show where it came from.

The seal exists so that a change reaches the work built on it. A quote doesn't need that, because it doesn't propagate and already holds its text. Findings keep evolving after someone quotes them, so sealing on a quote would get in the way of ideation.

This is what keeps the structure out of the way while ideas are forming. A PRD, finding or plan can go through many drafts in a day. Revisions only start once other work is built on it through a link that propagates, or its status says it is in force.

Status changes and new support links are never substance. For tasks, decisions, plans and initiatives, status is set with `mason status`, in place with no revision, and git keeps their history. Other edits are made in place too. (A status change can still seal, as the table shows.) One flip isn't caught: setting an accepted decision back to `proposed`, editing it, and accepting it again. Git history shows it.

### Fingerprints

A fingerprint is a short code computed from a record's meaning fields. If the fingerprint is unchanged, the meaning is unchanged. Formatting edits leave it alone, so they never raise staleness.

```
fp1:3a9c0e1b77d2
└┬┘ └─────┬────┘
 │        └ first 12 hex characters of a SHA-256 hash of the canonical form
 └ the method's version
```

The **canonical form** is fixed precisely, because any drift would look like every record changing:

1. Take the record's meaning fields from the registry. `body` stands for the body, less the list `mason sync` writes into it (a PRD's requirements, `list` in the registry): the marker comments, what is between them, and the list's heading when it is the first line above the start marker that isn't blank.
2. Write the fields as compact JSON with sorted keys, in UTF-8. Characters are written as themselves, except what JSON itself requires to be escaped (quotes, backslashes, control characters) and the line and paragraph separators U+2028 and U+2029, written as `\u2028` and `\u2029`. `<`, `>` and `&` are written as themselves.
3. Normalise the body: Windows line endings (`\r\n`) become Unix ones, trailing spaces and tabs are removed from each line, runs of blank lines become one, and blank lines at the start and end are dropped. A line holding only spaces counts as blank. A lone `\r` is left as it is.
4. Write IDs inside fields bare, without `@rN`.
5. Hash the result with SHA-256 and keep the first 12 hex characters.

The `fp1:` prefix names the method. If the method changes, say to stop counting markdown formatting as change, it becomes `fp2:`, and tools compare like with like. They never read a method change as every record changing.

### Re-checks

When a pinned link no longer matches its target, the record holding it is stale. An agent re-checks it and ends in one of two ways:

| Outcome | What changes on disk |
|---|---|
| **Still holds** | The pin is updated to the target's current revision and fingerprint, with `via` pointing at a new evidence record that says why (`about` the record, `generated_by` the agent's session). The record itself gets no new revision, so nothing below it is touched. That's early cutoff. |
| **Needs to change** | The record gets a new revision through `mason revise` and is edited. Revising doesn't move its pin to the target, so the link is then closed with `mason recheck … -m`, naming the new revision: every pin that moves past a breaking revision has evidence behind it. Whatever pins *it* now becomes stale, one step further down. |

**Non-breaking revisions re-pin quietly.** If every revision between a pin and its target's current one is `non_breaking`, `mason sync` moves the pin forward with no re-check and no evidence. The revision's own `change` value is the record of why, so the pin keeps its `via`: it still names the evidence from the last re-check.

**The command.** `mason recheck <record> <target>` with no `-m` prints, for each link from the record to the target that needs a re-check, the target's claim as pinned and as it is now, and changes nothing. With `-m "<reason>"` it writes the evidence (`about` the record, `generated_by` the session's activity, with the reason as its body) and re-pins every link from the record to the target to the target's current revision and fingerprint, with `via` naming that evidence. Only links that need a re-check move, and they move together because one reason covers them all. The command refuses a broken record or target, links from more than one record, and a link whose pin can't be cleared by re-pinning (for example, a target edited without a revision), and says why. A blank `-m` is a usage error. The evidence's `observed_at` is the local time with its offset, not a bare date, so that it can be compared with an undermine made earlier the same day (section 6). A closed or fallen target (for example, a task that was superseded) can't still hold: the command refuses, and the link is dropped or retargeted by editing the record in place, with no revision.

**Outside-source changes.** A promoted task's content lives in its issue, and a part's values in its datasheet, so a change there is a re-check concern like any other. The acknowledgement lives on the artifact, not on the records that follow it: an issue artifact's `acked_fp` (the first fetch writes it, so nothing is flagged before it has been acknowledged), a held file's `sha256`. Each link to it that watches (a task's `tracked_in`, a part's `datasheets`, and links from records built on the task) records the acknowledgement it was last checked against as `acked`. `reacknowledged` joins `stale`, `reopens`, `orphaned` and `doubted`: the artifact's acknowledgement is newer than the link's `acked`. A change that isn't acknowledged yet shows in `where` and `recheck` but flags no link. `mason rehash <artifact>` with no `-m` shows the change, with a line diff from the acknowledged copy when the cache holds it; `rehash -m` acknowledges it, opens no revision, and writes evidence holding the diff, named by `acked_via`. A link with no `acked` is unstamped: `sync` stamps it with the current acknowledgement, and `rehash` stamps any unstamped watcher with the value it replaces, so no change is lost. Each flagged link then clears with its own `mason recheck <record> <target> -m`, which moves its `acked`; `recheck` of an unacknowledged change refuses and names `rehash`. `stale`, `recheck`, `sync` and `validate` read the cache and never fetch, so what they show is what this checkout last fetched.

Pins, `via` links and re-check evidence all live in record files, never only in the index. So a rebuild from the files always gives the same answer to "what is stale?".

## 6. The index

`index.db` is a SQLite database (a database kept in a single file). `mason` is written in Go and includes SQLite through a pure-Go driver, so it stays one binary with nothing else to install. The index is rebuilt from `graph/` whenever the files have changed since the last build: the index keeps a signature of every file's path, size and modification time, so an added, edited or deleted file is noticed. It's also rebuilt when the loremason version or fingerprint method has changed, when the index's own table layout has (a schema version number in the code), or when the record types have (`types.yaml` and the JSON schemas; the index keeps a hash of them), or when the content of the issue cache has (`Meta.Issues`, a hash of each fetched issue's URL and fingerprint; empty when nothing has been fetched). The `tracked` table holds each promoted task's issue URL, its artifact, the artifact's acknowledged fingerprint (`acked_fp`) and whether the cached copy differs from it (`changed`), and a promoted task's row in `nodes_fts` holds its issue's title and body when the cache has them, so `find` searches issue text. When `.loremason` can't be written to (a read-only checkout), the index is built in a temporary file outside the workspace on every command, and removed when the command ends. Several `mason` commands starting at once on a stale index each build into their own temporary file and rename it into place, so none of them sees half an index and none fails. A full rebuild of 5,000 records took about a third of a second in a test, so there's no incremental update to get wrong.

```mermaid
erDiagram
  nodes ||--o{ edges : "src"
  nodes ||--o{ edges : "dst"
  nodes ||--|| nodes_fts : "searched by"
  nodes ||--o{ aliases : "id"
  nodes ||--o{ members : "belongs to"
  nodes ||--o| initiatives : "is"
  nodes ||--o{ produced : "generated by a session of"
  nodes {
    text id PK
    text type
    text title
    text status
    text progress "computed"
    bool open "computed"
    bool in_force "computed"
    int revision
    text fingerprint "current, computed"
    text path
    json header
    text body
    text list "sub-record: its list"
    int seq "sub-record: place in the list"
    json shown "fields to print"
    text local "sub-record: its local name"
    text record "the record that holds it (its own ID for a record)"
  }
  edges {
    text src FK
    text dst FK
    text name "the field the link is written in"
    int pinned_rev
    text pinned_fp
    bool propagates
    int concerns "computed"
    bool settles "computed"
    bool pending "computed"
    text role
  }
  members {
    text initiative FK
    text id FK
  }
  initiatives {
    text id PK
    text slug
    text purpose
    json goals
  }
  produced {
    text initiative FK
    text id FK
  }
  aliases {
    text alias PK
    text id FK
  }
  nodes_fts {
    text id
    text title
    text body
  }
```

- **`nodes`** has one row per record and sub-record. Sub-records such as `bel_7k3m9q/s1` get their own rows so that edges like `undercuts` can point at them. A sub-record's `list` is the field it is in and its `seq` its place there; `list` is empty and `seq` 0 for a record. `shown` holds the fields the type declares as `shown`, as JSON. `local` is a sub-record's own name (`s1`; empty for a record) and `record` the ID of the record that holds it (its own ID for a record). `title` is the title the record or entry has of its own, empty when it has none; queries fall back to the ID.
- **`edges`** has one row per link that reaches a record, including a containment link, named `subrecord_of`, from each sub-record to the record holding it. Containment doesn't propagate, and `mason show` leaves it out: it lists a record's sub-records as entries, in file order, each with its shown fields and its own links. A link in from a sub-record names the record that holds it, with the sub-record's local ID. Whether a link comes from `extra:` (an experimental link) isn't stored yet; no query needs it. Reverse links aren't stored; a query reads `edges` from the other side.
- **`nodes_fts`** is SQLite's built-in full-text search (FTS5). It lets a person or agent find "the belief about non-UTF-8 files" from plain words.
- **`aliases`** maps each alias a record has had to its ID, so `show` and `dependents` accept an old one.
- **`members`** lists the records in each initiative, sub-records included. A record is in an initiative when following `part_of` from it reaches the initiative, so requirements are in it through their PRD and steps through their plan.
- **`produced`** lists the records generated by an activity that is a member of the initiative: the findings, ideas, evidence and tasks of other initiatives its sessions made; the page lists the findings among them, and also the findings that only have a `mentions` link to the initiative, which are not in this table. They aren't members of this initiative: knowledge belongs to none, and an idea or task here is `part_of` another; this is the trail that answers "what did this initiative learn".
- **`initiatives`** holds each initiative's slug, purpose and goals, for `mason where` and the generated README.
- A **`meta`** table records what the index was built from: the loremason version, the fingerprint method, the index's schema version, a hash of the record types (`types.yaml` and the JSON schemas), and the files' signature.

**The rules are computed once, in Go, and stored.** Whether a link needs a re-check, and why, is one value, its concerns: any of stale (its pin no longer matches the target's current revision and fingerprint), reopens, orphaned and doubted, all worked out in one place by the same code `sync` and `validate` use. They are written to the one column `edges.concerns`. A link has concerns only when it propagates, its source is a commitment still in force, and its target exists. The queries only select on that column, so a rule has one home and `stale` and `where` can never disagree with `sync` or each other.

The same goes for where work stands: a task's progress (with its default, and none for a promoted task), whether a node is settled (dropped, or settled by an incoming `answers` link), whether a question is still open (not settled, or settled with an answer that is still pending), whether each `answers` link settles or is pending, and each initiative's members are worked out in Go and stored, and `mason where` only selects.

A link **reopens** its source when it propagates, its source is a commitment still in force, and its target's status is one its type marks as fallen. Which statuses count as fallen is data, declared in `types.yaml` beside each type's statuses: for a belief, `incorrect` and `insufficient`. Which statuses close a record is data too (for commitments, `rejected`, `deprecated` and `superseded`; for a belief, `withdrawn`), so a commitment already turned down or replaced isn't listed again. A belief that is withdrawn reopens nothing, but a commitment in force that relies on one is reported separately ("rests on bel_x, which is withdrawn"). Generally, a propagating link from a record in force to a closed record is reported as needing a re-check, like a stale link ("rests on X, which is <status>"), and it is one of the link's concerns, so `mason stale` and `mason where` list it.

A belief is doubted when evidence undermines evidence one of its `supports` links cites, or undercuts one of those links. The commitments relying on a doubted belief show in `where`'s re-check list. The quiet re-check writes evidence and sets `via` on the `relies_on` pin. Once that evidence is observed on or after every undermining or undercutting evidence (compared as instants of `observed_at`: a date alone is midnight UTC, a time with no offset is UTC, and a tie clears the doubt), the doubt clears; a newer undermine brings it back. `validate` warns about a time with no offset, since a hand-written local time would be read as UTC; `mason new` writes the local time with its offset. Only `supports` links count. Evidence whose `observed_at` is missing or unreadable clears nothing.

`validate` warns about records that disagree with each other: a `held` belief with a support link whose direction is `disputes` (it prompts setting the belief to `incorrect`); a decision whose `chooses` names an option of a question it doesn't `answers`; two decisions in force that settle one question; a decision that `supersedes` another that isn't `superseded`; a task with more than one plan in force; a requirement or task in force whose mentioned decisions are all superseded; and a task under a PRD in force that implements no requirement. It also warns about a record with two sections of the same name at the same level (see `sections` in section 3). That last warning is the only one `validate` reads from the issue cache, and it never asks the tracker. The edge-shaped ones are data in `types.yaml` (`within`, `target_status`, `one_in_force`, documented in its header) and checked generically; the belief ones are written in the check and the index. `target_status` applies only when the source is in force and sealed by its status (for a decision, accepted). A question is open until an answer settles it (an accepted decision, or a held belief); while a decision answering it is `proposed` or `leaning`, it stays listed with the answer waiting, whatever else answers it; a dropped question isn't listed. Evidence's fingerprint is recorded by the first `mason sync` after it is written (not while the body is still the template), and `validate` fails if it changes. A plan is `part_of` its initiative, like every commitment (the plan template has a `part_of` field).

Following links is done in Go, not in SQL. `mason dependents` loads the links that propagate once and walks them breadth-first, remembering each record it has seen, so a record is listed once at its shortest depth and a cycle or a densely linked graph costs one visit per record. (A recursive SQL query, `WITH RECURSIVE`, visits every path, and the number of paths grows explosively.) Walks like this are used to follow and explain, such as listing everything built on a record. They're never used to mark a whole chain stale.

**A graph with errors still answers.** The index holds everything that loads, and each query warns that the graph has errors and that `mason validate` will list them. An agent fixing an error can still query its way around it.

**Named queries** are the everyday interface, the same for people and agents:

| Command | Answers |
|---|---|
| `mason find <words>` | Which records match these words? Takes one or more words, unquoted if you like. Shows each record's ID, type, status and title. With `--links`, each record is a Markdown link to its file: `[title](file:///path) (id)  type  status`. |
| `mason show <id>` | One record's text, with its shown fields, its entries (sub-records, each with its shown fields and its own links), its links out and the links pointing at it, each showing the record at the other end by ID, type, status and title. A link from an entry names the record holding it and the entry's local ID. `--links` writes each record as a Markdown link to its file. `--review` prints the command, set by `review` in the config, that opens the record for review, and nothing else. A promoted task is shown from its issue. When `mason status` set the current status, a `set by` line names the session and actor. `--refresh` asks GitHub about its issue now, ignoring the expiry. |
| `mason gate <id or issue address>` | May this task be planned or built? Takes a task's record ID or alias, or the address of the issue a promoted task tracks, which is checked through the task record that tracks it. Exit 0 prints the task's line (ID, type, status and title, with the issue's title for a promoted task); for a promoted task its `issue` address, `moved from` when the issue moved, its `state`, and a `note` when the content came from a cached copy; then the content, the issue's body for a promoted task. Exit 1 prints one line saying why not: the record's type has no progress, its status isn't accepted, its code model isn't accepted, its accepted code model's link to it needs a re-check (the task was revised since, or another concern) or isn't pinned yet, no task record or more than one tracks the issue, or the issue couldn't be read or was deleted. A task's code models are the records its type's `code_model` names, a task's plans derived from it, in any status. A task that never had one passes on its status; one that has passes only when an accepted one's link to it needs no re-check. Plans out of force are ignored beside an accepted one. With none accepted, the refusal names each plan and its status, and the way forward: accept the proposed one, or, when none is in force, draft a new one with `foreman:draft-change-contract` and accept it. With accepted ones whose links all need a re-check, it names each link and `loremason:recheck`. An accepted one whose link isn't pinned yet (written since the last `mason sync`) doesn't pass, since nothing seals the task against it; the refusal names the link and asks for `mason sync`. It reads the status and the code models from the record and the graph before asking GitHub, and asks only for an accepted promoted task whose code model passes, ignoring the expiry. It writes nothing. |
| `sparky margin <chain>` (sparky pack) | Compute a chain's voltage and current margins, from the supply to each load, and print each step and the result. It opens the workspace and runs the checks, then reads the chain and the part records its elements link to: no index, no tracker, no datasheet files. It exits 0 only when the result is `pass`; a short or unchecked chain exits 1, and so does a name that isn't a chain, or a chain with errors. |
| `mason dependents <id>` | What is built on this, directly and further down? Follows links that propagate, with each record's depth; a record that only mentions this one isn't listed. |
| `mason stale` | Which links need a re-check (stale pin, reopened, orphaned, doubted or reacknowledged), and why, grouped by the record that changed? `mason reopened` lists only the reopened ones. |
| `mason reopened` | Which commitments rely on a belief that has fallen? |
| `mason session [initiative]` | Names or shows the session's initiative (see below). |
| `mason where [initiative]` | The "where are we" view of an initiative, named by slug, ID or alias, or by default the session's initiative: the initiative's stage, the first of ideation, PRD, tasks and building whose exit isn't met, with what is missing to leave it (`spec` in `types.yaml` names the types): "no PRD"; each PRD in force not accepted or with no requirements; each requirement under a PRD in force that no task implements, and each task not done that implements none; or, at building, a line counting the tasks not done and those of them in progress, then each task not done. Then come the initiative's loose ideas (its open ideas that no PRD in force draws on; see `taken_in_by`), each with its title, a section left out when there are none and that changes neither the stage nor what is missing; then tasks in progress, "next up" (tasks in force not yet started whose blockers are all satisfied; a task its blockers released shows a released-by line for each), blocked tasks with the blockers they still wait on, promoted tasks (in force, with `tracked_in` links) with each issue's URL, open questions with their pending answers, and the links from the initiative's records (and their sub-records) that need a re-check, grouped by the record that changed. A section follows for each type that declares a `where` heading, when the initiative has such records in force (for `bom_line`, "bill of materials"), listing each with its status. It ends with the initiative's notes, its body. With no argument and no session initiative, it's a usage error that says how to name one. `--links` writes each record as a Markdown link to its file. Promoted tasks are listed from their issues: the issue's title, URL and state, with a notice when the copy shown is old or couldn't be fetched, and tasks whose issue is closed are dropped. `--refresh` asks GitHub about every promoted task now, ignoring the expiry. A promoted task counts as done when its issue is closed, as the blocker release reads it; the stage says when that rests on an old copy, and lists a promoted task whose state isn't known or whose issue couldn't be found. |

**The issue cache.** Each checkout keeps what it has fetched about promoted tasks' issues under `.loremason/cache/issues/`, one file per issue, written by rename so a reader never sees half an entry. `.loremason/.gitignore` lists `cache/`, so the cache is never committed. Only `where`, `show`, `find`, `pages` and `gate` fetch, through the `gh` adapter, and `gate` writes neither the cache nor the issue artifact's `acked_fp`; `stale`, `recheck`, `sync` and `validate` read the cache only. A fetched copy is used until it is older than `issues.expiry` (default 5 minutes, in `.loremason/config.yaml`); `--refresh` ignores that. The whole fetch has a fixed 5-second timeout. `where`, `show` and `find`, when they can't fetch, print the cached copy, or the title the task was promoted with, with a notice, and still exit 0; `pages` writes the state last fetched, or "state unknown", and exits 0 too; `gate` goes ahead from a cached copy with a note, and exits 1 when no copy is held or the issue was deleted. A command never prompts for a login. `issues.fetch: off` in the config, or `LOREMASON_ISSUES_FETCH=off` for one run (the variable wins when set; `on` or `off`), stops all fetching. The first fetch of a promoted task's issue also writes the issue artifact's `acked_fp`, under the workspace lock, and says so on stderr; a fetch never overwrites an `acked_fp` that is already there, and a task that is no longer in force (rejected or superseded) is skipped, since a read command doesn't edit it. A NotFound answer is cached with no state. A cache that can't be read is treated as empty, with one warning on stderr, and the command goes on. Every command checks `LOREMASON_ISSUES_FETCH`, so a value other than `on` or `off` is refused alike by all of them, though only `where`, `show`, `find`, `pages` and `gate` fetch. A `gh` failure is worded without its arguments.

Queries print plain text, one stable line per result, which people and agents both read. Structured output can come with the MCP server (section 10).

Writing commands are kept separate and few. `mason new <type>` creates a record with a fresh ID (links can be filled in as it goes; see below), `mason revise <id>` makes a new revision, `mason status <status> <id>...` sets the status of tasks, decisions, ideas, plans, PRDs, requirements and initiatives (by ID), with a trail (`--by <actor>` names its actor, such as `run:<run id>`; setting a status a record already has under another actor rewrites the trail rather than reporting it already set), `mason progress <progress> <id>...` sets the progress of tasks (by ID), with no trail since progress is no part of the meaning, and refuses a promoted task, `mason recheck <record> <target> -m "<why>"` writes the evidence for a re-check and re-pins the links, `mason rehash <artifact> -m "<why>"` writes evidence and acknowledges an outside source's change: a held file's `sha256` becomes its current checksum, an issue artifact's `acked_fp` its current fingerprint, `mason hollow <task> --tracked-in <artifact>` promotes a task (see below), and `mason sync` fills pins, refreshes unsealed fingerprints, and re-pins across non-breaking revisions. `mason pages` writes the generated pages (section 7). `validate` only reads, and fails on any error.

**Links at creation.** Each edge of a type gets a flag on `mason new`, with underscores as dashes: `part_of` becomes `--part-of`, `blocked_by` becomes `--blocked-by`. The flags are generated from `types.yaml`, so a schema change needs no code. They cover a type's own edges and the common ones, not sub-record edges. Each flag takes one reference and is repeatable, up to the most links its field takes (once for a single link such as `generated_by`, or for a list whose schema sets `maxItems: 1`, such as an idea's `part_of`; one too many is a usage error):

```sh
mason new task --title "Index the titles" --part-of search --blocked-by task_7k3m9q
```

`mason new <type> --help` lists that type's flags. Each reference must resolve, and its target must be a type the edge allows. The ID is written bare under the edge's field, and `mason sync` pins it as usual. A flag that isn't an edge of the type (with a "did you mean"), a reference that doesn't resolve, or a target of the wrong type is a usage error, and nothing is written.

A link to an existing record has no command yet: add the bare ID under the field by hand and run `mason sync`, which checks and pins it. A task is not linked to its issue this way. The issue is an `artifact` (`kind: issue`, with its `url`), and the task points at it along `tracked_in`, which never propagates, but only `mason hollow` writes that link, because a task with a `tracked_in` link is promoted: it holds only its title, its links and one line linking the issue, and has no progress. `mason new task --tracked-in` is refused and points to `mason hollow`; the flag is left out of `mason new task --help`.

**Promoting a task.** Two commands, both local; the `promote-task` skill is what creates the issue with `gh`. `mason issue-body <task>` prints the task's body for the issue, and writes a warning to stderr for each record ID or relative link in it, since neither works in an issue. It exits 1, printing nothing, if the task is already promoted or lacks an Intent or Acceptance criteria with real content (lines beyond the template's own). `mason hollow <task> --tracked-in <artifact>` replaces the body with one line linking the issue, removes `progress`, sets `tracked_in`, and re-pins what depends on the task. Hollowing is a non-breaking revision, so dependents are re-pinned and not flagged; a revision is opened only when `mason revise` would open one, and where `revise` would refuse, `hollow` refuses with the same message and changes nothing. `issue-body` makes the same checks, so it refuses what `hollow` would. A task with a breaking revision still open is refused too ("finish or undo revision N first"), since hollowing it in place would wipe the content that revision is changing and leave its dependents flagged for a change that is gone. Everything local is wiped: the issue is the source of truth afterwards. `mason where` lists promoted tasks with the issue's URL. After `mason hollow`, the skill runs `mason show <task> --refresh`, which fetches the new issue whatever the expiry, writes the first `acked_fp` on the issue's artifact and prints the issue as the views will. If the fetch fails, `show` still exits 0 with a notice; the issue exists and the task is hollow, and the first `where`, `show` or `find` that reaches GitHub records the acknowledgement. A skill that changes an issue afterwards runs the same command.

`mason sync` works in a fixed order, because a propagating pin (or a status that seals) fixes the revision it names: first it moves each record out of its type's former folder (`formerly`); then it writes revision 1 where it's missing (never in a file that is still the bare template `mason new` wrote), then it records fingerprints of revisions that aren't sealed yet, then it pins bare links, then it re-pins across non-breaking revisions. It leaves a file with errors alone and says so, and writes nothing if a file changed since it read it (it says which, exits failing, and wants running again; the check narrows the window, it doesn't close it), because re-writing a link list it can't read could lose what a person wrote. `mason sync --dry-run` says what it would do. Rewritten fields always take one form: links as a block list of `{to, rev, fp, via}` maps, revisions as a block list of maps. Every other line keeps its bytes, comments and spacing.

**Sessions attach what they write to an activity.** Knowledge belongs to no initiative (part 1, section 3.4), so a finding's trail to its initiative goes through the activity of the session that wrote it. `mason new` attaches that activity itself for findings, ideas, evidence and tasks, so nobody has to remember to. The session and its initiative are named like this:
- `LOREMASON_SESSION` is any key that names the session. When it is unset or empty, `mason` reads `CLAUDE_CODE_SESSION_ID`, which Claude Code sets in the Bash, hook and MCP subprocesses it starts. So inside Claude Code the session is named with no setup, and `LOREMASON_SESSION` overrides it. The session-start hook (`plugins/core/hooks/session-start`) sets nothing; it only prints context.
- `--initiative <slug>` on `mason new` names the initiative, by slug, ID or alias as `mason where` accepts. It is valid only on `evidence`, `finding`, `idea` and `task`, the types a session attaches; on any other type it is a usage error, since a record's own initiative is `--part-of`.
- `LOREMASON_ACTOR` is optional, and names who the activity is `associated_with`. It must be a reference such as `who_4d9snc`.

**The session's initiative.** It isn't stored anywhere new. It is the `part_of` of the session's activity; without one, the session has none. A flag that names another initiative for a finding, idea, evidence or task is refused. mason reads the activity at its derived path and then the initiative record, without the index, so the hook can ask quickly.
- **Naming it.** `mason session <initiative>` takes a slug, ID or alias and makes the session's activity `part_of` that initiative. It prints the slug. If the activity already names the same one, nothing changes; if it names another, that's a usage error. `mason session` with no argument prints just the slug, or nothing and exit 0 when there is none. Both forms need a named session (`LOREMASON_SESSION` or `CLAUDE_CODE_SESSION_ID`); without it each is a usage error saying the session isn't named. An empty name is a usage error.
- **Starting an initiative.** `mason new initiative` in a named session whose activity has no initiative makes the new one the session's, in the same locked write, and notes that on stderr. In a session whose activity already has an initiative, it changes nothing and notes which one the session keeps. With no named session, nothing is bound.
- **Records default to it.** With no `--part-of`, `mason new` fills `part_of` with the session's initiative and says so on stderr. This happens only for types whose `part_of` targets only `initiative`: question, idea, task, decision, prd, plan, bom_line and chain. A type whose `part_of` allows an initiative and other targets, such as a requirement (also a PRD), with no `--part-of` is a usage error: "needs --part-of". A type whose `part_of` can't be an initiative, such as a step, is unchanged. An explicit `--part-of` wins, and it doesn't change the session's initiative; only `mason session`, `new initiative` and the `--initiative` of a finding, idea, evidence or task bind the session. With no session initiative, such a type with no `--part-of` is a usage error: "name one with --part-of, or run mason session <slug>".
- **The hook names it.** At session start the hook runs `mason session` with the new session ID and prints "loremason: this session's initiative is <slug>." That covers a resumed or compacted session. With no usable ID it doesn't run mason, and prints "loremason: no session ID, so pass --part-of <slug> to mason new." With an ID but no initiative, it prints "loremason: no initiative for this session yet; name one with mason session <slug>." If mason is missing, it prints the install hint; if it fails, the name-one hint above. Either way it exits 0.

A `LOREMASON_ACTOR` that isn't a reference, or a session name (from either variable) that spans lines, is a usage error, since either would break the activity's header.

When `mason new` creates a finding, idea, evidence or task, it attaches the session's activity, creating it on first use. `mason recheck -m` and `mason rehash -m` attach the evidence they write the same way. Findings and evidence have no other path to their initiative; a task or an idea has its `part_of`, and the link says which session wrote it. PRDs and plans are commitments, already `part_of` the initiative. They have a `generated_by` link that can be filled in by hand, but `mason new` doesn't fill it. A new activity is `part_of` the initiative, has a `started_at`, is `associated_with` the actor when one is given (written as a block list), and holds the key in its `session` field. `started_at` is local time with its offset.
- **One activity per session.** Its ID is derived from the session key, so concurrent commands find the same file and never create two. A command that finds the file already there uses it, and a file whose `session` doesn't match the key is an error. `validate` warns when two activities claim one session, since `session` is the activity's identity field.
- **Without a session, nothing fails.** The record is created unattached and `mason new` prints a one-line note to stderr saying so. `validate` doesn't warn about an unattached record, so a hand-written finding stays free.
- **A session with no initiative** gives an unattached finding, idea, evidence or task with a note, the same as no session at all. Inside Claude Code the session is always named, because Claude Code sets `CLAUDE_CODE_SESSION_ID`, so an error here would block findings in sessions that aren't tied to an initiative. Types that need a `part_of` are different: with no session initiative and no `--part-of`, they fail, rather than being written with an empty `part_of`.
- **One initiative per activity.** The initiative takes effect when the activity is first made. Once the activity exists, naming the same initiative is a no-op, and naming a different one with `--initiative` is a usage error.
- **Ending a session** (`ended_at`, `status`) is left to the harness for now, for example a session-end hook. Nothing reads them yet.

Nothing is kept outside the records, so parallel sessions in one checkout don't collide. The writing commands (`sync`, `pages`, `revise`, `new`, `recheck -m` and `rehash -m`) also take a lock on `.loremason/lock` before they read the graph and hold it until their last write, so they run one at a time; reading commands don't wait for it. In a workspace that can't be written (no permission, or a read-only file system) the lock is skipped, since no process can write there anyway.

## 7. Generated pages

Each initiative's `README.md` is built from the records in it and written to `initiatives/<slug>/README.md`, so browsing an initiative on GitHub still starts there. It is a short map: the `initiative` record's purpose and goals, then a section each for its ideas, findings, PRDs, tasks and bill of materials, in that order, without the sections that would be empty. The ideas, PRDs, tasks and bill of materials lines are those `part_of` the initiative; the findings are those its activities produced (section 6) and those with a `mentions` link to it, each listed once. Every record is written the same way, in the lists and in the header: its title, then its ID in parentheses, linked to the record's file. A PRD's line ends with its status, and a task's with its progress; ideas and findings show no status. When a listed task is `blocked_by` another listed task, the section opens with a Mermaid diagram: a box for each listed task, showing its title (cut at a word when it is longer than 60 characters), and an arrow from each task to those that wait on it. A promoted task is listed among the others, its line ending with "open", "done" once its issue is closed, or "state unknown" when the issue has never been fetched or can't be found, then a link to the issue. A bill of materials line ends with its quantity and its supply status, then the selected candidate's part when there is one; the lines still to decide come first. Records no longer in force (rejected, superseded, deprecated or dropped) are left out. So are the initiative's body and its people, requirements, decisions and questions: `mason show` and `mason where` give those. The layout is one Go `text/template`, `internal/page/initiative.md.tmpl`, embedded in `mason`.

After its title, the page has a hidden marker line (line 3) and a visible line saying it's generated and from which record. It's a read-only snapshot: nothing reads it back except to compare it with a fresh render. Its rules:
- **Written on request.** `mason pages` writes the pages that are missing or out of date and deletes the left over ones, and no other command writes them, so a workspace decides when its pages change. `mason pages --dry-run` says what is out of date. `validate` says nothing about pages.
- **Committed.** It's marked generated in `initiatives/.gitattributes`, so GitHub collapses it in pull request diffs. That file has one line per generated page (`<slug>/README.md linguist-generated=true`): `mason pages` adds and removes only those lines, and removes the old `*/README.md` line, which also marked hand-written READMEs. Every other line is left alone. A folder in that place is reported and skipped. A merge conflict in it is resolved by running `mason pages`.
- **Stable.** It renders the same bytes from the same records and issue states on any day: it holds no dates.
- **Never over a person's work.** `mason pages` writes only a page with no file yet or with its marker among the first ten lines. The marker older versions wrote, which names `mason sync`, counts too. A hand-written `README.md` is left alone and reported, and `mason pages` exits with failure until it is moved. A generated page whose initiative is gone is deleted. While the records have any error it is kept and named instead, since a broken record may be the missing initiative. Two initiatives with the same slug get no page.

There is no committed `where.md`. A copy of the `mason where` view would change with nearly every record change, conflict across branches and be read stale, while the command answers fresh. Writing its output to a file can come later, and so can a UI over the same queries.

## 8. Moving today's initiatives

Before loremason, each initiative was a folder holding JSON logs, markdown findings, tasks, plans and a scratchpad. Here's where each part goes:

| Today | Becomes |
|---|---|
| `README.md`, `initiative.json` | An `initiative` record; the README is generated from now on. |
| `stakeholders.json` | `actor` records, with an `involves` link on the initiative carrying each role. |
| `questions.json` | `question` records, `part_of` the initiative. |
| `decisions.json` | `decision` records. Each decision's options move to the question it answers. Its free-text context becomes beliefs only where they're load-bearing; otherwise it stays as the decision's body. |
| `findings/` | `finding` records with their prose unchanged, each `generated_by` an `activity` for the session that wrote it, which is `part_of` the initiative. |
| `tasks/`, `plans/` | `task` and `plan` records. Old plans keep their steps in the body; only new plans get `step` records. |
| `quizzes/` | An `artifact` for the conversation, plus evidence quoting the answers. |
| Scratchpad (`CONTEXT.md`) | Not migrated as a record. Its useful content becomes questions, beliefs or leanings by hand, and `mason where` answers what it used to. |

**Old IDs keep working.** Each migrated record lists its old ID in `aliases` (`search-redesign/F-002`). So old references in prose still resolve through `mason show`, and nothing has to be rewritten at once.

**One initiative at a time.** The old checker keeps validating the initiatives still in the old format, and the new tool validates `graph/`. The two run side by side, and the old checker retires when the last initiative moves. The first initiative to move is a pilot, ideally one doing open-ended design work. Moving it is also the test of whether this structure gets in the way of open-ended design work, or helps it.

The order of building, from an empty loremason repository to a working workspace, is a plan of its own, written after this part is agreed.

## 9. Worked example: a belief changes

The IDs follow part 1, section 5.

**1. Before.** The task above relies on `bel_7k3m9q@r1`. A plan, `plan_k2x8wd`, is `derived_from` the task at revision 1. Its three steps are each `part_of` the plan at revision 1. `mason stale` returns nothing.

**2. The belief is revised.** New evidence shows UTF-16 files are read fine and only Latin-1 fails. The claim narrows to "validate doesn't handle Latin-1 input". Narrowing a claim is breaking, so an agent runs `mason revise bel_7k3m9q --breaking`, which keeps the old wording inline as revision 1 and opens revision 2. Then it edits the claim and runs `mason sync`, which records revision 2's fingerprint.

**3. One link goes stale.**

```
$ mason stale
bel_7k3m9q  belief  held  validate doesn't handle Latin-1 input  r2
  relies_on  task_9w4hzd  task  accepted  Report unreadable files clearly  pinned r1 fp1:536221e3130c  (stale)
```

The output groups links by the record that changed, one line per link with the revision it still pins. Only the task appears. The plan and steps aren't stale: their pins point at the task, and the task hasn't changed.

**4. The re-check stops early.** An agent re-reads the task against the new claim. Reporting unreadable files clearly is still the right outcome. The agent runs `mason recheck <task> bel_7k3m9q -m "..."`, which writes evidence `ev_m3q8vb` ("still holds: the outcome doesn't depend on which encodings fail") and moves the task's pin to `{to: bel_7k3m9q, rev: 2, fp: "fp1:91bd04e6c2a8", via: ev_m3q8vb}`. The task gets no new revision, so the plan is never touched.

**5. Had it gone the other way.** Say the task's approach named UTF-16 detection specifically. The agent revises the task (`task_9w4hzd@r2`, breaking). Now the plan's pin is stale, and the plan is re-checked. If its steps need to change, the plan gets a revision and each step is re-checked in turn. A step that still holds re-pins and stops.

**6. Had the change been cosmetic.** If someone only re-wrapped the belief's reasoning, its meaning fields wouldn't change, so neither would its fingerprint. Nothing would be stale, and no revision would be needed.

At no point did a person see a flag. This example leaves out part 1's decision, which also relies on the belief. Its link would go stale in step 3 as well, and because the decision is `accepted`, its re-check would come to a person as a drafted change, never as a bare warning (part 1, section 4).

This walk-through runs as tests (`internal/pinning/belief_change_test.go`).

## 10. Can safely come later

None of these changes the file format. Each can be added without rewriting records.

- **An MCP (Model Context Protocol) server**, so agents can call the named queries as tools rather than through the command line. Basic Memory is the model to learn from.
- **Hybrid search**, adding vector search (`sqlite-vec`) beside full-text search.
- **Incremental index updates**, if full rebuilds ever get slow.
- **Whether `validate` becomes `mason validate`.**
- **The ideas part 1, section 8 already lists:** pinning a section of a long record and quote selectors, a second fingerprint for metadata, recording who made each link, more run fields, the initiative lifecycle, ownership, and grouping stale records by root cause.
- **A PROV export**, writing the graph out in the W3C provenance standard's own format, for example through Oxigraph.

## Coming in later parts

- **Assembling context per reader:** which records each reader gets at each moment, and which they must not see, built on `mason show`, `mason where` and the two-tier pattern from part 2.
- **The build plan** (not a design part): building the new tool up step by step in the loremason repository, then moving initiatives onto it, starting with a pilot.

## Appendix: Terms new in this part

| Term | Plain meaning |
|---|---|
| **header** | The YAML block at the top of a record file. Everything a tool reads. |
| **type registry** | `types.yaml`: per record type, its ID prefix, meaning and identity fields, and which edges propagate. |
| **meaning fields** | The fields a fingerprint covers. A change elsewhere is formatting or metadata. |
| **identity fields** | Fields that suggest two records are the same thing, such as an artifact's URL. |
| **bare link / pinned link** | A link as written, or with the target's revision and fingerprint recorded. |
| **sealed** | A revision that a link that propagates has pinned, or whose record's status says it is in force (a decision once `accepted`, a question once settled, a step once its plan is `accepted`). A quote's pin (evidence `from` a document) doesn't seal. From then on, a change of substance needs a new revision. |
| **canonical form** | The exact text a fingerprint is computed from, fixed so that the same meaning always gives the same fingerprint. |
| **`via`** | On a pinned link: the evidence from the last re-check that concluded "still holds". A quiet non-breaking re-pin keeps it. |
| **generated page** | A page built from records, committed, and never edited by hand. |
| **alias** | Another name for a record, such as its ID before migration. |

