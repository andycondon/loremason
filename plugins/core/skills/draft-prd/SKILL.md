---
name: draft-prd
description: "Draft a new PRD for an initiative, or revise one it has, with its requirements, as proposed, from its accepted decisions, ideas and findings, through the `loremason:prd-drafter` agent. Use once ideation has settled and the user asks for a PRD. Pass the person's own words about the work, the initiative slug and, when the initiative already has a PRD, whether to write a new one or which one to revise."
argument-hint: "<what was said> <initiative slug> [new PRD | <PRD ID>] [<product>:<path> of design docs]"
---

# Draft a PRD

A PRD says why an initiative is done, what is in and out of it, and its requirements, each its own record. The PRD and its requirements are one document, accepted together by the person. This skill runs in the main session, so it can refuse and ask before the agent starts, and record what the person agrees to after.

An initiative can have several PRDs in force, each covering one part of it. A run works on one: it writes a new PRD and its requirements with status `proposed`, or revises a proposed PRD and its requirements in place. It leaves the initiative's other PRDs alone. Only the person accepts them. It never answers a question, never writes a design doc (how a capability works now, kept in the product repo) and changes nothing in a product repo.

## 1. Check the brief

The brief is what the person said about the work, in this conversation and in $ARGUMENTS.

- **No account of the work:** say "The brief has no account of the work, so no PRD is drafted. Say what the initiative is for, and run it again." Then stop: write nothing and start no agent.
- **No initiative slug in $ARGUMENTS:** say "The initiative slug is missing, so no PRD is drafted." Run `mason session`; if it prints an initiative, add "This session's initiative is <slug>; name it to draft its PRD." Then stop: write nothing and start no agent.

Run `mason where <slug>`; it prints the initiative's ID. If it fails because no record has that slug, say no initiative has the slug `<slug>`, and stop: write nothing.

## 2. Check what the initiative has

Run `mason show <initiative ID>`. "In force" means not rejected, deprecated or superseded (for an idea, not dropped). From its links in, note each PRD in force, each tech spec in force, each requirement in force filed on the initiative itself (`part_of` the initiative, not a PRD), each open idea, and each decision with its status. From its links out, note each decision the initiative record `mentions`, with its status. For a PRD in force, run `mason show <prd>`: its links in that are `part_of` are its requirements, and its links out list the decisions it `mentions`.

**The initiative's accepted decisions** are the accepted decisions `part_of` it, and the accepted decisions one of its PRDs or its initiative record `mentions`, even when they are part of another initiative.

**No accepted decisions:** say "<slug> has no accepted decisions, so no PRD is drafted: each requirement rests on one. Record these choices first, and accept the ones that stand:" and list the choices the brief and the initiative's open ideas hold (`mason show <idea>`), each with who weighed it and the options given. Offer to record each one the person agrees to with `loremason:record-decision`, as in step 4. Then stop: write no PRD or requirement and start no agent.

**Which PRD this run is for.** Take the first that applies:
1. **No PRD in force:** a new one.
2. **The person asked for a new PRD**, or for one covering a part of the initiative that no PRD in force covers: a new one, even when they also name another PRD to set it apart.
3. **The person named a PRD to change**, by its ID or by words that pick out only that PRD's part of the initiative (words that describe the whole initiative name none): that PRD. If it isn't in force, or isn't `part_of` this initiative, say so and stop: write nothing.
4. **Anything else:** ask. List each PRD in force with its ID, title and status, and ask whether to write a new PRD, and for which part of the initiative, or change one of these. Wait for the answer, and write nothing until it comes.

**The mode** follows from that:
- **A new PRD:** the mode is `new`. When other PRDs are in force, note each one's ID for the brief, and the part of the initiative the new one covers, in the person's words; if they didn't say which part, ask.
- **An accepted PRD, or any other in force that isn't proposed** (such as `leaning`): the mode is `accepted <prd>`. The agent writes nothing; it lists the requirements it would add or reword. An accepted PRD and its requirements are locked: `mason` refuses to change them without `--reopen`, which puts the PRD back to proposed. Whether to reopen it is the person's call, so ask once they have seen the list, saying which of its tasks are already in progress or done. When they say yes, run `mason revise <prd> --breaking --reopen` (for a PRD that isn't accepted, such as `leaning`, run `mason status proposed <prd>` instead), ask about the requirements filed on the initiative, as below, and run step 3 again in the mode `revise <prd>`. Never pass `--reopen` otherwise.
- **A proposed PRD:** the mode is `revise <prd>`. The agent revises that PRD and its requirements in place, and writes no other PRD. Each record whose meaning changes gets a breaking revision, so each tech spec that elaborates it, and each task that implements a changed requirement, is left for a re-check; a record nothing seals yet is edited in place, since nothing waits on it.

**Requirements filed on the initiative:** unless the mode is `accepted`, show the person each one (its ID and its statement), and ask, for each, whether this run's PRD takes it in or it is left where it is. Wait for the answers, and write nothing until they give them. In `accepted` mode, only note them for the report, until the person says to reopen the PRD.

## 3. Run the drafter

Start the `loremason:prd-drafter` agent on Opus. It doesn't see this conversation, so its brief carries:
- what the person said about the work, in their own words where they matter, not a summary; the choices they weighed, with the options and costs they gave, and the questions they left open, as they said them;
- the initiative slug;
- the mode from step 2;
- each other PRD in force, by ID, and, for a new PRD beside them, the part of the initiative it covers;
- which of the initiative's ideas the person drew on and which they set aside, as they said it;
- each requirement filed on the initiative, and whether the person said to take it in or leave it;
- each design doc the person named, as `<product>:<path inside the product's repo>`.

Never pass an empty brief: the agent drafts nothing without an account of the work.

## 4. Record what the person agrees to

Show the person, each with its options:
- the choices the agent reports that no accepted decision settles, including the working positions ideas hold. None of them is in the PRD.
- the open questions it reports: a point where the brief contradicts an accepted decision, and a point where two accepted decisions conflict, each naming the decisions. No requirement is written on such a point.

Record one only when the person agrees:
- a choice with `loremason:record-decision`, which writes it as `proposed`;
- a question with `loremason:capture-question`;
- when the person has already chosen something an accepted decision contradicts, a decision that supersedes or amends that one, with `loremason:record-decision`, in place of the question.

Tell each skill the initiative's slug. Each files its record under the session's initiative unless told otherwise, so run `mason session` first: when it prints another initiative, or none, the record must be filed under this one, with `--part-of <slug>`. Leave the PRD and its requirements unchanged: a requirement rests only on an accepted decision, so a newly recorded choice reaches the PRD once the person accepts it and runs this skill again.

Then run `mason sync` and `mason validate`, and fix what they report about the records the run wrote.

## 5. Report

Give the person:
- the PRD's ID, and whether it was written, revised or, when accepted, left unchanged; for an accepted one, name it, say it wasn't changed, and list the requirements the agent would add or reword and whether the person reopened it;
- each requirement written, revised or taken in, with the accepted decision it rests on;
- each requirement the new draft drops: it is unchanged, and its status is the person's to set (`mason status rejected <requirement>`, or keep it); until then it waits for a re-check against the revised PRD;
- each tech spec left for a re-check, by ID (`mason where <slug>` lists it under "needs a re-check");
- each requirement filed on the initiative that was left where it is;
- each accepted decision that no requirement under any PRD in force covers, for a later PRD or this one;
- the ideas the PRD draws on, and the open ideas it doesn't;
- each design doc read, and each not read with why;
- the open questions and choices recorded, and those the person didn't want recorded;
- that the PRD and its requirements are `proposed`: review them with `loremason:review-prd`, naming the PRD, then the person accepts them together with `mason status accepted <prd>`.

## Rules

- Write only `proposed`. Never accept a PRD, a requirement, a decision or anything else, and never answer a question.
- Change no record but this run's PRD and its requirements (none in `accepted` mode), the questions and decisions the person agreed to, and the evidence and pins `mason recheck` and `mason sync` write.
- Never write a design doc, and change nothing in a product repo.
