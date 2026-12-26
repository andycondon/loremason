# How loremason notices something is out of date

A task is written to meet a requirement, and a plan is written to carry out the task. If the requirement changes later, the task and the plan may be wrong, but nothing about them looks different.

loremason keeps requirements, tasks, plans and other records as markdown files that link to each other. A link from a piece of work to what it was built on records which version that was, and loremason compares that version with the current one. For what to do about it, read [Keeping work up to date](../guide/staying-current.md).

## How it works

The example project in loremason's tests is about `validate`, a program that checks the files in a folder. These are some of its records. Each arrow is a link, from the record that holds it to the record it names. A change can travel back along a solid link, but not along a dotted one.

```mermaid
flowchart RL
    steps["<b>Steps</b><br>Catch the decode error, and two more"]
    plan["<b>Plan</b><br>Plan for reporting unreadable files"]
    task["<b>Task</b><br>Report unreadable files clearly"]
    req["<b>Requirement</b><br>validate reports unreadable files clearly"]
    belief["<b>Belief</b><br>validate doesn't handle<br>non-UTF-8 input"]
    finding["<b>Finding</b><br>How validate reads files"]
    steps -->|part of| plan
    plan -->|derived from| task
    task -->|implements| req
    task -->|relies on| belief
    finding -.->|mentions| belief
```

### A link remembers a version

A new link needs only the requirement's ID. The next `mason sync` adds the version to the task's file:

```yaml
implements:
  - {to: req_5txk3a, rev: 1, fp: "fp1:c104a2d8d99e"}
```

This is called *pinning* the link. `rev` is the requirement's revision, a number that goes up with each new one. `fp` is a *fingerprint*, a short code calculated from the requirement's text. Different text gives a different code.

A fingerprint covers only the fields that carry a record's meaning. For a requirement that's its statement, and for a task it's the title and the whole body. Trailing spaces and extra blank lines don't count, but re-wrapping a paragraph does. A fingerprint can't tell a typo from a change of plan.

### A pinned revision is sealed

Once the task is pinned to revision 1 of the requirement, that revision is *sealed*: its text should stay as it was, so that a change can't slip past the work built on it.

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

### What makes a link stale

A link is *stale* when the pinned revision or fingerprint differs from the current one. `mason stale` lists these links. Nothing is written in the task's file.

Whoever opens a revision says whether it is breaking: whether work built on the old one needs another look. loremason doesn't check the choice. In the diagram, orange marks what is left to a person or an agent.

```mermaid
flowchart TD
    compare(["Does the pin match the current version?"])
    same["The link isn't stale"]
    stale["The link is stale"]
    sync["mason sync moves the pin forward"]
    look["It stays stale until someone looks at the work again"]
    error["mason validate reports an error, until someone undoes the edit"]
    compare -->|yes| same
    compare -->|no| stale
    stale -->|"every revision since<br>is non-breaking"| sync
    stale -->|"a revision since<br>is breaking"| look
    stale -->|"the text was edited<br>with no new revision"| error
    classDef person fill:#ffd8a8,stroke:#e8590c,color:#1a1a1a
    class look,error person
```

The list also has links to a record that was withdrawn, such as a rejected requirement. It leaves out work that was itself withdrawn.

### How far a change travels

Here the requirement gets its new revision, and a person or an agent looks at each stale link in turn. Suppose the plan's steps already cover the list.

```mermaid
%%{init: {"sequence": {"width": 175, "actorMargin": 25, "mirrorActors": false}}}%%
sequenceDiagram
    participant R as Requirement
    participant T as Task
    participant P as Plan
    participant S as Steps
    Note over R,S: Before: every record is at revision 1, and every pin matches
    Note over R: Revised: revision 2,<br>breaking.<br>Then the list<br>is added
    R->>T: link is stale
    Note over T: It lacks the list.<br>Revised: revision 2,<br>breaking.<br>Re-checked: pin<br>moves to revision 2
    T->>P: link is stale
    Note over P: It covers the list.<br>Not revised:<br>still revision 1.<br>Re-checked: pin<br>moves to revision 2
    P--xS: links still match
    Note over R,S: After: every pin matches again
```

A change travels one link at a time, and stops at the first record that isn't revised.

Revising the task doesn't move its own pin. `mason recheck` does that, once it's given a reason. loremason insists on a reason but doesn't judge it.

### Which links carry a change

No link carries a change out of a decision, so when one is revised, nothing is flagged. Nor can loremason flag work whose link nobody wrote.

Work can also rely on a *belief*, a claim with evidence for it. New evidence that weakens that support puts the work in `mason stale`, even though the belief's text is the same. Once somebody marks the belief itself as fallen, such as `incorrect`, `mason reopened` lists what still rests on it.

Some records follow a source outside loremason, such as a datasheet file or a GitHub issue. A change there reaches `mason stale` only after someone confirms it with `mason rehash`.

### What the gate checks

`mason gate` says whether a task may be built. Orange again marks what is left to a person or an agent.

```mermaid
flowchart TD
    accepted(["Is the task accepted?"])
    had(["Has it ever had a plan?"])
    link(["Is a plan accepted, with a pinned link to the task that needs no re-check?"])
    no["Refused"]
    ok["The task may be built"]
    never1["Never asked: has the requirement changed?"]
    never2["Never asked: did anyone accept the revised text?"]
    accepted -->|yes| had
    had -->|yes| link
    link -->|yes| ok
    accepted -->|no| no
    link -->|no| no
    had -->|no| ok
    ok -.- never1
    ok -.- never2
    classDef person fill:#ffd8a8,stroke:#e8590c,color:#1a1a1a
    class never1,never2 person
```

Revising a task or a plan leaves its status as `accepted`, even if nobody has accepted the new text.

foreman, the plugin that plans and builds tasks, tells the agent that writes the code to run the gate first, but no program makes it.

## Where to look in the code

Start with `Concerns` in `internal/graph/graph.go`, which decides whether a link needs another look. `internal/fingerprint` calculates fingerprints. `internal/pinning` has what `sync`, `revise`, `recheck` and `rehash` do to the files, and `cmd/mason/gate.go` is the gate. In `schema/types.yaml`, `meaning` lists the fields a fingerprint covers, and `propagates: true` marks the links that carry changes. The example is in `testdata/worked-example`.
