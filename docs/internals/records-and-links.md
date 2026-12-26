# How records and links work

A *record* is a markdown file about one thing, such as a requirement, a task or something somebody observed. Records link to each other, so from a task you can get to its requirement, and to everything else built on that. To add or change one, read [Adding and changing records](../guide/records-and-links.md).

## How it works

The example project in loremason's tests is about `validate`, a program that checks the files in a folder. (`mason validate` is a different thing: loremason's command for checking records.) We'll add a task to it: `validate` should say how many files it couldn't read.

### The file

This is the top of the task's file once it's written and synced:

```yaml
---
id: task_2m6ze4
title: Say how many files were unreadable
status: proposed
progress: todo
part_of:
  - ini_2m8vqe
implements:
  - {to: req_5txk3a, rev: 1, fp: "fp1:c104a2d8d99e"}
revisions:
  - rev: 1
    date: 2026-12-26
    fp: "fp1:cda4ac1c6dfb"
created: 2026-12-26
---
```

This is the *header*, which programs read. Text for people goes below.

The ID is the type's prefix and six random characters. It's also the file's name, in `graph/task/`, and it stays the same when the title changes.

`part_of` and `implements` are links. `ini_2m8vqe` is the *initiative*, the piece of work that the task belongs to.

### Links and layers

A link's name says what it means, and limits what it can point at. A task can only implement a requirement, so `mason new` refuses anything else:

```text
mason: --implements: `bel_7k3m9q` is of type belief, but implements takes requirement; see `mason new --help`
```

These are the new task and some of the records around it. Each arrow goes from the record that holds the link to the one it names.

```mermaid
flowchart RL
    subgraph committing["Committing: what people chose to do"]
        newtask["<b>Our new task</b><br>Say how many files were unreadable"]
        task["<b>Task</b><br>Report unreadable files clearly"]
        req["<b>Requirement</b><br>Unreadable files are reported clearly"]
        decision["<b>Decision</b><br>Reject<br>non-UTF-8 files<br>with a clear error"]
    end
    subgraph knowing["Knowing: what people found out or asked"]
        belief["<b>Belief</b><br>validate doesn't handle<br>non-UTF-8 input"]
        question["<b>Question</b><br>How should validate treat<br>non-UTF-8 files?"]
        evidence["<b>Evidence</b><br>validate fails on a Latin-1 file"]
    end
    newtask -->|implements| req
    task -->|implements| req
    task -->|relies on| belief
    decision -->|relies on| belief
    decision -->|answers| question
    belief -->|support| evidence
    style knowing fill:none,stroke:#888
    style committing fill:none,stroke:#888
    style newtask stroke-width:4px
```

A link is written once, in the record that names the other, usually the newer one. The requirement's file doesn't mention our task, but `mason show req_5txk3a` lists it, because `mason` reads all the records and matches the links up.

The two outer boxes are *layers*. A belief can turn out to be false. A decision can't be false, but the reason for it can fall away, and then somebody should look at it again. A link like `relies_on` or `implements` means that the record needs another look when its target changes. Only the committing layer has such links, except that a part has one to its datasheet. [How loremason notices something is out of date](staying-current.md) follows such a change.

### What sync and validate do

`mason new` writes only the ID in a link. `mason sync` adds the rest. Blue is for commands, here and below.

```mermaid
flowchart TD
    new["<b>mason new</b><br>writes the header and a template"]:::mason
    write["You or Claude write the text"]
    sync["<b>mason sync</b><br>records revisions, and which one a link was made to"]:::mason
    validate["<b>mason validate</b><br>reads every record, changes nothing"]:::mason
    error["<b>Error</b><br>unknown field, broken link, missing heading"]
    warning["<b>Warning</b><br>two beliefs that make the same claim"]
    silent["<b>Says nothing</b><br>nonsense text, link to the wrong requirement"]
    new --> write --> sync --> validate
    validate --> error
    validate --> warning
    validate -.-> silent
    classDef mason fill:#cfe3ff,stroke:#2f6db5,color:#111
```

Sync records a revision on links where a change matters. `part_of` isn't one, so it keeps a bare ID here. Sync also writes the list of requirements in each PRD (product requirements document). It leaves alone a file that still has only the template in it, and most files that have an error.

An unknown field is an error because it may be a misspelt link. If `implemets` were let through, a change to the requirement would never reach the task. Fields of your own go under `extra`, where nothing is checked.

We replaced the task's acceptance criteria with "Bananas.", and `mason validate` found nothing wrong. It doesn't list work that's out of date either: `mason stale` does.

The skills that write records tell Claude to run both commands. Nothing runs them when you edit a file by hand.

### When branches meet

A new task is a new file with a random ID, so tasks added on two branches don't conflict with each other. Other changes can clash:

| What the branches did | What git does | What shows the problem |
|---|---|---|
| Both added a requirement to one PRD | Often a conflict in the PRD's file | `mason validate`, until it's settled. Then `mason sync` rebuilds the list |
| One deleted a record, the other linked to it | Merges | `mason validate` |
| One made a breaking change to a requirement, the other added a task for the old version | Merges | `mason stale` |

Commands that write to the records take turns by locking the workspace. The lock doesn't cover an editor, so if sync notices that a file changed while it was working, it writes nothing and asks to be run again.

### How a type is defined

What a task is comes mostly from two files, which are built into `mason`.

```mermaid
flowchart LR
    json["<b>schema/task.json</b><br>the fields, and what each can hold"]
    yaml["<b>schema/types.yaml</b><br>links, headings and template"]
    pack["<b>packs/sparky/schema</b><br>the same, for sparky's own type"]
    mason["<b>mason</b><br>has them all built in"]:::mason
    new["<b>mason new</b><br>its flags and template"]:::mason
    validate["<b>mason validate</b><br>what it reports"]:::mason
    stale["<b>mason stale</b><br>which links it can list"]:::mason
    json --> mason
    yaml --> mason
    pack --> mason
    mason --> new
    mason --> validate
    mason --> stale
    classDef mason fill:#cfe3ff,stroke:#2f6db5,color:#111
```

This is part of a task's entry in `types.yaml`:

```yaml
edges:
  part_of: {to: [initiative], propagates: false}
  implements: {to: [requirement], propagates: true}
```

`edges` are the links, `to` is what each can point at, and `propagates` says whether a change there matters here.

**To add a field**, add it to the type's JSON file. A link needs an entry under `edges` too. Without one, `mason` accepts the field and ignores the link, even to a record that doesn't exist. For the core's types, only loremason's own tests catch that.

**To add a type**, write an entry in `types.yaml` and a JSON file. We tried a `risk` that `threatens` a requirement, and `mason new`, `sync`, `validate` and `show` handled it with no change to the Go code. Behaviour that no setting describes does need code.

A workspace can't define its own types. Everyone who shares the records needs the new `mason`, because an older one reports the new folder as an error. A type for one line of work can go in a *pack*, as `chain` does in sparky, the electrical design pack. A pack can't change the core's types.

## Where to look in the code

Start with the comment at the top of `schema/types.yaml`, which explains the settings. `internal/registry` loads the types. In `internal/graph`, `load.go` reads the records and connects the links, and `create.go` writes new ones. `internal/pinning` has what sync does, and `internal/check` the rules behind `mason validate`. The example is in `testdata/worked-example`.
