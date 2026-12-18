---
name: draft-tech-spec
description: "Draft an initiative's optional tech spec, status proposed, through the `loremason:tech-spec-drafter` agent: how the initiative meets its requirements, holding only what several of its tasks share, short and declarative with dense diagrams. Revises a proposed tech spec in place, and leaves an accepted one unchanged, listing what a revision would add. Use only when the user asks for a tech spec. Pass what the person said about the shared design, in their own words where they matter, the initiative slug, and any design docs to read as <product>:<path>."
argument-hint: "<what was said> <initiative slug> [<product>:<path> of design docs]"
---

# Draft a tech spec

A tech spec says how one initiative meets its requirements, and holds only what several of its tasks share. It is optional: run this only when the person asks, and nothing waits on it. This skill runs in the main session, so it can refuse, warn and ask before the agent starts, and record what the person agrees to after.

It writes one tech spec, or revises the initiative's proposed one, with status `proposed`. Only the person accepts it. It never writes a design doc (how a capability works now, kept in the product repo) and changes nothing in a product repo.

## 1. Find the initiative

Take the slug from $ARGUMENTS. With none, run `mason session`; if it prints an initiative, use it and say which. Otherwise ask the user which initiative, and read and write nothing until they answer.

Run `mason where <slug>`; it prints the initiative's ID. If it fails because no record has that slug, say no initiative has the slug `<slug>`, and stop: write nothing.

## 2. Check what the initiative has

Run `mason show <initiative ID>`. "In force" means not rejected, deprecated or superseded. From its links in, note each PRD in force and each tech spec in force, with their statuses.

1. **No PRD in force:** say "<slug> has no PRD for a tech spec to elaborate. Draft one first, with the `loremason:draft-prd` skill, or by hand with `mason new prd`." Then stop: write nothing and start no agent.
2. **A PRD in force that isn't accepted:** warn "<prd> isn't accepted yet. The tech spec is drafted as proposed, and may need rework once the PRD is accepted." Go on.
3. **Two or more tech specs in force:** name them and stop: write nothing. The person settles which one stands.
4. **An accepted tech spec, or any other in force that isn't proposed** (such as `leaning`): the mode is `accepted <tech spec>`. The agent writes nothing; it lists what would be added as a revision.
5. **A proposed tech spec:** the mode is `revise <tech spec>`. Run `mason show <tech spec>`, and note each link in marked `pinned`, such as a task `derived_from` it or evidence quoted `from` it.
   - **With any pinned link in:** the tech spec is sealed, so the change needs a revision. Before the agent starts, propose whether it is breaking, from what the person asked to change: removing or narrowing something is breaking; only adding or clarifying is non-breaking; when unsure, breaking. Name the records pinned to it, and say a breaking revision puts each task derived from it up for a re-check (`mason stale` lists them), while a non-breaking one re-pins them quietly. Wait for the person to confirm or change it, and write nothing until they do. Pass `--breaking` or `--non-breaking`, as they confirmed, with the mode.
   - **With none:** nothing seals it, so pass `no revision needed` with the mode.
6. **No tech spec in force:** the mode is `new`.

## 3. Run the drafter

Start the `loremason:tech-spec-drafter` agent on Opus. It doesn't see this conversation, so its brief carries:
- what the person said about the shared design, in their own words where they matter, not a summary; the questions they left open and the options they weighed, as they said them;
- the initiative slug;
- the mode from step 2;
- each design doc the person named, as `<product>:<path inside the product's repo>`.

Never pass an empty brief: the agent drafts nothing without an account of the design.

## 4. Record what the person agrees to

If the agent wrote nothing because the tech spec is sealed (with `no revision needed`), or because the change narrows it under `--non-breaking`, relay that, and ask the person to confirm a breaking or non-breaking revision as in step 2. Once they do, run the drafter again with that flag in the mode, and go on from here.

Show the person the agent's open questions and the choices it reports, each with its options. Don't write them into the tech spec. Record one only when the person agrees:
- a question with `loremason:capture-question`;
- a choice with `loremason:record-decision`, which writes it as `proposed`.

Tell each skill the initiative's slug. Each files its record under the session's initiative unless told otherwise, so run `mason session` first: when it prints another initiative, or none, the record must be filed under this one, with `--part-of <slug>`.

Link each one to the tech spec:
- **A tech spec written or revised:** add its ID to the tech spec's `mentions` list in the header (a new link isn't a change of meaning, so it needs no revision).
- **In `accepted` mode:** leave the tech spec unchanged, and link from the new record instead: a question with `--questions <tech spec>`, a decision with `--mentions <tech spec>`.

Then run `mason sync` and `mason validate`, and fix what they report about the tech spec.

## 5. Report

Give the person:
- the warning from step 2, if any;
- the tech spec's ID, and whether it was written, revised or, when accepted, left unchanged; for an accepted one, name it, say it wasn't changed, and list what the agent would add as a revision (`mason revise <tech spec>` opens one, if the person wants it);
- the records it elaborates;
- each design doc read, and each not read with why;
- what was left out as belonging to one task, and which task;
- the questions and decisions recorded, and those the person didn't want recorded;
- for a tech spec written or revised, that it is `proposed`: the person accepts it by setting its `status` to `accepted`, then `mason sync`.

## Rules

- Write only `proposed`. Never accept a tech spec, a decision or anything else.
- Change no record but the tech spec (none in `accepted` mode), the questions and decisions the person agreed to, and the pins `mason sync` moves on the tasks derived from the tech spec.
- Never write a design doc, and change nothing in a product repo.
