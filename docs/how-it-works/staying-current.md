# How loremason notices something is out of date

## What it is

A task is written to meet a requirement, and a plan is written to carry out the task. If the requirement changes later, the task and the plan may be wrong, but nothing about them looks different.

loremason records what was built on what, and which version it was built on. When something changes, it can list the work that was based on the old version, so that somebody can go back and look at it.

## How to use it

```text
mason stale
```

This lists what needs another look. `mason where <initiative>` shows the same thing for a single initiative, along with the rest of its status.

Nothing runs these for you. You find out when you ask, or when an agent does. The one place where loremason steps in by itself is just before building, which is covered below.

To work through the list, ask Claude to re-check it. That uses the `loremason:recheck` skill.

## How it works

We'll use the example project that comes with loremason's tests. It has a program called `validate`, which checks a folder of files and used to crash on some of them. Its PRD (product requirements document) says it should always finish. One of its requirements is that unreadable files are reported clearly, and there is a task to do that and a plan for the task:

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

An arrow means that a change at its tip is a reason to look again at its tail. These are the links that carry most changes in practice.

Most links between records don't work this way. If a task `mentions` a decision, that's a note for the reader, and revising the decision won't flag the task. Decisions are worth remembering here, because no link carries a change out of one. If a decision changes, you have to work out for yourself what it affects.

### Remembering which version you built on

When you write a link, you only write an ID:

```yaml
implements: [req_5txk3a]
```

The next time `mason sync` runs, it adds the version:

```yaml
implements:
  - {to: req_5txk3a, rev: 1, fp: "fp1:c104a2d8d99e"}
```

This is called *pinning* the link. `rev` is the requirement's current revision. `fp` is a *fingerprint*, a short code calculated from the text of the requirement. Different text gives a different code.

To find what's out of date, loremason goes through the links and compares the pin with the target as it is now. If the revision or the fingerprint is different, the link is *stale*. It works this out from the files when you ask, so there's no separate list of flags to keep up to date.

A fingerprint covers the parts of a record that carry its meaning. For a requirement that's a single field, its statement. For a task it's the title and the whole body. Blank lines at the end or trailing spaces make no difference, but almost anything else does, including moving a line break. It's a comparison of text, and it can't tell a typo from a change of plan.

### Changing a requirement

Suppose we decide that `validate` should also repeat the list of unreadable files at the end, where people will see it.

You could open the file and edit the statement. Nothing stops you, but `mason validate` will report an error the next time it runs, because a task is pinned to the old text. Once something is pinned to a revision, that revision is *sealed*. Its text is supposed to stay as it was, so that a pin to revision 1 always means the same thing. Accepting a PRD seals its requirements as well.

The proper way is to open a new revision first:

```text
mason revise req_5txk3a --breaking --reopen
```

Then you edit the statement and run `mason sync`. Revision 1 keeps its old wording in the file. For longer records such as tasks and PRDs, it keeps the git commit where the old text can be found.

`--reopen` is there because the PRD was accepted. An accepted PRD is locked along with its requirements, and `revise` refuses without that flag. Using it puts the PRD back to proposed, so you have to accept it again.

`--breaking` says that work built on the old version needs another look. The alternative is `--non-breaking`, for a change that only adds or clarifies something. In that case `mason sync` moves the pins to the new revision and nobody is asked to look. loremason takes your word for which one it is. If you call a real change non-breaking, it will go unnoticed.

### Seeing what it affects

Now `mason stale` has something to say (shortened here):

```text
req_5txk3a  requirement  accepted  Unreadable files are reported clearly  r2
  implements  task_9w4hzd  task  accepted  Report unreadable files clearly  pinned r1  (stale)
```

The task was written for revision 1, and the requirement is at revision 2. The plan isn't listed. It was made from the task, and the task is still the same.

### Looking again

`mason recheck` shows what changed:

```text
$ mason recheck task_9w4hzd req_5txk3a
task_9w4hzd implements req_5txk3a: stale, pinned r1, now r2 (breaking)
  r1 statement: validate reports unreadable files clearly
  r2 statement: validate reports unreadable files clearly, and lists them again at the end
```

Somebody, usually an agent, now has to read the task and decide whether it's still right. Here it isn't, since the task says nothing about a list at the end. So the agent revises the task, adds that, and then records that it has dealt with the change:

```text
mason recheck task_9w4hzd req_5txk3a -m "Revised in r2 to list the files at the end."
```

This moves the task's pin to revision 2 of the requirement and saves the reason as a piece of evidence. The pin keeps a link to it, so you can find out later why somebody was satisfied.

Because the task has a new revision, the plan is now stale in turn, and it gets the same treatment. Suppose the plan already collects the files in a way that makes repeating them easy. Then nothing in it has to change. The agent runs the same command with that as the reason, and the plan's pin moves.

The plan itself wasn't revised, so anything built on it is left alone. A change travels one link at a time and stops at the first record that turns out not to need changing.

### Before anything is built

Between revising the task and re-checking the plan, there was a plan for a task that no longer said the same thing. This is the point where loremason steps in:

```text
$ mason gate task_9w4hzd
mason: task_9w4hzd (Report unreadable files clearly)'s code model needs a re-check:
plan_k2x8wd derived_from task_9w4hzd (stale); run loremason:recheck on that link
```

`mason gate` is the check that agents run before they plan or build a task by hand. ("Code model" is an older name for the plan.) It only looks at the link between the task and its plan. If the requirement has changed and nobody has revised the task yet, the gate lets it through. So it's worth looking at `mason stale` yourself before you start building.

### When something is withdrawn

Sometimes a record isn't revised but dropped. A task can be replaced by another, or a PRD rejected. Links to it are listed by `mason stale` too, saying what it rests on and what happened to that.

You can't answer these with "it still holds", and `recheck` refuses if you try. The link has to be removed or pointed at whatever took the record's place.

### When the source is outside the graph

Some records describe something kept elsewhere. A part record takes its numbers from a datasheet, and a task can live in a GitHub issue.

These work in two stages. First you confirm that you've seen the new version, with `mason rehash <artifact> -m "<why>"`. After that, the records that follow it show up in `mason stale`. Until you confirm, a changed datasheet is a warning from `mason validate`, and a changed issue shows in `mason where`.

### Beliefs and evidence

loremason has one more way for work to become doubtful. You can record a *belief*, such as "`validate` can't read files that aren't UTF-8", list the evidence for it, and link a task or decision to it with `relies_on`.

Those links are pinned like the others, but they also react to the evidence. If someone records that one of the test files was damaged, and that this undermines the earlier evidence, the work relying on the belief is listed as doubtful even though the belief's text hasn't changed.

If the belief turns out to be wrong, you set its status to `incorrect` in the file. `mason reopened` then lists the work that relied on it.

### What it can't tell you

It knows only about links that somebody wrote. If a task depends on something and doesn't say so, it will never be flagged.

It also takes people and agents at their word. It checks that a reason was given for "it still holds", and doesn't judge whether the reason is a good one. The skill tells agents to read the record against the change before they answer, and to treat it as needing a change when they aren't sure. Those are instructions, and the tool can't confirm that they were followed.

## Where to look in the code

Start with `Concerns` in `internal/graph/graph.go`. It decides whether a link needs another look, and why. `internal/fingerprint` calculates the code, and `internal/pinning` has what `sync`, `revise` and `recheck` do to the files. `schema/types.yaml` lists the links for the record types, and marks the ones that carry changes with `propagates: true` or, for sources outside the graph, `watches: true`. The example is in `testdata/worked-example`.
