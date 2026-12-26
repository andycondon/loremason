# How loremason notices something is out of date

## What it is

A task is written to meet a requirement, and a plan is written to carry out the task. If the requirement changes later, the task and the plan may be wrong, but nothing about them looks different.

loremason keeps a project's records (its requirements, tasks, plans and so on) as markdown files that link to each other. Work links to what it was built on, and the link records which version that was. loremason compares that version with the current one, so that it can list the work based on an old version.

## How to use it

```text
mason stale
```

This lists the links that need another look, and why. `mason where <initiative>` shows the same thing for the records in one initiative, along with the rest of its status.

You have to ask. Neither `mason sync`, which you run after editing records, nor `mason validate`, which checks them for errors, shows this list.

To work through the list, ask Claude to re-check it, using the `loremason:recheck` skill.

## How it works

The example project in loremason's tests is about a program called `validate`, which checks the files in a folder and crashes on some of them. The PRD (product requirements document) says that `validate` should always finish. It has one requirement, that unreadable files are reported clearly. There is a task to do that, and a plan for the task:

```mermaid
flowchart RL
  req["<b>Requirement</b><br/>validate reports<br/>unreadable files clearly"]
  prd["<b>PRD</b><br/>A validate that<br/>never crashes"]
  task["<b>Task</b><br/>Report unreadable<br/>files clearly"]
  plan["<b>Plan</b><br/>for the task"]
  req -->|part of| prd
  task -->|implements| req
  plan -->|derived from| task
```

Each arrow is a link. When the record it points to changes, the record it starts from needs another look. A few other links work this way too, such as the one from a plan's step to its plan.

Most kinds of link don't. If a task `mentions` a decision, that's a note for the reader, and revising the decision won't flag the task. No link carries a change out of a decision, so when one is revised, you have to work out for yourself what it affects. If it's replaced instead, and you mark the old one as `superseded`, `mason validate` warns about a task or requirement when all the decisions it mentions have been replaced.

### Remembering which version you built on

When you write one of the links that carry changes, you only write an ID:

```yaml
implements: [req_5txk3a]
```

The next time `mason sync` runs, it adds the version:

```yaml
implements:
  - {to: req_5txk3a, rev: 1, fp: "fp1:c104a2d8d99e"}
```

This is called *pinning* the link. `rev` is the requirement's revision when the link was pinned, and `fp` is a *fingerprint*, a short code calculated from its text. Different text gives a different code.

To find what's out of date, loremason goes through the links and compares the pin with the target as it is now. If the revision or the fingerprint is different, the link is *stale*. `mason stale` leaves out work that is no longer in force, such as a rejected task.

A fingerprint covers the parts of a record that carry its meaning. For a requirement that's one field, its statement. For a task it's the title and the whole body. Trailing spaces and extra blank lines are ignored, but re-wrapping a paragraph counts as a change. The fingerprint can't tell a typo from a change of plan.

### Changing a requirement

Suppose we decide that `validate` should also repeat the list of unreadable files at the end, where people will see it.

You could open the file and edit the statement. No command stops you, but `mason validate` will report an error next time it runs, because a task is pinned to the old text. Once a link like this one is pinned to a revision, that revision is *sealed*. Its text is supposed to stay as it was, so that a pin to revision 1 always means the same thing.

The proper way is to open a new revision first:

```text
mason revise req_5txk3a --breaking --reopen
```

Then you edit the statement and run `mason sync`. Revision 1 keeps its old wording in the requirement's file. For longer records, such as tasks and PRDs, the file keeps only the git commit that holds the old text, so commit before you revise.

`--reopen` is needed because the requirement belongs to an accepted PRD, which is locked. It puts the PRD back to proposed, to be accepted again with `mason status accepted prd_4e8gam`. Agents are told to use `--reopen` only when a person asked for the change.

`--breaking` says that work built on the old version needs another look. The alternative is `--non-breaking`, for a change that only adds or clarifies something. With that, `mason sync` moves the pins to the new revision and nobody is asked to look. loremason doesn't check that you chose the right one. Agents are told to choose breaking when they aren't sure.

### Seeing what it affects

The task is now in the `mason stale` list. Once the PRD is accepted again, its entry reads (shortened):

```text
req_5txk3a  requirement  accepted  Unreadable files are reported clearly  r2
  implements  task_9w4hzd  task  accepted  Report unreadable files clearly  pinned r1  (stale)
```

The plan isn't listed, because the task it was made from is still the same. `mason dependents req_5txk3a` lists everything further down.

### Looking again

`mason recheck` shows what changed:

```text
$ mason recheck task_9w4hzd req_5txk3a
task_9w4hzd implements req_5txk3a: stale, pinned r1, now r2 (breaking)
  r1 statement: validate reports unreadable files clearly
  r2 statement: validate reports unreadable files clearly, and lists them again at the end
```

A person or an agent now has to read the task and decide whether it's still right. Here it isn't, since the task says nothing about a list at the end. So the agent revises the task the same way, with `mason revise task_9w4hzd --breaking`, an edit and `mason sync`. That doesn't move the task's own pin, so the agent then records that the change has been dealt with:

```text
mason recheck task_9w4hzd req_5txk3a -m "Revised in r2 to list the files at the end."
```

This moves the task's pin to revision 2 of the requirement and saves the reason as an evidence record, which the pin links to. Run `mason sync` again afterwards.

Because the task has a new breaking revision, the plan is now stale too, and it gets the same treatment. If its steps already cover the new list, nothing in it has to change. The agent uses `mason recheck` to record that it still holds, and why, and the plan's pin moves.

The plan wasn't revised, so anything built on it is left alone. A change travels one link at a time, and stops at the first record that doesn't need revising.

Revising a task that's already `done` leaves it `done`. After the re-checks, nothing lists the change as unbuilt, so set the task back with `mason progress todo task_9w4hzd`.

If an accepted decision needs revising, agents are told to draft the change and show it to the person who decided.

### Before anything is built

Until someone re-checks the plan, it may not fit the revised task. `mason gate` refuses a task in that state (the message is one line, wrapped here):

```text
$ mason gate task_9w4hzd
mason: task_9w4hzd (Report unreadable files clearly)'s code model needs a re-check:
plan_k2x8wd derived_from task_9w4hzd (stale); run loremason:recheck on that link
```

"Code model" is the gate's name for the task's plan. foreman, the plugin that plans and builds tasks, tells the agent that writes the code to run `mason gate` first, and to stop if it refuses. No program makes the agent do it.

The gate checks that the task is accepted and, if it has ever had a plan, that an accepted plan is up to date with it. It doesn't look at the task's own links, such as the one to its requirement. If the requirement has changed and nobody has revised the task yet, the gate lets the task through, and only `mason stale` or `mason where` will show it.

Nor does the gate check that you've accepted the new text of a revised task or plan. The status stays `accepted`, so read the text before it's built.

### When something is withdrawn

Sometimes a record is dropped instead of revised. A task can be replaced by another, or a PRD rejected along with its requirements. `mason stale` lists links to such a record too, saying for example `rests on req_5txk3a, which is rejected`.

`mason recheck` refuses "it still holds" for these. Remove the link, or point it at whatever took the record's place.

### When the source is outside the graph

Some records describe something kept elsewhere. A part record takes its numbers from a datasheet, and a task can live in a GitHub issue.

These work in two stages. At first, replacing your datasheet file gets a warning from `mason validate`, and a changed issue shows in `mason where`. You confirm that you've seen the new version with `mason rehash <artifact> -m "<why>"`, where the artifact is the record that points to the file or issue. After that, the records that follow it, such as the part or the task's plan, show up in `mason stale`.

### Beliefs and evidence

Evidence can make work doubtful too. You can record a *belief*, such as "validate doesn't handle non-UTF-8 input", list the evidence for it, and link a task or decision to it with `relies_on`.

Those links are pinned like the others, and they also react to evidence that weakens the belief's support. In the example, someone recorded that one of the test files was damaged, which undermines the earlier evidence. So `mason stale` lists the task and a decision that rely on the belief, even though the belief's text hasn't changed. You can answer "it still holds" here, and the link is clear until newer evidence weakens the support again.

Evidence that disputes the belief itself only gets the belief a warning from `mason validate`. If the belief turns out to be wrong, you set its status to `incorrect` in the file. `mason reopened` and `mason stale` then list the work that relied on it.

### What it can't tell you

loremason takes people and agents at their word. `mason recheck` insists on a reason for "it still holds", but doesn't judge it. If the reason says the record was revised, nothing checks that it was. Agents are told to read the record against the change before they answer, and to treat it as needing a change when they aren't sure.

The check can also be skipped. If someone deletes the version from a stale link, the next `mason sync` pins it to the current one and it leaves the list, with no reason recorded. Agents are told never to do this.

loremason knows only about links someone wrote. If a task depends on a requirement and doesn't link to it, a change to that requirement won't flag the task.

## Where to look in the code

Start with `Concerns` in `internal/graph/graph.go`. It decides whether a link needs another look, and why. `internal/fingerprint` calculates fingerprints, and `internal/pinning` has what `sync`, `revise`, `recheck` and `rehash` do to the files. `cmd/mason/gate.go` is the gate. `schema/types.yaml` lists the links for the record types, and marks the ones that carry changes with `propagates: true` or, for a part's datasheets, `watches: true`. The example is in `testdata/worked-example`.
