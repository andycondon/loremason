---
name: recheck-docs
description: "Recheck a repo's docs after a change to its code: one `foreman:doc-checker` reads all the docs against the change, `foreman:doc-writer` corrects what the change made wrong, and the corrections are read again. Use when code that the docs may describe has changed, before the change merges or after."
argument-hint: "[<commits, branch or pull request>]"
---

# Recheck the docs after a change

This skill runs in the person's session, not as a fork, because it starts agents. You start them and pass on what they need. You never write or correct a page yourself, and commit nothing.

## 1. Settle the change and the pages

The request is: $ARGUMENTS

**The repo's folder** is the full path of the top level of the checkout meant, as `git rev-parse --show-toplevel` prints it from the folder the person is working in. The session can have started in another repo, or the work can be in a worktree, whose folder is then its own. When it isn't clear which repo is meant, ask and wait for the answer. Run your own commands from inside that folder.

**The change** is what the request names. The checkout has to hold the code as it is after the change. When the request names none:

- on a branch, it is everything since the branch left the default branch, with what isn't committed yet;
- on the default branch, it is what isn't committed yet or, when there is nothing, the last commit.

Say which you took. Give it to the agent as the commit to compare from. When the change touches only docs or only tests, say that there is nothing to recheck and stop.

**The pages** are `README.md`, every `.md` file that git lists under `docs/`, and any other in an area of `.loremason.yaml`'s `docs.areas`. Leave out pages that say how things were or were meant to be, such as design documents and records of decisions: they aren't about the code as it is. Count their words. Above about 100,000, tell the person how many there are and ask before you start.

## 2. Read the docs against the change

Start one `foreman:doc-checker`, on Sonnet: name the model, because the agent's own default is another. Ask for its read against a change, and give it the repo's folder, the change and the list of pages. Don't say which pages you expect to be affected.

A started agent begins in the session's folder and knows only what you pass it.

When it reports nothing, go to step 4.

## 3. Correct what it reports

A round is one correction and one read of it. Pages may be corrected at the same time.

1. Copy each reported page to a scratch folder made with `mktemp -d`.
2. For each, start `foreman:doc-writer` with its correct job: the repo's folder, the page's path and the checker's reports on that page as they stand.
3. Run `foreman docs check`. It checks the whole repo. Have the writer, given the repo's folder and the page's path, correct what the corrections broke. When the check can't run, say so and carry on.
4. Compare each page with its copy. Take the changed sentences from the page, not from what the writer says it did.
5. Start one new `foreman:doc-checker`, on Sonnet, for the corrected sentences only. Give it the repo's folder and, for each page, its path, each sentence that changed or was added as it now stands, and each reported sentence that the writer left as it was. Don't pass on why the writer left one. When the corrections only removed sentences, start none.

If it still reports something, do one more round. After two rounds, what is left goes to the person.

## 4. Tell the person

- the change that was read, and what it makes different for someone, as the checker put it;
- each page corrected, and what was wrong, or that nothing was;
- what is still disputed, giving both the checker's side and the writer's;
- what the checker couldn't settle or didn't read, and other text it named as stale, such as a command's help;
- the findings of `foreman docs check` left, or why it couldn't run;
- that the corrected pages are uncommitted and belong with the change.
