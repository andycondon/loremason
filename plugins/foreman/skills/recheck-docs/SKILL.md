---
name: recheck-docs
description: "Recheck the claims that a change to the code made doubtful: for each page `foreman docs due` lists claims of, `foreman:doc-checker` rechecks them, `foreman:doc-writer` corrects what is wrong, and the recheck is recorded. Use when code that docs pages describe has changed, or `foreman docs due` lists claims."
argument-hint: "[<page>]"
---

# Recheck the doubtful claims of docs pages

This skill runs in the person's session, not as a fork, because it starts agents. You start them and pass on what they need. You never write or correct a page yourself, never edit a claims file or have a claim dropped to shorten the list, and commit nothing.

## The request

The request is: $ARGUMENTS

A page is a `.md` file, named from the repo's top level, and its claims file is beside it, with `.claims.yaml` in place of `.md`. When the request names a page, recheck only that one. Otherwise recheck every page that has listed claims.

The session can have started in another repo, or the pages can be in a worktree, so settle the repo's folder once, before you start any agent. It is the full path of the top level of the checkout meant, as `git rev-parse --show-toplevel` prints it from the folder of the page the person named, or else from the folder they are working in. In a worktree this is the worktree's own folder. When it isn't clear which repo is meant, ask and wait for the answer. Run your own `foreman` and `git` commands from inside the repo's folder, and give page paths from that top level.

At every start of `foreman:doc-checker` and `foreman:doc-writer`, pass the repo's folder with the page's path. A started agent begins in the session's folder and knows only what you pass it.

## 1. List the doubtful claims

Run `foreman docs due`. When it lists nothing, or nothing of the page the person named, say so and stop: start no agent and record nothing.

Note how many claims it lists for each page. When a listed page no longer exists, tell the person that its claims file has to be deleted by hand, and start nothing for it.

Then do steps 2 to 4 for each of the other listed pages. Different pages may be done at the same time.

## 2. Recheck the page

Start one `foreman:doc-checker`, on Sonnet: name the model, because the agent's own default is another. Ask for its recheck and give it:

- the repo's folder and the page's path;
- the page's part of what `foreman docs due` printed: each listed sentence with the reasons under it;
- the commit to compare today's code with: the last one that changed the page's claims file, as `git log -1 --format=%H -- <claims file>` prints it. When that prints nothing, say that there is no commit.

It reads the change and the saved proofs itself. When it reports nothing, go to step 4.

## 3. Correct what it reports

A round is one correction and one read of it.

1. Copy the page to a scratch folder made with `mktemp -d`.
2. Start `foreman:doc-writer` with its correct job: the repo's folder, the page's path and the checker's numbered list as it stands.
3. Run `foreman docs check`. It checks the whole repo. Have the writer, given the repo's folder and the page's path, correct what the corrections broke on this page. When the check can't run, say so and carry on.
4. Compare the page with the copy. Take the changed sentences from the page, not from what the writer says it did.
5. Start a new `foreman:doc-checker`, on Sonnet, for the corrected sentences only. Tell it that this read follows a recheck, so it gets no claims list. Give it the repo's folder, the page's path, each sentence that changed or was added as it now stands, and each reported sentence that the writer left as it was. Don't pass on why the writer left one. Start it even when the corrections only removed sentences, so that their claims are dropped.

If it still reports something, do one more round. After two rounds, what is left goes to the person.

## 4. Finish the page and record the recheck

Run `foreman docs due`. The page is finished only when it lists none of the page's claims and nothing that a checker reported on the page is left uncorrected or disputed, so the last checker's reply reports nothing. That includes a problem in a sentence that was never listed, and something missing that the writer didn't add.

- When it still lists one whose sentence nobody disputes, start the checker of step 2 once more, on Sonnet, for the claims now listed, and correct what it reports within the two rounds. Do this once. A listed old sentence whose new wording a checker still reports is disputed, so it is no reason to do this.
- After two rounds, a disputed sentence that had a listed claim stays listed, under its old text when it was reworded. A disputed problem elsewhere on the page isn't in the list. In both cases the page isn't finished: say so.

Then record the recheck, once for each page, finished or not:

```sh
foreman docs rechecked <page> --listed <n> --changed <n> --tokens <n>
```

- **listed:** the page's claims that `foreman docs due` listed at the start.
- **changed:** those of them whose sentence was wrong or misleading, so corrected, removed or still disputed. Corrections elsewhere on the page don't count here: name them to the person.
- **tokens:** the sum of what each agent started for this page used, checkers and writers, as shown when each one ends. Never estimate it. When a count isn't shown, record nothing, and tell the person the other two numbers and why.

## 5. Tell the person

Run `foreman docs check` if you haven't run it since the last change to a page. Then tell the person, for each page:

- the three numbers, and the file they were recorded in;
- whether the page is finished;
- what was corrected, in listed sentences and elsewhere;
- what is still disputed, giving both the checker's side and the writer's;
- what the checker couldn't settle or didn't reach;
- the findings of `foreman docs check` left, or why it couldn't run;
- that the page, its claims file and the record are uncommitted and belong in one commit.
