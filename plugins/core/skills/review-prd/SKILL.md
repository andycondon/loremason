---
name: review-prd
description: "Review one of an initiative's PRDs, its requirements and any tech spec against the initiative's accepted decisions, through the `loremason:reviewer` agent, changing nothing. Use before a PRD is accepted, or when the user asks to review a PRD or spec. Pass the initiative slug, the PRD's ID when it has several, and for a later round its number and the previous report."
argument-hint: "<initiative slug> [<PRD ID>] [round <2 or 3> and the previous round's report]"
---

# Review a PRD

This is the spec lens on the core's `loremason:reviewer` agent: the reviewer reviews any work against its intent, and this skill adds the checks for a PRD, its requirements and a tech spec. It runs in the main session so it can refuse a round before any agent starts.

It changes no file: no record, no status, no sync. It only reads, with `mason session`, `mason where` and `mason show`, and reports. Fixing what it finds is the person's call, or another skill's.

## 1. Which round

Take the round from $ARGUMENTS: "round 2" or "round 3" with the previous round's report. With no round given, it is round 1. Keep no count yourself; the caller holds the earlier reports and passes them in.

- **Round 4 or later:** say "The cap of three review rounds is reached, so no review runs. Settle what is still open with the person." Then stop: read nothing more and start no agent.
- **Round 2 or 3 with no previous report:** say "Round <n> needs round <n - 1>'s report in the brief, so no review runs." Then stop: start no agent.
- **Round 1, 2 or 3:** go on. Round 3 is the last.

## 2. Gather the records

1. Find the initiative: the slug in $ARGUMENTS. With none, run `mason session`; if it prints an initiative, use it and say which. Otherwise ask the user for the slug, and read nothing more until they answer. Run `mason where <slug>`; it prints the initiative's ID. If it fails because no record has that slug, say no initiative has the slug `<slug>`, and stop.
2. Run `mason show <initiative ID>`. "In force" means not rejected, deprecated or superseded. From its links in, note:
   - each PRD in force;
   - each tech spec in force;
   - each requirement in force filed on the initiative itself (`part_of` the initiative, not a PRD);
   - each decision, with its status.

   From its links out, note each decision the initiative record `mentions`, with its status.
3. **No PRD in force:** say "<slug> has no PRD, so there is nothing to review. Draft one first, with the `loremason:draft-prd` skill, or by hand with `mason new prd`." Then stop: review nothing else and start no agent.

   **Which PRD to review.** A review is of one PRD: the one $ARGUMENTS names, by its ID or by words that fit only one in force; with none named, the only one in force; with several in force and none named, or words that fit more than one, list each with its ID, title and status, ask which, and read nothing more until the user answers. If the one named isn't in force, or isn't `part_of` the initiative, say so and stop. From here on, "the PRD" is that one.
4. Run `mason show <prd>`. Its links in that are `part_of` are its requirements; keep those in force. Its links out list the decisions it `mentions`, with their status. Run it on each other PRD in force too, and note its ID, its status and the decisions it `mentions`. Keep only the tech specs in force that `elaborates` the PRD or one of its requirements.
5. **The initiative's accepted decisions** are the accepted decisions `part_of` the initiative, and the accepted decisions one of its PRDs or its initiative record `mentions`, even when they are part of another initiative. A decision of the initiative that is proposed or leaning is not one of them, but goes in the brief, so a requirement resting on it can be named.
6. Note for the report:
   - **No accepted decisions:** say "<slug> has no accepted decisions, so each requirement rests on none." The review still runs.
   - **An accepted PRD:** say "<prd> is accepted. It is reviewed all the same. It is locked: a fix to it or a requirement needs `mason revise` or `mason new requirement` with `--reopen`, which puts the PRD back to proposed until you accept it again."
   - **No tech spec:** say nothing about it. A tech spec is optional, and its absence is not a finding.

## 3. Run the reviewer

Start the `loremason:reviewer` agent on Opus with this brief, and nothing about why the author made their choices: no drafting notes from this conversation, no summary of what the author meant.

- **Intent:** the PRD and its requirements, and its tech spec if it has one, are ready for the person to accept: they cover every accepted decision in the PRD's scope, commit to nothing more, and each requirement can be built and tested on its own. The reviewer changes no file.
- **What to read**, each with `mason show <id>`, the IDs from step 2:
  - the initiative record;
  - the PRD and each of its requirements in force, and the decisions each requirement `mentions`;
  - each other PRD in force, if there is one, for its scope and its list of requirements; it is not under review;
  - each requirement filed on the initiative and not under a PRD;
  - the initiative's accepted decisions, and its proposed or leaning ones, by ID and status;
  - each tech spec kept in step 2.4, if there is one, and the records it `elaborates`.

  If there are no accepted decisions, say so in the brief.
- **Round:** the round number. For rounds 2 and 3, the previous round's report, word for word.
- **Checklist**, word for word:
  1. Each accepted decision in the PRD's scope is covered by a requirement under the PRD. A decision is in its scope when the PRD `mentions` it, or when its choice is about something the PRD's scope takes in; when you can't tell, treat it as in scope. Name each such decision no requirement under the PRD covers, unless a requirement under another PRD in force does. An accepted decision outside the PRD's scope that no requirement under any PRD in force covers is not a finding: list it under a `Not covered by any PRD` note, naming the other PRD whose scope takes it in, if one does; otherwise it may belong to a later one. A requirement filed on the initiative and not under the PRD covers nothing here, since it isn't accepted with the PRD: name the decision under this item even when such a requirement states it, and the requirement under item 10.
  2. Each requirement holds one outcome. Name each requirement holding two or more, and quote each outcome.
  3. Each requirement's outcome can be tested. Name each requirement with no outcome a test could check.
  4. Each requirement lands at one build step. The build steps are the ones the PRD or the tech spec names for building the initiative, in order (a rollout, phases or stages in its body); loremason has no record type for them. Name each requirement that lands at two or more of those steps, and name the steps. If neither the PRD nor the tech spec names build steps, report this item as not checked, saying no build steps are named, and not as clean.
  5. Each term is defined in one place. Name each term defined in two or more, and quote each place.
  6. Nothing commits to more than an accepted decision says. A requirement rests on the decisions it mentions and on any accepted decision whose choice it states. Name each requirement that goes beyond its decision, the decision, and quote what goes beyond it.
  7. No requirement contradicts an accepted decision, and none contradicts or repeats a requirement under another PRD in force. Name the requirement, the decision or other requirement, and what they disagree on or both say. Between two PRDs, it is a finding here when the subject is outside this PRD's scope, or inside both scopes and the other PRD is accepted or neither is. Otherwise the other PRD is the one to change: list it under a `For another PRD` note, naming that PRD, not as a finding.
  8. No two accepted decisions conflict, where at least one is in the PRD's scope. Name both decisions, the point they conflict on, and each requirement resting on either.
  9. No requirement rests only on proposed or leaning decisions, or on none. Name the requirement and the decisions it rests on. With no accepted decisions, report each requirement as resting on none.
  10. Every requirement in the PRD's scope is taken in by it. Name each requirement filed on the initiative and under no PRD, about something the PRD's scope takes in, as not taken in by the PRD. List any other requirement filed on the initiative and under no PRD in the `Not covered by any PRD` note, not as a finding.
  11. If there is a tech spec: it contradicts no requirement and not the PRD, and uses each term the PRD or a requirement defines with the same meaning. Name the tech spec and the requirement or PRD it contradicts, or the term and both meanings. Don't report a requirement the tech spec doesn't elaborate. With no tech spec, report this item as clean and don't mention a tech spec.
- **Report:** one finding per problem. Each finding names the record (its ID) and quotes the text at fault. Leave out the Input column's reproduction; a spec finding cites the record and the checklist item instead. After the findings, give the `Not covered by any PRD` and `For another PRD` notes when they hold anything; they don't count toward the verdict. End with a verdict line: `Verdict: ready` when there are no findings, otherwise `Verdict: needs changes`.
  - **Round 2 or 3:** say which of the previous round's findings are fixed, and which are still open.
  - **Round 3:** each finding's suggested fix is the exact text to paste in, naming the record and what it replaces. Give no fix that needs further thought. Where no text can fix it, because the fix is a choice only the person can make (accepting or superseding a decision, settling two conflicting decisions, taking a requirement into the PRD), the fix names that choice, the records it touches and each option, and nothing else. Say this is the last round, and list the findings still open.

## 4. Report

Pass the reviewer's report back unchanged, after the notes from step 2.6. In round 3, end with: "This was the last review round; no fourth round runs." Don't fix anything it finds, and write no record.
