---
name: review-change-contract
description: "Review a proposed code model against foreman's code-model checklist, which includes each scenario's layer and types duplicated from another plugin or core, through the `loremason:reviewer` agent, in at most three rounds. Use after a code model is drafted; `foreman:draft-change-contract` starts it itself. Pass the plan's ID, and the product id and folder when known."
argument-hint: "<plan ID> [<product id> <product folder>]"
---

# Review a code model

This is foreman's code-model lens on the core's `loremason:reviewer` agent: the reviewer reviews any work against its intent, and this skill adds the checks for a code model. It runs in the main session, because it starts two agents in turn: the core's `loremason:reviewer`, which reads and never writes, and `foreman:change-contract-drafter`, which applies each round's fixes. An agent can't start agents, so the loop lives here.

A round is one reviewer run. The plan's record is changed only by the drafter between rounds, and the product repo is never changed: the reviewer reproduces its claims in a clone in a scratch directory. The skill writes one evidence record per round and nothing else. It never accepts the plan; only the person does.

## 1. Check the core is installed

If `loremason:reviewer` isn't among the agents you can start, say: "The loremason core plugin isn't installed, so there's no reviewer to run. Install it with `claude plugin install loremason@loremason`." Then stop: start no agent, report no review and write no record.

## 2. Check the plan

$ARGUMENTS names the plan. If it names none, say "No code model is named, so no review runs." and stop.

Run `mason show <plan>`. Its first line gives the record's ID, type and status.
- **Not found, or not a plan:** say so, naming what was given, and stop.
- **Derived from no task** (no link out `derived_from` to a task): say "<plan> isn't a code model: it is derived from no task, so no review runs." and stop.
- **Status other than `proposed`:** say "Refused: <plan> is <status>. Only a proposed code model is reviewed, so no review runs." and stop.

Each stop here starts no agent, writes no record and leaves the plan as it is.

The task is the plan's `derived_from` target; read it with `mason show <task>`, and note its initiative, the one it is `part_of`.

## 3. Count the rounds

The plan's current revision is the last `rev` under `revisions` in its file. From `mason show <plan>`, take its links in by `about` from evidence, and read each one's `observed_at` from its file's header.

- **Re-draft records** are titled `Code-model re-draft of <plan>@r<rev>, <n>` (written by `foreman:draft-change-contract`). The latest is the one on the current revision with the latest `observed_at`.
- **Round records** are titled `Code-model review round <n> of <plan>@r<rev>`. This skill is the one home of that title's form: write it exactly, and change it only with the count that reads it.
- **This draft's rounds** are the round records naming the current revision, observed after the latest re-draft record, or all of them when there is none. **Earlier drafts' rounds** are the other round records about the plan.

Hold the count as this draft's rounds. **Three or more:** say "<plan> has had three review rounds on r<rev> since its latest draft, so no fourth round runs." List the open findings of the last round, from its record's body, and stop: start no agent, write no record and leave the plan as it is. Otherwise the next round is the count plus one, and the rounds run up to round 3. For round 2 or 3, the previous round's report is the body of the latest of this draft's round records.

**Resuming in a later session** (the next round is 2 or 3): the earlier session may have ended before the drafter applied the previous round's fixes. Once steps 4 and 5 are done, and before step 6, apply them as step 7.4 says, with the previous round's report. A fix already applied is left, since the text it replaces is no longer in the plan; the drafter's report is the one the Round item names. When the previous round's report ends `Verdict: ready` or `Verdict: not reproduced`, apply nothing: those rounds start no drafter.

## 4. Find the product repo

When $ARGUMENTS gives a product id and its folder, use them. Otherwise find the product from the task by the same rules as `foreman:draft-change-contract`'s step 3, given here as it gives them:

The workspace's products are under `products` in `.loremason/config.yaml`, each id with its checkout's folder. A relative folder is read from the workspace's main checkout (the parent of the folder `git rev-parse --path-format=absolute --git-common-dir` prints), or from the workspace root when git can't give it; an absolute one is used as written.

**A workspace inside its product's repo** (`products` is absent or empty, and the workspace root is in a git repository): that repository is the product, and its folder is what `git rev-parse --show-toplevel` prints from the workspace root; use the folder's name as the product id. Name no product and ask nothing, unless $ARGUMENTS names an id, which then goes through the rules below.

Otherwise the product is the id $ARGUMENTS names, or the product the task names in its content. A reference to a product is `<product>:<path>`, where the path holds a `/` or ends in a file extension, such as `shop:internal/cart/cart.go` or `shop:README.md`. Plugin-qualified names (`foreman:planner`, `loremason:new-task`), fingerprints (`fp1:3a9c0e1b77d2`) and URLs (a scheme followed by `//`) aren't product references.
- **None named, or more than one:** ask the person which product the task is for, and wait for the answer. Start no agent and write nothing before it.

**The repo can't be reached** (no products and the workspace in no git repository, an id not under `products`, a folder that is missing or not a folder, or `git -C <folder> status --porcelain` failing): the review still runs, by reading alone, for one round only. Note the product and why it couldn't be reached; that round can't say the model is ready.

When the repo can be reached, note what `git -C <folder> status --porcelain`, `git -C <folder> branch --show-current` and `git -C <folder> rev-parse HEAD` print, leaving out the workspace's own `.loremason/`, `graph/` and `initiatives/` lines when the workspace is inside the product's folder. A review must leave all three as they are.

## 5. Gather the decisions

The task's accepted decisions are the accepted decisions the task or the plan links out to (by `mentions`, `derived_from` or any other link), and the accepted decisions `part_of` the task's initiative, from `mason show <initiative>`'s links in. Note each by ID. A fix that goes against one of them isn't applied.

## 6. Run a round

Note the plan file's checksum (`shasum -a 256 <plan file>`). Then start the `loremason:reviewer` agent on Opus with this brief, and nothing about why the author made their choices: no drafting notes from this conversation, no summary of what the drafter meant.

- **Intent:** the code model is ready for the person to accept: it proves every scenario of its task with a test, matches the existing code, and can be built step by step with no judgment calls left. The reviewer changes no file outside its scratch clone.
- **What to read:** the plan, with `mason show <plan>` and its file; the task, with `mason show <task>`; the task's accepted decisions from step 5, each with `mason show <id>`; the product repo at its folder, and its development guide (its CLAUDE.md says where); and the `foreman:testing-method` skill's text, word for word, for how planned tests are judged: load the skill in this session and paste it in, since the reviewer can't load a skill.
- **Where to reproduce:** clone the product repo (`git clone <folder> <clone>`) into a scratch directory: the session's scratchpad when it has one, otherwise one made with `mktemp -d`. Build, test and change code only in that clone, never in the product repo or the workspace, and say in the report where each clone was made. The clone holds the repo's last commit; say so if `git status` showed uncommitted changes.
- **When the repo can't be reached:** in What to read, leave out the product repo and its development guide, keeping the plan, the task, each decision with its `mason show` line, and the `foreman:testing-method` skill's text; instead of Where to reproduce, say: "The product repo <product> couldn't be reached at <folder>: <why>. Reproduce nothing. Review the model against the task and the decisions by reading alone, report no finding about the code's behaviour, say in Not checked that no claim could be reproduced, naming the repo, and that duplicated types were not checked, and end with `Verdict: not reproduced`."
- **Round:** the round number. For rounds 2 and 3, the previous round's report, word for word, and say which of its fixes the drafter applied and which it left, from the drafter's report (step 3's, when the previous round ran in an earlier session).
- **Checklist**, word for word:
  1. Each scenario of the task, and each row of a Scenario Outline's examples, is proven by a test the model names. Name each scenario no test or step covers.
  2. Each scenario of the task, and each row of a Scenario Outline's examples, names in the tests table the layer that proves it: the domain, a command or one user journey. Each proven at a command or a user journey says why the domain can't prove it; one proven at the domain needs no reason, and one that no test can prove names no layer. Name each scenario whose layer is missing or is none of these three, and each whose reason for a layer above the domain is missing.
  3. Each claim the model makes about the existing code (a type, field, function, file or behaviour it uses or changes) is true of the product repo. Cite file:line for each claim checked, and name each that isn't true.
  4. Each test the model names would fail without its change. In the clone, write the test as the model gives it and run it without the change; name each test that passes, and show the command and its output.
  5. Each step of the model, in its order of steps or commits, compiles and leaves the test suite passing. In the clone, make the steps in order and, after each, build and run the suite; name the step that fails and quote the failing output. If the model names no steps or commit order, report this item as not checked, saying the model names no steps, and not as clean.
  6. Golden output the model adds or changes is deterministic. In the clone, generate it twice and compare; name each golden output that differs between runs.
  7. The model can be built with no judgment call left: every type, field, signature, file and test it needs is named, and its names agree with the schema and the code. Name each place a builder would have to choose, and the choices.
  8. The model follows the product repo's development guide, and the tests it plans follow the method in the `foreman:testing-method` skill, with the guide giving the repo's own departures from it. Name each departure, with the guide's file:line or the skill's section heading.
  9. No type the model adds or changes duplicates a type in another plugin or pack, or in the core, of the product repo: one holding the same data or playing the same part under another name or package. Name each type the model duplicates, with the file:line of the one it copies. A product with no plugins or packs and no core raises no finding here; report the item clean, saying so.
  10. No fix you give contradicts an accepted decision in the brief. Where the fix for a finding would, mark that finding and its entry under Fixes `Contradicts <decision ID>`, give no text to paste in that entry, say what they disagree on, and say the fix can't be applied without the person.
- **Report:** one finding per problem, in the findings table. A finding about the existing code names a file and line; a finding about the code's behaviour carries its reproduction from the clone. Then, under `Fixes`, one entry per finding: the plan section it changes, the text it replaces, and the exact text to paste in. Give no fix that needs further thought; where none can be given, say why. End with a verdict line: `Verdict: ready` when there are no findings and the claims were reproduced in a clone, `Verdict: not reproduced` when nothing could be reproduced, otherwise `Verdict: needs changes`.
  - **Round 2 or 3:** say which of the previous round's findings are fixed, and which are still open, a finding whose fix was flagged as contradicting a decision among them.
  - **Round 3:** say this is the last round. Each finding has a paste-in fix, or says why none can be given. List the findings still open.

## 7. After each round

1. **Check the reviewer changed nothing.** Compare the plan file's checksum, and when the repo could be reached the three `git` outputs from step 4, with what they were before the round. If any changed, note what changed for the hand-over; undo nothing.
2. **Save the round.** Write `mason new evidence --title "Code-model review round <n> of <plan>@r<rev>" --about <plan>`, with the round's number and the plan's current revision. Write its body once: the reviewer's report, word for word. Run `mason sync` and `mason validate`, and fix what they report about the evidence record.
3. **The verdict.** A round's verdict is the reviewer's verdict line, except that a round in a review whose repo couldn't be reached is never ready.
   - **Ready:** hand over (step 8). No further round runs.
   - **The repo couldn't be reached:** hand over after this one round. The drafter applies none of its fixes and no next round runs, since another round could reproduce no more; its findings are listed as open for the person.
   - **Round 3, not ready:** hand over. The drafter applies none of round 3's fixes; they are listed as open for the person to apply.
   - **Round 1 or 2, not ready:** apply the fixes, below, then run the next round (step 6).
4. **Apply the fixes** (rounds 1 and 2 only, with the repo reached). Start the `foreman:change-contract-drafter` agent on Opus with the mode `fix <plan>`, the task's ID, the workspace's root, and the round's report word for word. It applies each paste-in fix to the plan in place, except a fix marked `Contradicts <decision ID>` and a finding with no fix, and reports which it applied and which it left. Then run `mason sync` and read the plan's last `rev` again. If it differs from the revision the round reviewed, stop: say the plan was revised during the review, so its rounds no longer count against one revision, and hand over.

## 8. Hand over

Tell the person:
- the plan's ID, and that it is `proposed`: the person reads it, and only they accept it;
- the last round's number and its verdict;
- each finding still open, from the last round's report: its fix to paste in, or why none can be given, and the decision it contradicts when it is marked so. After round 3, every finding left is open, and so is every round-3 fix, since the drafter applies none; the same holds for a round whose repo couldn't be reached;
- the evidence record of each round this run wrote;
- when the repo couldn't be reached, that no claim was reproduced, naming the product and why;
- when there is a re-draft record, how many rounds earlier drafts had;
- anything the reviewer changed in the plan or the product repo.

Name no command for viewing or reviewing the record: those belong to the workspace, not to this skill.

## Rules

- Never accept a plan, a task or anything else.
- The reviewer changes nothing; only the drafter edits the plan, in place, between rounds. Never run `mason revise` on the plan.
- Write no record but one evidence record per round.
- Never run a fourth round on a revision since its latest re-draft, in this session or a later one.
