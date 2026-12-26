# How loremason notices something is out of date

A task is written to meet a requirement, and a plan is written to carry out the task. If the requirement changes later, the task and the plan may be wrong, but nothing about them looks different.

loremason keeps requirements, tasks, plans and other records as markdown files that link to each other. A link from a piece of work to what it was built on records which version that was, and loremason compares that version with the current one. For what to do about it, read [Keeping work up to date](../guide/staying-current.md).

## How it works

The example project in loremason's tests is about `validate`, a program that checks the files in a folder. One requirement says that it reports unreadable files clearly. A task implements that requirement, a plan is derived from the task, and the plan has steps.

### A link remembers a version

A new link needs only the requirement's ID. The next `mason sync` adds the version to the task's file:

```yaml
implements:
  - {to: req_5txk3a, rev: 1, fp: "fp1:c104a2d8d99e"}
```

This is called *pinning* the link. `rev` is the requirement's revision, a number that goes up with each new one. `fp` is a *fingerprint*, a short code calculated from the requirement's text. Different text gives a different code.

A fingerprint covers only the fields that carry a record's meaning. For a requirement that's its statement, and for a task it's the title and the whole body. Changing a task's status leaves its fingerprint alone. Trailing spaces and extra blank lines don't count, but re-wrapping a paragraph does. A fingerprint can't tell a typo from a change of plan.

### A pinned revision is sealed

Once the task is pinned to revision 1 of the requirement, that revision is *sealed*: its text should stay as it was, so that a change can't slip past the work built on it. Nothing stops you from editing the file, but `mason validate` then reports an error.

To change the text, you open a new revision first. Suppose `validate` should also list the files again at the end. After the change, the requirement's file holds both versions (shortened):

```yaml
statement: validate reports unreadable files clearly, and lists them again at the end
revisions:
  - rev: 1
    date: 2026-11-22
    fp: "fp1:c104a2d8d99e"
    statement: validate reports unreadable files clearly
  - rev: 2
    date: 2026-12-26
    fp: "fp1:e044bd1900eb"
    change: breaking
```

A longer record, such as a task or a plan, records only the git commit that holds its old text, if there is one.

### What makes a link stale

The task's pin still says revision 1, and the requirement is now at revision 2. A link is *stale* when the pinned revision or fingerprint differs from the current one. `mason stale` lists these links. Nothing is written in the task's file.

Whoever opens a revision says whether it is breaking: whether work built on the old one needs another look. If every revision since the pinned one is non-breaking, `mason sync` moves the pin forward and nobody has to look. loremason doesn't check the choice.

The list also has links to a record that was withdrawn, such as a rejected requirement. It leaves out work that was itself withdrawn.

### How far a change travels

The plan isn't stale yet. Its link points to the task, and the task hasn't changed.

A person or an agent now compares the task with the new requirement. It says nothing about a list at the end, so it needs a new revision too. Revising the task doesn't move its own pin. `mason recheck` does that, once it's given a reason:

```yaml
implements:
  - {to: req_5txk3a, rev: 2, fp: "fp1:e044bd1900eb", via: ev_2nc3s8}
```

`via` names a new evidence record that holds the reason. loremason insists on a reason but doesn't judge it.

The task's new revision is breaking, so the plan is now stale. Suppose its steps already cover the list. A re-check moves the plan's pin and gives the plan no new revision, so the links from its steps still match. A change travels one link at a time, and stops at the first record that isn't revised.

### Which links carry a change

Only some kinds of link do this, including the ones followed so far. A `mentions` link never becomes stale. No link carries a change out of a decision, so when one is revised, nothing is flagged. Nor can loremason flag work whose link nobody wrote.

Work can also rely on a *belief*, a claim with evidence for it. New evidence that weakens that support puts the work in `mason stale`, even though the belief's text is the same.

Some records follow a source outside loremason, such as a datasheet file or a GitHub issue. A change there reaches `mason stale` only after someone confirms it with `mason rehash`.

### What the gate checks

`mason gate` says whether a task may be built. The task must be accepted. If it has ever had a plan, an accepted plan must have a pinned link to the task that needs no re-check.

The gate doesn't look at the task's own links. If the requirement has changed and nobody has revised the task, the gate lets it through. Nor does it check that anyone accepted the new text of a revised task or plan, because revising leaves their status as `accepted`.

foreman, the plugin that plans and builds tasks, tells the agent that writes the code to run the gate first, but no program makes it.

## Where to look in the code

Start with `Concerns` in `internal/graph/graph.go`, which decides whether a link needs another look. `internal/fingerprint` calculates fingerprints. `internal/pinning` has what `sync`, `revise`, `recheck` and `rehash` do to the files, and `cmd/mason/gate.go` is the gate. In `schema/types.yaml`, `meaning` lists the fields a fingerprint covers, and `propagates: true` marks the links that carry changes. The example is in `testdata/worked-example`.
