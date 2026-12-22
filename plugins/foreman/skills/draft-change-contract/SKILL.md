---
name: draft-change-contract
description: "Draft or revise an accepted task's change contract as a proposed plan (a change table of the symbols it adds, changes or removes, code examples at their paths, a test per scenario), through the `foreman:change-contract-drafter` agent, then review it. Writes no code. Use for every accepted task that changes code with symbols, however small; on a task that changes none it stops and writes nothing. Pass the task's ID, and the product id if the task names none."
argument-hint: "<task ID or issue address> [<product id>]"
---

# Draft a change contract

A change contract is what one task's change adds, changes or removes in the product's code, and what proves it: a change table with a row for each symbol, code examples each headed with the repository path it belongs at, and one test for each of the task's scenarios. It is a plan record derived from the task, proposed until the person accepts it; no other record type is used.

**Which tasks get a change contract:** exactly the tasks whose build adds, changes or removes a symbol (a named declaration in the product's code, such as a type, function, method, field, constant or variable), however small, one private function included. Neither this skill nor the drafter judges whether a contract is needed. A task that changes only skill or agent prose, docs or config changes no symbols and builds from its own text: the drafter finds that, and this skill stops (step 5). `foreman:planner` and `foreman:implementer` apply the same rule when a task is built by hand. This skill is the one home of the rule.

This skill runs in the main session, so it can refuse and ask before the drafter starts. The `foreman:change-contract-drafter` agent does the heavy reading of the product repo. Drafting writes one plan with status `proposed`, or revises the task's proposed one, and changes nothing in the product repo. Only the person accepts the plan.

## 1. Check the task

$ARGUMENTS names the task, by its record ID or its issue's address, and may name a product id. If it names no task, say "No task is named, so no change contract is drafted." and stop: write nothing and start no agent.

Run `mason gate <task>`. It reads the status from the task's record, never from the tracker, so a task that isn't accepted is refused without reaching it.
- **Exit 0:** the task is accepted, and it never had a change contract or has an accepted one that holds. Its first line gives the task's ID; what follows is its content (a promoted task's from its issue, with an `issue` line, `moved from` when the issue moved, and `note` when the content came from a cached copy).
- **Exit 1, and the message is about the task's change contract** ("has no accepted code model", "has no code model in force", "code model needs a re-check", "code model isn't pinned to it yet"; mason gate's messages call a task's change contract its code model.): the task is accepted; its message names it. Read its content with `mason show <task ID>`. For a promoted task, `show` prints the issue's content, or a line saying it couldn't be read: "the issue couldn't be found or read" means the issue was deleted or can't be found, and "shown with the title it was promoted with" means no copy of its content is held; for either, stop as for an issue that couldn't be read, below. "shown from the copy fetched …" means the content is a cached copy; note that line. The issue's address, and `moved from` when it moved, are on the task's `issue` line under "promoted" in `mason where <initiative slug>`.
- **Exit 1, any other message:** refuse, quoting it. When it says the task is `<status>, not accepted`, say: "<task> is <status>: a task needs accepting before it has a change contract." When it says the issue couldn't be read or was deleted, say so, with the reason it gives. Write no plan, start no agent and change nothing in the product repo.

**Acceptance criteria:** the content must have an `## Acceptance criteria` section holding at least one `Scenario` (or `Scenario Outline`) that isn't the template's `<one observable behaviour>` line. If not, say "<task> has no acceptance criteria, so no change contract is drafted." and stop: write no plan and start no agent.

## 2. Check the task's change contracts

From `mason show <task ID>`, its links in by `derived_from` from plans are its change contracts. "In force" means not rejected, deprecated or superseded.
- **An accepted plan:** refuse, naming it: "<task> already has an accepted change contract, <plan> (<title>)." The way forward: when `mason gate` said the change contract isn't pinned to the task yet, `mason sync`, as its message says; otherwise `loremason:recheck` on that plan's `derived_from` link to the task, which ends in "still holds", or in revising the plan, after which this skill revises it in place. Write and change no plan, and start no agent.
- **A proposed plan:** the mode is `revise <plan>`. The drafter revises that plan in place; no second plan is written.
- **A plan in force with any other status** (such as `leaning`): name it and its status, and stop: changing it is the person's call.
- **No plan in force** (none at all, or only rejected, deprecated or superseded ones): the mode is `new`. Plans out of force are left as they are.

## 3. Find the product repo

The workspace's products are under `products` in `.loremason/config.yaml`, each id with its checkout's folder. A relative folder is read from the workspace's main checkout, the folder `sh <this skill's base directory>/../build/main-checkout.sh <workspace root>` prints: the workspace's folder in the repository's main checkout, by the same rule mason resolves product folders by, or the workspace root when git gives no main checkout (not a repository, a bare repository, a separate git dir, a submodule, or git older than 2.31); an absolute one is used as written.

**A workspace inside its product's repo** (`products` is absent or empty, and the workspace root is in a git repository): that repository is the product, and its folder is what `git rev-parse --show-toplevel` prints from the workspace root; use the folder's name as the product id. Name no product and ask nothing, unless $ARGUMENTS names an id, which then goes through the rules below. When git can't give the folder, the workspace has no product: stop, saying "The workspace has no products and isn't in a git repository, so no change contract is drafted." Write no plan and start no agent.

Otherwise the product is the id $ARGUMENTS names, or the product the task names in its content. A reference to a product is `<product>:<path>`, where the path holds a `/` or ends in a file extension, such as `shop:internal/cart/cart.go` or `shop:README.md`. Plugin-qualified names (`foreman:planner`, `loremason:new-task`), fingerprints (`fp1:3a9c0e1b77d2`) and URLs (a scheme followed by `//`) aren't product references.
- **None named, or more than one:** ask the person which product the task is for, and wait for the answer. Write nothing and start no agent before it.
- **An id not under `products`:** stop, saying "<product> isn't in the workspace's products, so no change contract is drafted." Write no plan and start no agent.
- **A folder that can't be read** (missing, not a folder, or `git -C <folder> status --porcelain` fails): stop, saying "<product>'s repo couldn't be read at <folder>: <the error>." Write no plan and start no agent.

Note what `git -C <folder> status --porcelain` and `git -C <folder> rev-parse HEAD` print: drafting must leave both as they are. When the workspace root is inside the product's folder (as above, or because a product's folder is the workspace's own repo), the workspace's `.loremason/`, `graph/` and `initiatives/` folders are the workspace's, not the product's: leave their lines out of the `status` output, here and in step 5.

## 4. Run the drafter

Start the `foreman:change-contract-drafter` agent on Opus. Its brief carries:
- the task's record ID, as `mason gate` or its message gave it, and the workspace's root;
- the mode from step 2;
- the product id and its folder;
- the initiative the task is `part_of`, by its slug;
- for a promoted task, the issue's address, its `moved from` address, and any line saying its content came from a cached copy.

## 5. After the drafter

- **No symbols:** when the drafter's report is headed `### No symbols`, tell the person <task> changes no symbols, so no change contract is drafted: it builds from its own text. When the mode was `revise <plan>`, add that the proposed plan still blocks the build (`mason gate` refuses while it is proposed), and that the task builds from its own text only once the person rejects it (`mason status rejected <plan>`, their call); don't say it builds from its own text before then. Then stop: run no review, write no record, and skip steps 6 and 7.
- **A re-draft:** when the mode was `revise <plan>` and the drafter revised it, run `mason sync`, then read the plan's current revision, the last `rev` under `revisions` in its file. From `mason show <plan>`, count its links in by `about` from evidence titled `Change-contract re-draft of <plan>@r<rev>, <n>` or in the older form `Code-model re-draft of <plan>@r<rev>, <n>`, which records written before the rename carry and which count the same. Write `mason new evidence --title "Change-contract re-draft of <plan>@r<rev>, <count + 1>" --about <plan>`, and write its body once: that the plan was re-drafted by `foreman:draft-change-contract`, and what the drafter said changed. A review of the change contract counts its rounds on the plan's current revision since the latest re-draft record, so this starts the count again. This skill is the one home of that title's form: write it exactly, and change it only with the review that reads it.
- Run `mason sync` and `mason validate`, and fix what they report about the plan and the evidence record.
- Run the two `git` commands from step 3 again, leaving out the workspace's own folders as step 3 says. If either output changed, tell the person what changed in the product repo: drafting must change nothing there.

## 6. Review the change contract

Once the plan is written or revised, and before anything is handed over, run the `foreman:review-change-contract` skill on the plan, passing the product id and its folder from step 3. It checks the change table against the examples and builds the examples in a scratch clone before each round, then reviews the contract, in up to three rounds, a failed check counting as one, the drafter applying fixes between them, and ends with a hand-over. Run it too when the drafter left the plan unchanged: it refuses a fourth round on its own.

## 7. Report

Hand the contract over only now, after the review. Give the person:
- the review's hand-over, as it gave it: the plan's last round and verdict, its open findings and, after a re-draft, how many rounds earlier drafts had;
- the plan's ID, and whether it was written or revised (for a re-draft, the evidence record and the re-draft's number), or that nothing changed;
- the drafter's summary of the change table, its rows counted by operation, and the overlaps with other plans;
- each scenario the drafter couldn't name a test for, and each choice it left open;
- for a promoted task, that the content came from a cached copy, or from the issue at its new address, naming it, when it did;
- that the plan is `proposed`: the person reads it, and only they accept it, with `mason status accepted <plan>`.

## Rules

- Write only `proposed`. Never accept a plan, a task or anything else.
- Change no record but the plan the drafter writes or revises, the re-draft evidence record and the review's round records; leave a plan out of force as it is.
- Change nothing in the product repo: no edits, no commits, no builds. A workspace inside the product's repo is the one exception: its records change there, and nothing else does.
