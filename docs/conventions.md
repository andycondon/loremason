# Working conventions

A short guide to working in a loremason workspace. It says what to do and when; the rules behind it live in the design, which this page links to rather than repeats: [the model](context-graph/01-model.md) and [the implementation](context-graph/03-implementation.md). The record types, their fields and which edges propagate are in [`schema/types.yaml`](../schema/types.yaml) and the JSON Schemas beside it.

## Records and IDs

Every record is a markdown file in `graph/<type in kebab-case>/` (for example `graph/tech-spec/`), with a YAML header that tools read and a body that people read. Its ID is a type prefix, an underscore and six random characters, such as `bel_7k3m9q`. IDs need no coordination, so parallel branches never collide.

The prefix for each type is in [the implementation part, section 1](context-graph/03-implementation.md) and [`schema/types.yaml`](../schema/types.yaml).

- Sub-records add a slash: `bel_7k3m9q/s1` (a support link), `q_3fz8km/o1` (an option).
- A revision adds `@`: `plan_k2x8wd@r2`. A bare ID means the latest revision.
- Create records with `mason new <type> --title "<title>"`, which picks the ID. Don't invent IDs by hand.
- Wherever an ID is shown to a person, show its title too.

## Links: bare and pinned

Write links bare: `relies_on: [bel_7k3m9q]`. Never type a revision or fingerprint; `mason sync` pins the links that propagate (see [links and pins](context-graph/03-implementation.md), section 4). Links that don't propagate stay bare. A citation is not a dependency: use `mentions` to refer to a record without ever raising a re-check.

Evidence `from` a document is pinned too (a quote pin), but it doesn't seal the document: see "Quotes pin but don't seal" in [section 5](context-graph/03-implementation.md).

A commitment names only its load-bearing beliefs, the ones that would change it if they fell. Name them when you write the commitment.

## Revising a record

A revision can be edited freely until it is sealed, which happens when something relies on it through a pinned link that propagates, or when its status says it is in force (see the sealing table in the implementation part, section 5). Until then, edit and run `mason sync`. Evidence is fixed from the start, so a new evidence record is told to be written first (it is still the template `mason new` wrote) before `mason sync`.

Once sealed, a change of substance (a claim, a criterion, wording that changes meaning) needs a new revision, and the revision comes first:

1. `mason revise <id> --breaking` or `mason revise <id> --non-breaking`. It needs one flag.
2. Edit the record.
3. `mason sync`.

- **Breaking:** what was built on it needs a re-check. Removing or narrowing something is breaking. When unsure, choose breaking.
- **Non-breaking:** links to it are re-pinned quietly by `mason sync`. Adding something is usually non-breaking.
- Status changes, new support links and formatting are not substance and need no revision. Set the status of a task, decision, idea, plan, PRD, requirement or initiative with `mason status <status> <id>...`, and a task's progress with `mason progress <progress> <id>...` (it needs no revision either); edit other such changes in place. Formatting means whitespace and line wrapping only. Markdown markup and typo fixes in meaning fields need a revision.
- If `validate` says a sealed record changed without a revision, undo the edit, run `mason revise`, then make the edit again.

## Syncing

Run `mason sync` after writing or editing records; `mason sync --dry-run` shows what it would do. Sync doesn't touch a file that is still the bare template `mason new` wrote (the template body and the template's values in its meaning fields) until it is first written: it warns, writes no revision, no fingerprint and no pins in it, and leaves links to it bare. After that, sync may add lines to the record's header at any time. If a file changed while sync ran, sync writes nothing (pages included), says which file and exits failing; run it again. The check is made just before the renames, so the window is narrowed, not closed. The pages under `initiatives/` are generated; never edit them by hand.

Run `mason validate` before committing. It only reads, and exits 1 on any error. `mason validate <record>` (an ID or alias) checks only that record's file, skips the page checks and exits 1 only if that file has errors. It also checks the held files the record touches (its own, if its type holds one, and those of records it links to), and reads no others; use it when several writers share a workspace, so each reports on its own record.

`mason validate` warns about a record of any type with two sections of the same name at the same level, case ignored, such as two `## Notes` or `## Intent` and `## INTENT`. A rule that reads a section by name reads only level-2 sections, and sees only the first. Merge them or rename one; on a sealed record, run `mason revise` first. A record that never changes, such as evidence whose fingerprint is written down, can't be fixed in place: leave it, or replace it with a new record. Headings inside fenced code, such as Gherkin or Mermaid, or inside an HTML comment (`<!-- ... -->`), aren't sections.

## Re-checking stale work

`mason stale` lists the links that need a re-check, grouped by the record that changed. Re-check one step at a time, starting at the record directly built on what changed. There are two outcomes:

- **Still holds:** run `mason recheck <record> <target> -m "<why>"`. It writes evidence saying why and moves the pin to the target's current revision with `via` naming that evidence. The record gets no new revision, so nothing below it is touched.
- **Needs to change:** revise the record (`mason revise`; an accepted PRD or its requirement also needs the person's word and `--reopen`), edit it, and sync. Then close its link to the target with `mason recheck <record> <target> -m "revised in rN against the change"`, and sync again: revising doesn't move that pin. What was built on the record is now stale, one step further down.

Record "still holds" only after reading the record against the change. If you're unsure, treat it as needing to change.

`mason recheck <record> <target>` without `-m` shows what changed. If the target is closed or fallen, drop the link or retarget it with a bare ID, then sync. The [`recheck` skill](../plugins/core/skills/recheck/SKILL.md) walks through all of this.

Never re-bare a stale pin to clear it: sync would quietly re-pin it with no evidence.

A change to a promoted task's issue shows as "<task>'s issue changed since it was last acknowledged". Acknowledge it first on the issue's artifact: `mason rehash <artifact>` shows the issue as this checkout last fetched it and, when the cache holds the acknowledged copy, a diff; `mason rehash <artifact> -m "<why>"` acknowledges the new text and writes the diff into the evidence. Each record that follows the issue is then flagged as following a newer acknowledgement, and clears with its own `mason recheck <record> <task> -m "<why>"`. Until the change is acknowledged, `mason recheck` refuses and names `rehash`. If the cache doesn't hold the issue, run `mason show <task> --refresh` first.

## From ideas to done

Work on an initiative moves through four stages: ideation, PRD, tasks and building. An initiative is at the first stage whose exit isn't met, and `mason where` names that stage and lists what is missing to leave it. Once every exit is met, it says "every stage met". "In force" means not rejected, deprecated or superseded (for an idea, not dropped).

| Stage | Left when | `mason where` lists as missing |
|---|---|---|
| ideation | a PRD is in force | "no PRD" |
| PRD | every PRD in force is accepted and has a requirement in force | each PRD not yet accepted, and each with no requirements; then each requirement under an accepted PRD that no task implements |
| tasks | every requirement under a PRD in force has a task in force that implements it, and every task in force not done implements one | each requirement no task implements, and each task not done that implements no requirement |
| building | every task in force is done (a promoted task once its issue is closed) | a line counting the tasks not done, and how many of those are in progress, then each task not done |

`mason where` never lists a tech spec as missing: a tech spec is optional.

### The words

- **Idea:** a loose thought that feeds a PRD. It is never accepted. Don't make a task wait on an idea with `blocked_by`: an idea has no progress, so it never releases the task, and `mason where` lists the task as blocked for good. It is `open` until the person drops it (`dropped`), and it is taken in by a PRD in force that links to it with `draws_on`; nothing stores that, it is read from the links. An idea is `part_of` one initiative, and `mason where` lists the initiative's loose ideas, the open ones no PRD in force draws on. Record one from the conversation with the [`capture-idea`](../plugins/core/skills/capture-idea/SKILL.md) skill, or by hand with `mason new idea`.
- **Tech spec:** how one initiative meets its requirements. It is optional, holds only what several tasks share, and is finished when the initiative is built. Its records are in `graph/tech-spec/`. Draft one, when the person asks, with the [`draft-tech-spec`](../plugins/core/skills/draft-tech-spec/SKILL.md) skill: it writes it as proposed, revises a proposed one in place, and leaves an accepted one unchanged. A tech spec holds no open questions, options or answers; those are recorded in the graph. `mason status` doesn't set a tech spec's status: accept one by setting `status: accepted` in its header.
- **Design doc:** how a capability works now. It lives in the product's repo, and is neither a record nor a stage. Building updates it.

### The ideation stage

Ideas, findings and working positions belong to ideation, and none of them commits anyone. Commitment begins when a decision or the PRD is accepted. Write a working position down while it is still forming; once a choice is drafted for the person to accept, write it as a proposed decision, with its options (see "Who decides").

### The PRD stage

An initiative can have several PRDs in force, each covering one part of it and accepted on its own. Best is one at a time: leave later parts as ideas, which are free to change, until the PRD before them is built or nearly so. A PRD and its requirements are accepted together: one acceptance for one document. Draft them, once ideation has settled, with the [`draft-prd`](../plugins/core/skills/draft-prd/SKILL.md) skill: it writes the PRD and its requirements as proposed, each requirement mentioning the accepted decision it rests on and the PRD linking the ideas it drew on, revises a proposed PRD in place, and leaves an accepted one unchanged. Beside a PRD already in force, say whether you want a new one or a change to that one; it asks when it can't tell, and leaves the others alone. It drafts nothing for an initiative with no accepted decisions. Before accepting them, review them with the [`review-prd`](../plugins/core/skills/review-prd/SKILL.md) skill: it checks one PRD and its requirements against the accepted decisions in that PRD's scope, notes the ones no PRD covers yet, and checks any tech spec against the PRD and its requirements, and changes nothing. Each requirement stays its own record, so a task links to the one it implements, and a change flags only the work that relies on it.

A requirement in force has no status of its own: it reads as its PRD's, and one that is part of no PRD (filed only on the initiative) reads as proposed until a PRD takes it in. Accept the PRD, and its requirements are accepted with it (`mason status accepted <prd>`); `mason status` refuses `accepted` or `proposed` on any requirement, under a PRD or part of none, and still sets `rejected`, `deprecated` or `superseded`, which stand; putting a rejected requirement back in force is a hand edit. `mason new` and `mason revise` refuse, or for `mason new` keep the requirement and exit 1, when the PRD's file can't be read, since its status is unknown. An accepted PRD is locked, with its requirements: `mason revise <prd>`, `mason revise <requirement>` and `mason new requirement --part-of <prd>` refuse to change it unless given `--reopen`, which puts the PRD back to proposed, with a trail naming what changed; accept it again once it is read. An agent passes `--reopen` only when the person asked for that change. The lock doesn't cover `mason status`, which is how the person closes a requirement. The tasks keep their statuses, and `mason stale` lists only the links to the requirement that changed. `mason sync` removes a stored `proposed` or `accepted` from a requirement under a PRD, and `mason validate` warns about one until then.

A PRD lists its requirements between two marker comments, under `## Requirements`. `mason sync` writes the list from the requirement records, so reword a requirement in its own record (after `mason revise`, with `--reopen` when the PRD is accepted), not in the PRD; a hand edit to the list is replaced at the next sync, and `mason validate` reports it until then. Writing the list doesn't change the PRD's meaning, so it needs no revision. A PRD whose requirements are kept by hand under `## Requirements` has that section replaced on the first sync; if the PRD is sealed, run `mason revise --non-breaking <prd>` first. Keep both markers: with one gone, sync can't tell where the list ends, and leaves it until the marker is back.

### The tasks stage

Each requirement under a PRD in force needs a task that implements it, and each task in force not yet done needs a requirement to implement; see "Tasks" below for a task's shape and links.

### The building stage

A task is built only once it is accepted: `accepted` is the go-ahead, and a task still `proposed` waits. `mason gate <task>` says whether a task may be built, and why not when it may not. Its `progress` is `done` only once its acceptance criteria are verified and its work is merged; set it with `mason progress done <task>`, not by hand. A promoted task has no `progress`: it counts as done once its issue is closed. Once every stage is met, `mason where` may still list a closed promoted task as "rests on", with a remark about its issue (such as how old the copy it read is): the initiative rests on that issue staying closed.

### Milestones

There is no milestone type. An initiative stands in for one: its goals are its exit criteria.

### A fix made without a task

A fix is trivial when no behaviour a scenario would describe changes, and no record's commitment changes: a typo, a broken link, a test fix, a dependency bump. A dependency bump that changes behaviour, or a test fix that hides a bug, is not trivial. A trivial fix gets no task.

- Note it by hand in the body of the session's activity (the record in `graph/activity/` whose `session` is this session's name), as a line naming the fix and its commit. `mason sync` and `mason validate` leave the note alone.
- When the session has no activity yet, make it first with `mason session <initiative>`.
- With no named session, note the fix and its commit in a finding instead.
- If the fix taught something, record that in a finding too.

## Tasks

A task's body has these sections:

- `## Intent`: what the task is for.
- `## Value`: why it is worth doing.
- `## Scope`: what is `In` and what is `Out`.
- `## Acceptance criteria`: Gherkin scenarios of observable behaviour.
- `## Notes`: optional. What the builder needs that the criteria can't say.

`mason validate` reports an error for a task in force that lacks one of the first four headings. A heading with nothing under it is enough, so a new task passes. A done, rejected, deprecated or superseded task isn't checked. Notes is optional.

`mason validate` warns about a requirement or task in force whose `mentions` name only superseded decisions: point them at the decisions that replaced them.

A task links with `covers` to each finding it fully takes up; a finding counts as taken up only through `covers` from a task in force (not rejected, deprecated or superseded). A task that takes up only part of a finding `mentions` it. The link is pinned, so a covered finding changes only through `mason revise`.

Once an initiative has a PRD in force, `mason validate` warns about a task in it that implements no requirement. Link the requirement it implements; if none fits, the PRD is missing one.

`mason new task` warns on stderr when none of the initiative's requirements in force is accepted yet, which means its PRD isn't, and still creates the task: a task drafted before its requirements are accepted may need rework. `mason where <slug>` shows what is missing.

A task with any `tracked_in` link is promoted (a target that isn't an issue artifact is a validation error). It holds only its title, its links and one line linking the issue, and has no `progress`. The issue is the source of truth: a promoted task's content lives only there, so changes go to the issue, not the graph. `mason validate` reports a Content error for anything more. Promote a task with the `promote-task` skill, or by hand: `mason issue-body <task>` prints what to file, then `mason hollow <task> --tracked-in <artifact>` hollows the task once the issue and its artifact exist. Hollowing wipes the task's content and progress; nothing is kept locally. `mason new task --tracked-in` is refused. `issue-body` and `hollow` are foreman's commands, compiled into `mason` from `packs/foreman/`, where its tracker code also lives.

How a task was shaped goes in a decision or finding it links to, not in the body. `new-task` writes a task by hand; `draft-task` drafts one from a conversation.

A task made with `mason new` in a named session is `generated_by` the session's activity, as a finding is, even when `--part-of` files it under another initiative. So a task leads back to the session, and the conversation or review, that drafted it. With no session, or a session with no initiative yet, the task is made without the link and `mason new` prints a note; `--initiative <slug>` (the session's initiative; it makes the activity) attaches this task, and `mason session <slug>` attaches the next one. `--initiative` names only the session's activity, never the task's `part_of`. Tasks written before this have no link, and none is added.

An issue's acknowledged fingerprint, of its title and body as last acknowledged, is kept on its artifact as `acked_fp`, not on the task. The first fetch of the issue writes it (the `promote-task` skill does that with `mason show <task> --refresh`), unless the task is no longer in force. After that `mason rehash <artifact> -m "<why>"` acknowledges a change, and each record built on the promoted task, such as a plan derived from it, then needs its own `mason recheck <record> <task> -m`; the task's own `tracked_in` link needs none. `mason recheck` never acknowledges an issue change itself. Never edit `acked_fp` by hand. Workspaces that held the value as the task's `issue_fp` have it moved to the artifact by `mason sync`. A task blocked by a promoted task is released once the issue is closed, as `mason where` shows it; leave the `blocked_by` link in place as history.

## Parts and held files

- Parts belong to no initiative.
- A part's title carries its manufacturer and part number, since `mason find` searches titles and bodies.
- A design's own numbers go in its records, which link to the part: a bill-of-materials line's candidate (see below), or `mentions`.
- A part isn't attached to the session and isn't a source. Evidence comes `from` the datasheet's artifact, not the part. A design's belief about a rating cites that evidence, and the design's records `mention` the part.
- Held sheets go in `datasheets/` at the workspace root, unless the workspace's CLAUDE.md names another folder. Name each `<manufacturer>-<part or series>.pdf`, lowercase, with hyphens.
- A part's Ratings Value cells put the label before each number, as `max 9.2 V`, in one form for every record. The part type's Ratings guide line is the rule.
- The [`part-intake`](../plugins/core/skills/part-intake/SKILL.md) skill files a part and its datasheet.
- A held file is an artifact of kind `file`. It needs `path` and `sha256`. `mason validate` warns when it goes missing or changes, naming the records to re-read.
- A held file may be in a product's checkout instead of the workspace: write its `path` as `<product>:<path inside the checkout>`, such as `firmware:docs/pinout.pdf`. The product id is configured under `products` (see "Config keys and command flags"). A colon before the first `/` reads as a product: a path whose text before the colon is a valid product id is checked as that product (an unknown one warns), and any other colon there is an error.
- A product file's artifact keeps `url: ""`. Artifacts with the same `url` draw the "same url" warning, and files in one repository would share its address.
- `mason validate` also warns when a path names a product the workspace doesn't configure, and when a product's checkout can't be opened (missing, not a folder, no permission). A file it couldn't check is never reported as unchanged. Two records with one checksum are warned about only when they are in the same place: the same file in two products isn't. A changed file's warning lists the records that cite the file, leaving out evidence and other fixed records. When `products` can't be resolved from git (not a git repository, bare, a separate git dir, or git older than 2.31), relative folders are taken from the workspace root.
- Record a new file, or a revised one, with `mason rehash <artifact> -m "<why>"`. It writes evidence saying why and sets the artifact's `sha256` to the file's current checksum. Without `-m` it shows the recorded and current checksums and changes nothing. Don't compute the sum by hand.
- A revised sheet replaces the held one. Rehash it first; each part that cites it is then flagged, and is re-checked with `mason recheck <part> <artifact> -m "<why>"` once its values are re-read.

## Bills of materials

A bill of materials (BOM) is a set of lines, each a record of type `bom_line`. A line is a role the design needs filled, such as "input fuse" or "gate driver". It is part of the initiative. Make one with `mason new bom_line`.

- **A line's status is its supply:** `have` (the part is in hand), `need` (chosen, to be bought) or `decide` (not chosen yet). A new line starts at `decide`.
- **A line's `quantity`** is how many the design uses. `mason new` writes 1; a line without one shows none.
- **Candidates are the parts that might fill the role.** Each is an entry in the line's `candidates` list, with a `part` link, a status and an optional `quantity`. Its title is a one-line reason. The statuses are `candidate`, `selected` and `set_aside`. Keep set-aside parts, so the reason they were dropped isn't lost.
- **At most one candidate is `selected`.** `mason validate` warns on a second. It also warns on a candidate whose `part` points at something that isn't a part. Neither is an error.
- **Reasons that hold for any board go on the part record**, not the line. The line's body holds this design's own numbers (drops, margins, currents), and anything a one-line reason can't hold.
- **A line may say which requirement it serves** with `serves`. The link doesn't propagate, so a changed requirement doesn't flag the line. No line needs one.
- A part's `lifecycle` isn't copied onto the line. `mason show` on the line shows each candidate's part, and its status comes from the part record.
- `mason where` lists the initiative's lines under "bill of materials", each with its status. `mason show` on a line prints its quantity and its candidates, each with its status, reason and part. `mason show` on a part lists the lines that name it as a candidate.

## Margin checks

A chain is a record of the sparky pack's type `chain`: one path in series from the supply to a load, with the numbers the design relies on. `sparky margin <chain>` computes the voltage at each step and the current through it, and compares them with the ratings. Make one with `mason new chain`.

- **A chain is one path.** Its `elements` run in order: a `supply` first, then `series` elements (a contact, a cable, a fuse), then a `load` last. A branch is a separate chain. The chain's `current` is the current at full load, such as `4 A`.
- **Use worst-case values**: the maximum resistance, the maximum drop, the maximum current rating, the minimum supply voltage. A pass then holds for every part within its ratings. The check reads the label of a cited number and enforces this: the worst case is `max` for `resistance`, `drop` and `current_rating`, and `min` for `voltage`. A number labelled otherwise (`typ`, `nom`, or the wrong end) is refused and its step is not checked. A refused supply `voltage`, `resistance` or `drop` leaves every later step not checked too, since their inputs are unknown. A number with no label is used, with a warning. A number labelled twice, in one cell or across matching rows, counts as having both labels, so it is accepted when one of them is the worst case. To use a typical value on purpose, write a stated value with `source:` saying why; a label is never read for a stated value.
- **A cell's label is read by five rules**, in `packs/sparky/margin/quantity.go`, taking the first that applies: (1) a label word (`min`, `typ`, `nom`, `max`, or `minimum`, `typical`, `nominal`, `maximum`) just before the number, with an optional `.` or `:`, or alone in brackets (`max 30 mohm`, `Max. 5 A`, `Typ.: 5 V`, `(max) 5 A`); (2) a comparison sign before it (`≤ 30 mohm`); (3) a label word just after its unit, bare or alone in round or square brackets, with an optional `.` (`30 mohm max`, `30 mohm (typ.)`, `5 mohm [max]`). A bare word after a unit belongs to that number, unless it already has a label by rule 1 or 2, or a number with a unit follows the word directly: then the word labels that second number (rule 1), unless the second number has a word of its own after its unit or starts a range, and then the word stays with the first. A word is the second number's own when no number follows it directly, or the number that does has its own word in turn. A word after a comma or semicolon belongs to the number after it. So `4.5 V max 5.5 V` is no label then maximum, `4.5 V min 5.5 V max` is minimum then maximum, `4.5 V min 5 V typ 5.5 V max` is minimum, typical, maximum, `11.8 mohm typ 14.8 mohm max` is typical then maximum, `30 mohm max 2 A` is no label then maximum, and `at 4 A typ 11.8 mohm max 14.8 mohm` gives 4 A no label, 11.8 typical and 14.8 maximum; (4) the two ends of a range with the same unit and sign (`4.5 to 5.5 V`, `4.5 V - 5.5 V`, `4.5 V...5.5 V`), when neither has a label: min to the smaller magnitude and max to the other (`5.5 V - 4.5 V` is 4.5 min, 5.5 max). Ends with different signs (`-5 V to 5 V`) get no labels. A label on one end only (`4.5 to 5.5 V max`, `typ 4.5 to 5.5 V`) gives that end its label and the other none; (5) otherwise no label.
- **Part records write the label before the number** (`max 30 mohm`), in the form the part type's Ratings guide line sets; the older forms above are read too. A cell that writes each label after its number must label the last number too: `4.5 V min 5 V typ 5.5 V` is read as no label, min 5 V, typ 5.5 V.
- **Each value cites a rating row or states a source**, never both and never neither. `{value: 30 mohm, rating: Contact resistance}` cites the row of that item in the Ratings table of the element's `part`. `{value: 0.11 V, source: 16 AWG at 13 mohm/m}` states a number with where it came from, and is used as written, never compared with a part.
- **A cited row has a condition when the part gives one.** Cite it with `condition`. The design accepts it by listing it in the chain's `accepts`; a condition the chain doesn't accept is not checked.
- **Units are V, A and ohm (or Ω)**, with the prefixes m, u, µ or k. They are case-sensitive: `mV` is millivolts and `MV` isn't read.
- **Cells are read as a number then a unit, with prefixes.** `ohm`, `Ω`, `Ohms` and `mOhm` are ohms; `V`, `Vdc` and `VAC` are volts; `A`, `Adc` and `Amps` are amps. A range such as `4.5 to 5.5 V` is read, and so are `1,000` and `.5`. A cell with no value in the cited unit fails the citation, and its step is not checked.
- **The Ratings table keeps its Item, Value and Condition headings.** Cite an Item as written.
- **A drop cited from a row at another current is used as written, not scaled.** That is conservative only when the row's current is at least the chain's.
- **The result never passes by accident.** It is `pass` only when every step passes. A value that is missing, doesn't parse or doesn't match its citation makes its step not checked, and the result `not checked`. A short step makes the result `short`.
- `sparky margin <chain>` prints each step's figures and the result (a load's line shows its margin), and exits 0 only on `pass`. It reads records only: it needs no datasheet files, and no network.

## Who decides

- **Only the person who decides accepts a decision or answers a question.** An agent records its proposal with status `proposed`, lays out the options, and waits. Only that person sets `leaning` or `accepted`, with `mason status`, which records the session and actor.
- A question is settled by an accepted decision or a held belief. An agent never adds `answers` to a held belief unless the person has confirmed it.
- **Findings never decide.** A finding is prose that informs a decision or a belief. It has no edges that commit anyone to anything. If something in a finding should be relied on, draw it out as a belief backed by evidence. The one exception is a task's `covers` link: a task in force relies on the findings it covers, and the pin seals each one's revision, so a covered finding changes only through `mason revise`.
- Evidence never changes once written. A correction is new evidence.

## Commands

Run `go run ./cmd/mason --help` (or `mason --help` once installed) for the full list, and `mason <command> --help` for a command's arguments. In short:

| Command | Use it to |
|---|---|
| `new` | create a record with a fresh ID |
| `recheck` | see what changed in a link's target, or record that the link still holds (an issue or file change is acknowledged with `rehash` first) |
| `rehash` | see a held file's checksums, or an issue's change with a diff, or with `-m` acknowledge it, with the reason as evidence; the records that follow it are then flagged for `recheck` |
| `revise` | open a new revision before changing a sealed record's meaning |
| `sync` | pin links, record fingerprints, regenerate pages; a file still the bare template `mason new` wrote is left alone until first written |
| `validate` | check every record, or only the one named (`validate <record>`) |
| `find`, `show` | look a record up by words or ID; promoted tasks are read from their issues (`show --refresh` fetches now). `show` also lists a record's entries (a line's candidates), each with its own links; a link in from an entry names the record that holds it and the entry's local ID. A record that takes its status from another (a requirement from its PRD) shows `status  accepted (from prd_…)` |
| `gate` | check that a task may be planned or built: exit 0 prints an accepted task's content (a promoted task's from its issue), exit 1 says why not; it writes nothing |
| `dependents` | see what is built on a record |
| `stale`, `reopened` | see what needs a re-check, including links following a newer acknowledgement of an issue or file |
| `where` | see where an initiative stands (the session's, if you name none), with a section for each record type that has a heading, such as the bill of materials; `--refresh` asks GitHub about its promoted tasks now |
| `sparky margin` | compute a chain's voltage and current margins, from the supply to each load; exits 0 only when every step passes (the sparky pack's command, not `mason`'s) |
| `session` | name the session's initiative, or show it |

The workspace is the nearest folder, here or above, with a `.loremason/` folder; set `LOREMASON_WORKSPACE` to use another. Inside Claude Code, `mason` reads the session from `CLAUDE_CODE_SESSION_ID`; `LOREMASON_SESSION` overrides it and names the session elsewhere. So `new` attaches the findings, ideas, evidence and tasks it writes to the session's activity, and `recheck -m` and `rehash -m` the evidence they write. Name the session's initiative once with `mason session <initiative>`, or by starting one with `mason new initiative`. After that, `mason new` fills `--part-of` for questions, ideas, tasks, decisions, tech specs, PRDs, plans, BOM lines and chains, and `mason where` needs no argument. With no session, pass `--part-of` on records; a finding, idea, evidence or task is then written unattached, with a note. A requirement still needs `--part-of`. See the implementation part, section 6.

## Allowing other files beside records

`mason` reports any file in a type folder that isn't a record (`<id>.md`). A tool that keeps its own files beside records, such as a review tool's comment threads, can be allowed in `.loremason/config.yaml`:

```yaml
version: 0.0.1
allow:
  - "*.comments.json"
```

Each entry is a file name pattern, with `*`, `?` and `[...]` as in Go's `path.Match`. Matching is literal and case-sensitive: `*.JSON` doesn't match `a.json`. `allow` must be a list.

A file is skipped, and `mason` doesn't mention it, only when it is a regular file (a symlink counts as what it points to) directly in a type folder, its name matches, and its name doesn't end in `.md`. A file ending in `.md` is never skipped, whatever the pattern, so `*` can't hide a record. A top-level file in `graph/`, a folder (even one named like an allowed file) and a broken symlink are still reported, as is every other stray file.

`mason` refuses to run, naming the config file and the pattern, when a pattern is malformed, contains a `/`, or ends in `.md`.

## Config keys and command flags

`.loremason/config.yaml` holds `version`, `allow` (see above), `products`, `toolsets` and `review`. `products` maps a product id to the folder of its checkout, such as `firmware: ../firmware`. A relative folder is read from the workspace's main checkout, so a worktree finds the same folders as the main checkout does; an absolute folder is used as written. A folder can't start with `~`. A product id is lowercase letters, digits and `-`. `review: <command>` names the tool that opens a record for review. `mason show <id> --review` then prints `cd <workspace root> && <command> <id>`, ready to run in a terminal. Without the setting it says so and fails. `--review` can't be combined with `--links`.

`--links` on `show`, `where` and `find` writes each record as `[title](file:///path) (id)  type  status`, so a terminal or editor can open the file. The path is absolute, and the title and path are escaped so they can't end the link.

`issues.expiry` is how long a fetched issue is used before GitHub is asked again, a Go duration above zero such as `5m` (the default) or `1h`. `issues.fetch` is `on` (the default) or `off`; `off` stops `where`, `show`, `find` and `gate` asking GitHub. `LOREMASON_ISSUES_FETCH=on|off` wins over `issues.fetch` for one run; every command refuses any other value. A cache that can't be read is treated as empty, with a warning. With fetching off, or when GitHub can't be reached, they print the cached copy or the title the task was promoted with, with a notice. `gate` prints only a cached copy, with a note, and exits 1 when none is held.

`toolsets` maps a product id (one under `products`) to a list of entries. Each entry has `toolset` (a toolset foreman ships), `paths` (folders or files inside the product's checkout, slash-separated; `.` is the whole checkout; no `..`, no absolute path, each in clean form), an optional `commands` (by tool name, the product's own command instead of the toolset's) and an optional `fixers` (each a `name` and a `run`, run besides the toolset's) and an optional `measure` (the product's slow measurement; see below). For example:

```yaml
products:
  iot: ../iot
toolsets:
  iot:
    - toolset: go
      paths: [server]
      commands:
        test: make test
      measure: go test -tags mutate -run Mutate ./...
```

`mason toolset <product> <file>...` prints the toolset that covers the files, and each of its tools, as JSON; it refuses files that two listed toolsets cover. `mason install-toolsets` installs each toolset a product lists, and exits 1 naming each one it couldn't install. Before it installs anything it refuses a config the build would refuse, such as a command overriding a tool the toolset lacks, and names every such fault and every toolset foreman doesn't ship. `mason time-limit <limit> <command>` runs the command with sh and stops it, and the processes it started, when the limit passes; it exits 2 on a limit that isn't a duration above zero, and 1 when the command is stopped or fails.

`measure` is a command written for the whole checkout, ending in `./...` as an argument the command reads as a package pattern (not a `make` target, which would be read as a target name). The build runs it before each task's plan with `./<folder>` in place of `./...`, once on each package folder the task's change contract touches, and hands the results to the planner. A product has one, and a config is refused when it is blank or doesn't contain `./...`.

foreman ships one toolset, `go`. Its symbol producer is `foreman go-symbols ./...`, which writes the symbol table of the Go packages to stdout; its code lookup server is `gopls mcp` behind `foreman lookup`, which offers only `go_search`, `go_symbol_references`, `go_package_api` and `go_diagnostics`. Its gate runs `gofmt -l`, `go build`, `go vet`, the symbol producer and `go test`, and its fixers are `gofmt -w .` and `go mod tidy`.

An older `mason` rejects a config with the `review`, `products` or `toolsets` key, because it reads the config strictly and refuses a key it doesn't know. Install the new `mason` before setting any of them.
