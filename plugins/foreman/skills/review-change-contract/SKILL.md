---
name: review-change-contract
description: "Check a proposed change contract's change table against its examples and build the examples in a scratch clone, then review it with foreman's change-contract checklist (each scenario's layer, types duplicated from another plugin or the core) through the `loremason:reviewer` agent, in at most three rounds, a failed check counting as one. Use after a change contract is drafted; `foreman:draft-change-contract` starts it itself. Pass the plan's ID, and the product id and folder when known."
argument-hint: "<plan ID> [<product id> <product folder>]"
---

# Review a change contract

This is foreman's change-contract lens on the core's `loremason:reviewer` agent: the reviewer reviews any work against its intent, and this skill adds the checks for a change contract. It runs in the main session, because it starts two agents in turn: the core's `loremason:reviewer`, which reads and never writes, and `foreman:change-contract-drafter`, which applies each round's fixes. An agent can't start agents, so the loop lives here.

A round is one reviewer run. The plan's record is changed only by the drafter between rounds, and the product repo is never changed: the reviewer reproduces its claims in a clone in a scratch directory. The skill writes one evidence record per round and nothing else. It never accepts the plan; only the person does.

## 1. Check the core is installed

If `loremason:reviewer` isn't among the agents you can start, say: "The loremason core plugin isn't installed, so there's no reviewer to run. Install it with `claude plugin install loremason@loremason`." Then stop: start no agent, report no review and write no record.

## 2. Check the plan

$ARGUMENTS names the plan. If it names none, say "No change contract is named, so no review runs." and stop.

Run `mason show <plan>`. Its first line gives the record's ID, type and status.
- **Not found, or not a plan:** say so, naming what was given, and stop.
- **Derived from no task** (no link out `derived_from` to a task): say "<plan> isn't a change contract: it is derived from no task, so no review runs." and stop.
- **Status other than `proposed`:** say "Refused: <plan> is <status>. Only a proposed change contract is reviewed, so no review runs." and stop.

Each stop here starts no agent, writes no record and leaves the plan as it is.

The task is the plan's `derived_from` target; read it with `mason show <task>`, and note its initiative, the one it is `part_of`.

## 3. Count the rounds

The plan's current revision is the last `rev` under `revisions` in its file. From `mason show <plan>`, take its links in by `about` from evidence, and read each one's `observed_at` from its file's header.

- **Re-draft records** are titled `Change-contract re-draft of <plan>@r<rev>, <n>` (written by `foreman:draft-change-contract`). The latest is the one on the current revision with the latest `observed_at`.
- **Round records** are titled `Change-contract review round <n> of <plan>@r<rev>`. This skill is the one home of that title's form: write it exactly, and change it only with the count that reads it.
- **Older titles.** Records titled in the older forms `Code-model review round <n> of <plan>@r<rev>` and `Code-model re-draft of <plan>@r<rev>, <n>`, written before the rename, count the same.
- **A failed check is a round.** A round whose pre-round check failed (step 6) is a round record too, and counts as a round.
- **This draft's rounds** are the round records naming the current revision, observed after the latest re-draft record, or all of them when there is none. **Earlier drafts' rounds** are the other round records about the plan.

Hold the count as this draft's rounds. **Three or more:** say "<plan> has had three review rounds on r<rev> since its latest draft, so no fourth round runs." List the open findings of the last round, from its record's body, and stop: start no agent, write no record and leave the plan as it is. Otherwise the next round is the count plus one, and the rounds run up to round 3. For round 2 or 3, the previous round's report is the body of the latest of this draft's round records.

**Resuming in a later session** (the next round is 2 or 3): the earlier session may have ended before the drafter applied the previous round's fixes. Once steps 4 and 5 are done, and before step 6, apply them as step 8.4 says, with the previous round's report. A fix already applied is left, since the text it replaces is no longer in the plan; the drafter's report is the one the Round item names. When the previous round's report ends `Verdict: ready` or `Verdict: not reproduced`, apply nothing: those rounds start no drafter.

## 4. Find the product repo

When $ARGUMENTS gives a product id and its folder, use them. Otherwise find the product from the task by the same rules as `foreman:draft-change-contract`'s step 3, given here as it gives them:

The workspace's products are under `products` in `.loremason/config.yaml`, each id with its checkout's folder. A relative folder is read from the workspace's main checkout, the folder `sh <this skill's base directory>/../build/main-checkout.sh <workspace root>` prints: the workspace's folder in the repository's main checkout, by the same rule mason resolves product folders by, or the workspace root when git gives no main checkout (not a repository, a bare repository, a separate git dir, a submodule, or git older than 2.31); an absolute one is used as written.

**A workspace inside its product's repo** (`products` is absent or empty, and the workspace root is in a git repository): that repository is the product, and its folder is what `git rev-parse --show-toplevel` prints from the workspace root; use the folder's name as the product id. Name no product and ask nothing, unless $ARGUMENTS names an id, which then goes through the rules below.

Otherwise the product is the id $ARGUMENTS names, or the product the task names in its content. A reference to a product is `<product>:<path>`, where the path holds a `/` or ends in a file extension, such as `shop:internal/cart/cart.go` or `shop:README.md`. Plugin-qualified names (`foreman:planner`, `loremason:new-task`), fingerprints (`fp1:3a9c0e1b77d2`) and URLs (a scheme followed by `//`) aren't product references.
- **None named, or more than one:** ask the person which product the task is for, and wait for the answer. Start no agent and write nothing before it.

**The repo can't be reached** (no products and the workspace in no git repository, an id not under `products`, a folder that is missing or not a folder, or `git -C <folder> status --porcelain` failing): the review still runs, by reading alone, for one round only. Note the product and why it couldn't be reached; that round can't say the change contract is ready.

When the repo can be reached, note what `git -C <folder> status --porcelain`, `git -C <folder> branch --show-current` and `git -C <folder> rev-parse HEAD` print, leaving out the workspace's own `.loremason/`, `graph/` and `initiatives/` lines when the workspace is inside the product's folder. A review must leave all three as they are.

## 5. Gather the decisions

The task's accepted decisions are the accepted decisions the task or the plan links out to (by `mentions`, `derived_from` or any other link), and the accepted decisions `part_of` the task's initiative, from `mason show <initiative>`'s links in. Note each by ID. A fix that goes against one of them isn't applied.

## 6. Check the contract before the round

Each round starts here. When the repo couldn't be reached (step 4), skip this step and run the round as step 7 says. Otherwise:

1. **A scratch clone.** Clone the product repo (`git clone <folder> <clone>`) into a new folder in the session's scratchpad, or one made with `mktemp -d`. Change nothing outside it.
2. **The toolsets.** Read the plan's `## Change table` and `## Examples`. For each example's path, run `mason toolset <product> <path>` in the workspace root: it prints JSON whose `toolset` is the toolset's name, or null, and whose `tools` each have a `name` and a `command`. Group the paths by toolset. If a path's toolset is null, or `mason toolset` refuses it, the check can't run: note why for the hand-over, and go to step 7.
3. **Before the examples.** In the clone's root, for each toolset, run its tool named `symbols` with `sh -c` and save what it prints in a file outside the clone (the before table), then run its tool named `build` the same way. If either fails on the unchanged clone, the check can't run: note why, quoting the output, and go to step 7.
4. **Place the examples** in the clone as the form in `foreman:change-contract-drafter`'s `## Examples` rule says (a new file whole; in an existing file, declarations replaced or added and imports merged). For each remove row, delete that symbol's declaration from its package.
5. **Build the examples.** Run each toolset's `build` again. The check fails when its output names a file an example placed. Errors that name only other files (call sites that a changed signature or a removal breaks) don't fail it, but they are not a pass either: the build stopped at those files, so packages that depend on them weren't built. Mark the build check not confirmed, and note for the hand-over that those packages weren't built.
6. **Check the table against the examples.** Run each toolset's `symbols` again, saving the after table, then `mason symbols diff <before> <after>`. A row matches the symbol named `<Package>.<Name>`. The check fails for each symbol the diff shows added with no add row, removed with no remove row, with a changed signature and no change signature row, or changed only in its source with no change body or change signature row; for each add, remove or change signature row the diff doesn't show so; and for a missing section or an Operation that isn't add, change body, change signature or remove.
7. **The product repo is unchanged.** Compare the three git outputs from step 4 with what they print now; note any change for the hand-over, and undo nothing.

**Both checks pass:** go to step 7. **Either fails:** the round doesn't start and no reviewer runs. This report is the round's report:

    ## Pre-round check failed
    <which failed: the change table against the examples, the examples' build, or both>
    <each mismatch: the symbol, what the diff shows and what the table says; or the build command and the error lines naming the examples' files, quoted>
    Verdict: needs changes

Continue at step 8 with it: it is saved and counted as one of the three rounds, and goes back to the drafter like a reviewer's round.

## 7. Run a round

Note the plan file's checksum (`shasum -a 256 <plan file>`). Then start the `loremason:reviewer` agent on Opus with this brief, and nothing about why the author made their choices: no drafting notes from this conversation, no summary of what the drafter meant.

- **Intent:** the change contract is ready for the person to accept: it proves every scenario of its task with a test, its change table and examples match the existing code, and it can be built with no judgment calls left. The reviewer changes no file outside its scratch clone.
- **What to read:** the plan, with `mason show <plan>` and its file; the task, with `mason show <task>`; the task's accepted decisions from step 5, each with `mason show <id>`; the product repo at its folder, and its development guide (its CLAUDE.md says where); and the `foreman:testing-method` skill's text, word for word, for how planned tests are judged: load the skill in this session and paste it in, since the reviewer can't load a skill.
- **Where to reproduce:** clone the product repo (`git clone <folder> <clone>`) into a scratch directory: the session's scratchpad when it has one, otherwise one made with `mktemp -d`. Build, test and change code only in that clone, never in the product repo or the workspace, and say in the report where each clone was made. The clone holds the repo's last commit; say so if `git status` showed uncommitted changes.
- **When the repo can't be reached:** in What to read, leave out the product repo and its development guide, keeping the plan, the task, each decision with its `mason show` line, and the `foreman:testing-method` skill's text; instead of Where to reproduce, say: "The product repo <product> couldn't be reached at <folder>: <why>. Reproduce nothing. Review the change contract against the task and the decisions by reading alone, report no finding about the code's behaviour, say in Not checked that no claim could be reproduced, naming the repo, and that duplicated types were not checked, and end with `Verdict: not reproduced`."
- **In a run:** the round's brief carries this only when a build run started the round. The reviewer also checks that each scenario the contract proves rests on an accepted requirement, that the contract goes into nothing the PRD lists as out of scope or doesn't mention, and that it changes no public interface the PRD doesn't call for; it ends its report, before the verdict, with one line `Block: trace | scope | interface — <detail>` for the first that fails, or no Block line. By hand nothing changes.
- **Round:** the round number. For rounds 2 and 3, the previous round's report, word for word, and say which of its fixes the drafter applied and which it left, from the drafter's report (step 3's, when the previous round ran in an earlier session).
- **Checklist**, word for word:
  1. Each scenario of the task, and each row of a Scenario Outline's examples, is proven by a test the contract names. Name each scenario no test or step covers.
  2. Each scenario of the task, and each row of a Scenario Outline's examples, names in the tests table the layer that proves it: the domain, a command or one user journey. Each proven at a command or a user journey says why the domain can't prove it; one proven at the domain needs no reason, and one that no test can prove names no layer. Name each scenario whose layer is missing or is none of these three, and each whose reason for a layer above the domain is missing.
  3. Each claim the contract makes about the existing code (a type, field, function, file or behaviour it uses or changes) is true of the product repo. Cite file:line for each claim checked, and name each that isn't true.
  4. Each test the contract names would fail without its change. In the clone, write the test as the contract gives it and run it without the change; name each test that passes, and show the command and its output.
  5. The change contract holds only its change table (a row for each symbol it adds, changes or removes, giving package, name, kind and operation), its code examples, each headed with the repository path it belongs at, and its tests per scenario table. Name each diagram, each passage of prose describing a typed model, and each line of prose that a row or an example could have said.
  6. Golden output the contract adds or changes is deterministic. In the clone, generate it twice and compare; name each golden output that differs between runs.
  7. The change contract can be built with no judgment call left: every type, field, signature, file and test it needs is named, and its names agree with the schema and the code. Name each place a builder would have to choose, and the choices.
  8. The change contract follows the product repo's development guide, and the tests it plans follow the method in the `foreman:testing-method` skill, with the guide giving the repo's own departures from it. Name each departure, with the guide's file:line or the skill's section heading.
  9. No type the contract adds or changes duplicates a type in another plugin or pack, or in the core, of the product repo: one holding the same data or playing the same part under another name or package. Name each type the contract duplicates, with the file:line of the one it copies. A product with no plugins or packs and no core raises no finding here; report the item clean, saying so.
  10. No fix you give contradicts an accepted decision in the brief. Where the fix for a finding would, mark that finding and its entry under Fixes `Contradicts <decision ID>`, give no text to paste in that entry, say what they disagree on, and say the fix can't be applied without the person.
- **Report:** one finding per problem, in the findings table. A finding about the existing code names a file and line; a finding about the code's behaviour carries its reproduction from the clone. Then, under `Fixes`, one entry per finding: the plan section it changes, the text it replaces, and the exact text to paste in. Give no fix that needs further thought; where none can be given, say why. End with a verdict line: `Verdict: ready` when there are no findings and the claims were reproduced in a clone, `Verdict: not reproduced` when nothing could be reproduced, otherwise `Verdict: needs changes`.
  - **Round 2 or 3:** say which of the previous round's findings are fixed, and which are still open, a finding whose fix was flagged as contradicting a decision among them.
  - **Round 3:** say this is the last round. Each finding has a paste-in fix, or says why none can be given. List the findings still open.

## 8. After each round

1. **Check the reviewer changed nothing.** For a round whose pre-round check failed, step 6.7 has done this. Compare the plan file's checksum, and when the repo could be reached the three `git` outputs from step 4, with what they were before the round. If any changed, note what changed for the hand-over; undo nothing.
2. **Save the round.** Write `mason new evidence --title "Change-contract review round <n> of <plan>@r<rev>" --about <plan>`, with the round's number and the plan's current revision. Write its body once: the reviewer's report, or the pre-round check's report, word for word. Run `mason sync` and `mason validate`, and fix what they report about the evidence record.
3. **The verdict.** A round's verdict is the reviewer's verdict line, except that a round in a review whose repo couldn't be reached is never ready.
   - **A failed pre-round check** is a round with the verdict needs changes, so round 1 or 2 goes to 4 and then to step 6 for the next round, and round 3 hands over with the failure open and no fourth round.
   - **Ready:** hand over (step 9). No further round runs.
   - **The repo couldn't be reached:** hand over after this one round. The drafter applies none of its fixes and no next round runs, since another round could reproduce no more; its findings are listed as open for the person.
   - **Round 3, not ready:** hand over. The drafter applies none of round 3's fixes; they are listed as open for the person to apply.
   - **Round 1 or 2, not ready:** apply the fixes, below, then run the next round (step 6).
4. **Apply the fixes** (rounds 1 and 2 only, with the repo reached). Start the `foreman:change-contract-drafter` agent on Opus with the mode `fix <plan>`, the task's ID, the workspace's root, and the round's report word for word. For a pre-round check failure it edits the change table and examples until they agree and build. Otherwise it applies each paste-in fix to the plan in place, except a fix marked `Contradicts <decision ID>` and a finding with no fix, and reports which it applied and which it left. Then run `mason sync` and read the plan's last `rev` again. If it differs from the revision the round reviewed, stop: say the plan was revised during the review, so its rounds no longer count against one revision, and hand over.

## 9. Hand over

Tell the person:
- the plan's ID, and that it is `proposed`: the person reads it, and only they accept it;
- the last round's number and its verdict;
- each finding still open, from the last round's report: its fix to paste in, or why none can be given, and the decision it contradicts when it is marked so. After round 3, every finding left is open, and so is every round-3 fix, since the drafter applies none; the same holds for a round whose repo couldn't be reached;
- the evidence record of each round this run wrote;
- when the repo couldn't be reached, that no claim was reproduced, naming the product and why;
- when there is a re-draft record, how many rounds earlier drafts had;
- for a round whose pre-round check failed, that failure, open;
- when the pre-round check couldn't run, why, and that the examples weren't built or checked against the table;
- build errors noted in files the examples didn't place, with the build check not confirmed and the packages that depend on those files not built;
- anything the reviewer changed in the plan or the product repo.

Name no command for viewing or reviewing the record: those belong to the workspace, not to this skill.

## Rules

- Never accept a plan, a task or anything else.
- The reviewer changes nothing; only the drafter edits the plan, in place, between rounds. Never run `mason revise` on the plan.
- Write no record but one evidence record per round.
- Never run a fourth round on a revision since its latest re-draft, in this session or a later one.
- A pre-round check failure is a round: it counts toward the three, and no fourth round runs after it.
