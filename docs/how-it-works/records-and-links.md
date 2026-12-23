# Records and links

## What it is

loremason keeps what a project knows and what it has decided to do as *records*. A record is one markdown file about one thing: a requirement, a decision, a task, something somebody observed. Records link to each other. From a task you can get to the requirement it's for, and from there to everything else built on it.

The files are the only copy that counts, except for a task that has been moved to a GitHub issue. You can read them in an editor and review and merge them like code. A command line tool, `mason`, creates and checks them.

## How to use it

Usually you ask Claude to record something, and a loremason skill such as `loremason:capture-question` does it. By hand it takes four steps:

1. Create the file with `mason new <type> --title "<title>"`, adding a flag for each link.
2. Open the file and write the text.
3. Run `mason sync`, which fills in the parts of the header that tools look after.
4. Run `mason validate`, which reports mistakes.

To read a record along with its links, use `mason show <id>`.

## How it works

We'll add a task to the example project in loremason's tests. The project is about a program called `validate`, which checks the files in a folder and crashes on some of them. (It has nothing to do with the `mason validate` command.) The project already has this requirement:

```yaml
---
id: req_5txk3a
title: Unreadable files are reported clearly
statement: validate reports unreadable files clearly
part_of: prd_4e8gam
revisions:
  - rev: 1
    date: 2026-11-22
    fp: "fp1:c104a2d8d99e"
created: 2026-11-22
---
```

The file is `graph/requirement/req_5txk3a.md`. The part between the lines of dashes is the *header*, written in YAML, and programs read it. Prose for people goes below it, in the *body*. This requirement has no body, because its `statement` says it all.

`part_of` is a link. It says that the requirement belongs to `prd_4e8gam`, a PRD (product requirements document). `revisions` is there so that loremason can tell when the wording changes, which is the subject of [How it notices something is out of date](staying-current.md).

### Creating a record

We want `validate` to say how many files it couldn't read:

```text
mason new task --title "Say how many files were unreadable" \
  --part-of robust-validate --implements req_5txk3a
```

`robust-validate` is the short name of the *initiative*, the piece of work that the task belongs to. `mason new` writes a file and prints its path. The file starts like this:

```yaml
---
id: task_160fss
title: Say how many files were unreadable
status: proposed
progress: todo
part_of:
  - ini_2m8vqe
implements:
  - req_5txk3a
created: 2026-12-23
---
```

Below that is a template for the body, with headings such as Intent and Acceptance criteria.

The ID is the type's prefix and six random characters. It is also the file's name, and it stays the same if you change the title.

### What a link means

`implements: req_5txk3a` reads as a sentence: this task implements that requirement. The name of the link gives its meaning, and also limits what it can point at. A task can only implement a requirement. When we gave `--implements` the ID of another kind of record, `mason new` refused:

```text
`bel_7k3m9q` is of type belief, but implements takes requirement
```

A link is written once, in the record that depends on the other. That's normally the newer one, and its author knows what it was built on. The requirement's file doesn't mention the task. `mason show` lists the task there anyway (shortened):

```text
$ mason show req_5txk3a
links out:
  part_of  prd_4e8gam  prd  accepted  A validate that never crashes
links in:
  implements  task_160fss  task  proposed  Say how many files were unreadable
  implements  task_9w4hzd  task  accepted  Report unreadable files clearly
```

`mason` reads all the records and matches the links up, so it can list them from either end. It keeps the result in an index, which it rebuilds when the records change. [How it answers questions](answering-questions.md) explains the index.

With some links, a change to the target means the record needs another look. `implements` is one. Others are only references. Any record can link to any other with `mentions`, and revising that record flags nothing. (`mason validate` does warn about a task or requirement when all the decisions it mentions have been replaced.)

### What you know and what you've committed to

The requirement and the task say what somebody has chosen to do. The example project also has records of what people found out. Someone ran `validate` on a file that wasn't in the usual text encoding, UTF-8, and it crashed. The error message is kept as *evidence*:

```text
UnicodeDecodeError: 'utf-8' codec can't decode byte 0xe9 in position 41
```

From this and a second report, someone concluded that `validate` doesn't handle such files. That's a *belief*, and it links to the evidence for it. A decision to reject the files with a clear error links to the belief with `relies_on`.

loremason calls these two *layers*. In the knowing layer are evidence, beliefs, questions, findings (longer notes on what was learned), ideas and parts. It also has records of the people, sources and sessions that the knowledge came from. The committing layer has PRDs, requirements, decisions, tasks, plans and their steps, lines in a bill of materials, and the chains that sparky, the electrical design pack, adds. An initiative is in neither. It only holds work together.

They're kept apart because they go wrong in different ways. A belief can turn out to be false. A decision can't be true or false, since somebody chose it, but the reason for it can fall away, and then somebody should look at it again. Because the belief has a record of its own, other work can rely on it too. One of the project's tasks does, so if the belief turns out to be wrong, loremason can list both the task and the decision.

The program uses the layers too. Only a record in the committing layer can have a link like `implements` or `relies_on`, where a change to the target means the record needs another look. A part is a special case, because it can be flagged when its datasheet changes.

### What sync adds

Once we've written the task's body, we run `mason sync`. These are the lines about our task; the first sync also updates the example's other records:

```text
$ mason sync
graph/task/task_160fss.md: write revision 1
graph/task/task_160fss.md: pin `implements[0]` to req_5txk3a@r1
```

The link in the header now says which version of the requirement it was made against, and the task has a revision of its own:

```yaml
implements:
  - {to: req_5txk3a, rev: 1, fp: "fp1:c104a2d8d99e"}
```

`part_of` is still a bare ID, because a change to the initiative doesn't mean the task needs another look.

Sync also writes the list of requirements in a PRD's file, from the requirement records. If you've written a Requirements section there by hand, sync replaces it and your text is lost, unless that version of the PRD is already protected from changes. It doesn't touch the rest of the body. If a file still has only the template in it, or has a mistake in its header, sync leaves it alone and says so.

### What validate catches

Suppose we edit the header by hand and get two things wrong (long lines wrapped):

```text
$ mason validate
graph/task/task_160fss.md:1: warning: no `implements` link, though ini_2m8vqe
  has a prd in force: prd_4e8gam; add one
graph/task/task_160fss.md:4: error: `status` is `approved`; it must be one of
  proposed, leaning, accepted, rejected, deprecated, superseded
graph/task/task_160fss.md:8: error: unknown field `implemets`; did you mean
  `implements`?
26 records: 2 errors, 1 warning
```

A field that loremason doesn't know is an error. Otherwise a misspelt link would go missing without anyone noticing, and a change to the requirement would never flag the task. If you want a field of your own, put it under `extra`, where nothing is checked.

`mason validate` also reports links to records that don't exist or are the wrong type, a task without its required headings, and changes to text that was supposed to stay as it was. It warns about things that are only suspicious, such as two beliefs with the same claim.

It can't tell whether a record makes sense. We replaced the task's acceptance criteria with "Bananas.", and it found nothing wrong. It won't notice that a task implements the wrong requirement, or that a decision should have linked to a belief and doesn't. It doesn't list work that's out of date either. `mason stale` does that.

loremason doesn't install anything that runs these two commands for you. Most of the skills that write records tell the agent to run both. If you edit by hand, you have to remember. (`mason status` does run a sync after it changes a status.)

### How it knows what a task is

Most of what loremason knows about tasks is in two files in the `schema/` folder, which are built into `mason`.

`schema/task.json` lists the fields a task can have and what can go in them. It's a JSON Schema, a standard way to describe which fields a file can have. The error about `approved` came from there, by way of `schema/common.json`, which holds definitions that several types share.

`schema/types.yaml` has what a JSON Schema can't express. This is part of the entry for a task:

```yaml
task:
  prefix: task
  layer: committing
  meaning: [title, body]
  sections: [Intent, Value, Scope, Acceptance criteria]
  edges:
    part_of: {to: [initiative], propagates: false}
    implements: {to: [requirement], propagates: true}
```

`edges` are the links. `to` says what a link can point at, and `propagates` says whether a change there matters here. The flags of `mason new task` are made from this list. `meaning` names the parts of a task that count when loremason checks whether it has changed.

**To add a field**, add it to the type's JSON file. We gave tasks a `size` that could be `small` or `large`, rebuilt `mason`, and it accepted `size: small` and refused `medium`. If the field is a link, it has to go under `edges` as well. When we left that out, `mason` ran and ignored the link, even one to a record that didn't exist. loremason's own tests do catch it.

**To add a kind of record**, write an entry in `types.yaml` and a JSON file to go with it. We tried a `risk`, with a link called `threatens` to a requirement. `mason new risk`, `sync`, `validate` and `show` worked with it, without a change to any Go code. One test failed until we had it save a sample of the new record, with `go test ./internal/graph -run Golden -update`.

Behaviour that no existing setting describes does need code. `mason where`, for one, has some names such as `task` and `finding` written into it.

You can't do any of this from a workspace. The types are part of the program, so everyone who shares the records needs the new `mason`. An older one reports the `risk` folder as an error. If the new kind is only for one line of work, it can go in a pack, as sparky's `chain` does. A pack can add types, but can't change the core's.

### When two people add records at once

Each new record is a new file with a random ID, so two branches can both add tasks and git merges them without a conflict. The same ID could come up on both, but there are about a billion for each type, and git would report a conflict because both had added the same file.

Conflicts happen when both branches change the same record. We had two branches each add a requirement to the same accepted PRD, and git stopped in the PRD's file, at the list of requirements and at the line saying why the PRD had gone back to proposed. Until that's settled, `mason validate` reports the header as broken and sync skips the file. We kept one side of each conflict and ran `mason sync`, which put the missing requirement back in the list. The requirements themselves had merged cleanly.

A merge can also succeed in git and still be wrong. If one branch deletes a question and the other adds a finding that mentions it, git sees no problem. `mason validate` reports a link to something that doesn't exist, so run it after a merge. If one branch makes a breaking revision to a requirement while the other adds and syncs a task for the old version, everything is valid, and `mason stale` lists the task.

When people or agents share one folder, the commands that write take turns by locking the workspace. That doesn't cover an editor. If sync notices that a file changed while it was working, it writes nothing and asks you to run it again.

## Where to look in the code

Start with `schema/types.yaml`. The comment at the top explains the settings. `internal/registry` loads it with the JSON files. `internal/graph/load.go` reads the records and connects the links, and `create.go` beside it writes new ones. `internal/check` has the rules behind `mason validate`. `Graph` in `check.go` runs most of them, and `cmd/mason/validate.go` calls the others. `internal/pinning` has what sync does. The example is in `testdata/worked-example`.
