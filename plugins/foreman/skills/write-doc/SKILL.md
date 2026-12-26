---
name: write-doc
description: "Write a docs page, or fully check one that exists: `foreman:doc-writer` writes it, `foreman docs check` runs on it, and `foreman:doc-checker` checks what it says against the code and saves its claims. Use when the person asks for a docs page to be written or changed, or doubts that a page is true and wants it checked."
argument-hint: "<page> <what it should say> | check <page>"
---

# Write or check a docs page

This skill runs in the person's session, not as a fork, because it starts agents one after another. You start them and pass on what they need. You never write or correct the page yourself, never edit its claims file, and commit nothing.

## The request

The request is: $ARGUMENTS

A page is a `.md` file, named from the repo's top level. The session can have started in another repo, or the page can be in a worktree, so settle the repo's folder once, before you start any agent. It is the full path of the top level of the checkout that holds the page, as `git rev-parse --show-toplevel` prints it from the folder the page is in. For a page that doesn't exist yet, run it from the nearest folder above the page that does exist. In a worktree this is the worktree's own folder. From here on, give the page's path from that top level. Run your own `foreman docs check` and `foreman docs due` from inside the repo's folder, and copy and compare the page there.

At every start of `foreman:doc-writer` and `foreman:doc-checker`, pass the repo's folder with the page's path. A started agent begins in the session's folder and knows only what you pass it.

- **Full check alone:** `check <page>`, or words such as "fully check <page>". A page that exists, named with no request to change it, is treated the same way. Do steps 3 to 5, and start no writer unless the check finds something wrong.
- **A page to write:** anything else. Do steps 2 to 5.
- **Several pages:** do steps 2 to 4 for each, then [read them together](#several-pages) before step 5.
- **No page can be told from the request, or it leaves open which repo is meant:** ask which page, in which repo, and wait for the answer.

## 2. Write the page

1. Start `foreman:doc-writer` with its write job: the repo's folder, the page's path, what the person said they want from it, in their own words, and its kind if they named one.
2. Run `foreman docs check`. It checks the whole repo. Have `foreman:doc-writer`, with its correct job, given the repo's folder and the page's path, correct what it finds on this page, and run it again. Do this at most twice. Note the findings on other pages for your report, and have nobody correct them.

When the check can't run, because the repo has no `.loremason.yaml` or a tool it needs isn't installed, say so and carry on. A warning that nobody has recorded following a runbook is for the person: neither you nor an agent adds that date.

## 3. Check the page

Start one `foreman:doc-checker`, on Opus, for a full check, however long the page is. Give it the repo's folder, the page's path and nothing the writer said: no notes, questions, doubts or reasons.

Keep the path of the claims list its reply gives. When it reports nothing wrong or missing, go to step 5.

## 4. Correct what it reports

A round is one correction and one read of it.

1. Copy the page to a scratch folder made with `mktemp -d`.
2. Start `foreman:doc-writer` with its correct job: the repo's folder, the page's path and the checker's numbered list as it stands.
3. Run `foreman docs check` again, and have the writer, given the repo's folder and the page's path, correct what the corrections broke on this page.
4. Compare the page with the copy. Take the changed sentences from the page, not from what the writer says it did.
5. Start a new `foreman:doc-checker`, on Opus, for the corrected sentences only. Give it the repo's folder, the page's path, each sentence that changed or was added as it now stands, each reported sentence that the writer left as it was, and the path of the claims list. Don't pass on why the writer left one. Start it even when the corrections only removed sentences, so that the claims are saved for the page as it now is.

When its reply gives a new claims list, that is the one to keep. If it still reports something, do one more round. After two rounds, what is left goes to the person.

## Several pages

Pages that are each right can still contradict each other, use one word for two things or promise what another page doesn't say. A check of one page can't see that.

1. When every page has been corrected, start one new `foreman:doc-checker`, on Opus, to read the set. Give it the repo's folder and the paths of the README, the pages written and the pages of the same kinds they link to or that link to them.
2. Pass each report to `foreman:doc-writer`, with its correct job, for the page that needs the change. When a report is a choice between two names or two setups, choose the one the README uses, and give every writer the same one.
3. Have the sentences that changed read as in step 4, one round for each page.

## 5. End

Run `foreman docs due`. It should list none of this page's claims; when it lists one, the claims aren't saved for the page as it now is.

Tell the person:

- the page and its claims file, both uncommitted;
- what was corrected;
- what is still wrong, missing or disputed, giving both the checker's side and the writer's;
- what the checker couldn't settle or didn't reach;
- whether the claims were saved;
- the findings of `foreman docs check` left on this page or others, or why it couldn't run;
- for several pages, what reading them together found, and what was left;
- for a page that was written, the kind the writer gave it, the claims it was least sure of and the mistakes it saw elsewhere.

Never call a page fully checked when a checker stopped early or the claims weren't saved. Say which it was, and offer another full check.
