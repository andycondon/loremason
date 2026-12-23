# What loremason is

## What it is

Claude Code can change a project faster than anyone can keep track of why. The reasons are in a conversation that the next session doesn't have. That session can read the code, but the code doesn't say which choices were deliberate or whether the reasons for them still hold.

loremason keeps those things as small files that link to each other. Because of the links, a command line program, `mason`, can work out what's left to do and which work rests on something that has changed. Agents use the same files to plan, build and review.

## How to use it

Mostly by talking to Claude Code. The [README](../../README.md) shows what that looks like and how to install it.

## How it works

The example project in loremason's tests is about a program called `validate`, which checks the files in a folder. Somebody ran it on a file that wasn't in the usual text encoding, UTF-8, and it crashed. We'll follow what came of that.

### One file for one thing

The error message was saved as a *record*, a markdown file about one thing. This one is *evidence*, which means somebody observed it:

```text
UnicodeDecodeError: 'utf-8' codec can't decode byte 0xe9 in position 41
```

A second report showed the same error. From these, someone concluded that `validate` doesn't handle files that aren't UTF-8. That conclusion is a record too, called a *belief*. The *decision* to reject such files with a clear error is another.

They're separate because they can go wrong separately. The crash did happen, but the belief might be mistaken, and then the decision needs another look.

The files are in a folder called `graph/`, and you keep them in git like code.

### Links hold the reasons

The decision's file has this line in it:

```yaml
relies_on: [bel_7k3m9q]
```

That's a link to the belief, and the belief links to its evidence. Someone who wonders about the decision a year later can follow the links back to the error message.

The work to be done is linked in the same way. A PRD (product requirements document) says that `validate` should always finish. It has a *requirement*, that unreadable files are reported clearly, and there's a *task* to do that. The task relies on the belief as well.

### You agree before it's built

A decision, a PRD or a task starts out as `proposed`, and somebody has to accept it. Agents may write decisions and PRDs, but they're told that only you accept them. Once a PRD is accepted, a build run can write its tasks, accept those itself, and build them. `mason run`, the command that keeps track of a run, refuses to start from a PRD that isn't accepted.

### A change shows what it affects

Later, someone found that the file in the first crash had been damaged in transfer, so its encoding may not have been the problem. They recorded that as evidence too, linked to the evidence it undermines. Now `mason stale`, which lists work that needs another look, prints this (shortened):

```text
bel_7k3m9q  belief  held  validate doesn't handle non-UTF-8 input
  relies_on  dec_6n1xtb  decision  accepted  Reject non-UTF-8 files with a clear error
  relies_on  task_9w4hzd  task  accepted  Report unreadable files clearly
```

`mason` found these by following the links. If nobody had written them, it would have listed nothing. It can't say whether the decision is still right, so a person or an agent has to read it and judge.

### Programs, agents and people

Programs do what can be worked out from the files, such as checking that links lead somewhere or listing what's blocked. In a build they also run the tests. `mason` never calls an AI model, so you can use it without Claude.

Agents do what takes reading and judgment. They write the records and the code, and review both. They're told which commands to run and what to leave to you, but an agent can fail to follow its instructions. No program stops one from accepting a PRD.

You decide what gets built, and you merge the result.

### The core and its packs

The *core* is what any project can use: the records and links, `mason`, and the skills for writing things down. Tasks and plans belong to it, and so do the records for electronic parts.

A *pack* adds what one kind of work needs. There are two. foreman builds software: it has the agents that plan and write code, and it can move tasks to GitHub issues. sparky is for electronics, and checks that enough voltage reaches the end of a circuit.

A pack can add types of record. sparky adds one, the `chain`, which describes the path that power takes. foreman adds none. `mason` refuses to load a pack that tries to change one of the core's types.

A pack can also add commands. sparky has its own, `sparky margin`. Most of foreman's are built into `mason`, such as `mason run`, and a small `foreman` command has its tools for Go code.

The skills and agents of a pack come in a Claude Code plugin. Both packs use the core's reviewer agent and give it a checklist of their own, so they need the core. The core's code doesn't use theirs, and a check in loremason's own build enforces that.

To add record types or `mason` commands, you have to change loremason and build it again, because both are compiled into `mason`.

### What goes where

```mermaid
flowchart LR
  plugins["<b>Plugins in Claude Code</b><br/>loremason, foreman, sparky"]
  cmds["<b>Commands</b><br/>mason, sparky, foreman"]
  subgraph ws["Workspace"]
    records["<b>graph/</b><br/>the records"]
    config["<b>.loremason/config.yaml</b><br/>settings"]
  end
  product["<b>Product</b><br/>your code"]
  plugins -->|run| cmds
  plugins -->|write code| product
  cmds -->|read and write| records
  cmds -->|read| config
  cmds -->|test and check| product
  config -->|says where to find| product
```

Only `mason` writes records. `sparky` reads them, and `foreman` works on code.

You install the commands and the plugins separately. If `mason` is missing when a session starts, the core plugin (the one called `loremason`) tells Claude how to install it. Installing a pack doesn't install the core plugin, so install that too. The packs' review skills tell Claude to stop and say so if it's missing, but `foreman:build` doesn't check.

A *workspace* is a folder with a `.loremason` folder in it, made by `mason init`. `mason` looks for one in the folder you're in and then in the folders above. A *product* is a repository with code that loremason builds. The workspace can be in the same repository, or in one of its own that serves several products. Its settings, in `.loremason/config.yaml`, say where they are:

```yaml
products:
  validate: ../validate
```

This works in one direction. If you run `mason` in a separate product repository, it says `no workspace here`. You can set `LOREMASON_WORKSPACE` to the workspace's folder.

The settings also say which version of loremason the workspace uses, and `mason` and `sparky` warn you if theirs is different. They don't check the plugins. So far the version has stayed at 0.0.1, so two different builds usually look the same to this check.

### What it leaves alone

loremason doesn't run in the background. It notices a change only when you or an agent run a command.

It doesn't judge what you write. `mason validate` finds a broken link, but a poor decision passes. If you mark something as done, it takes your word for it.

It doesn't merge. A build run ends with a branch and a list of what needs your attention.

## Which page to read next

[Records and links](records-and-links.md) is the one to read first if you're going to change loremason. It explains the files that everything else works with, and shows how to add a field or a kind of record.

The others answer a question each:

- How does a loose thought become finished code, and what am I agreeing to on the way? [From an idea to finished work](idea-to-finished-work.md)
- What happens while it builds, and what is tested? [Build runs](build-runs.md)
- How does it know that something is out of date? [How it notices something is out of date](staying-current.md)
- Where does the answer from `mason where` come from? [How it answers questions](answering-questions.md)
- How do numbers from a datasheet get into a circuit check? [Parts and margin checks](parts-and-margin-checks.md)

## Where to look in the code

`cmd/` has the three commands, `internal/` the core's code, and `schema/` the core's record types. `packs/` has the packs' code, and `plugins/` the three plugins. `cmd/mason/types.go` adds sparky's record type to the core's, and `cmd/mason/foreman.go` connects foreman's commands. The example is in `testdata/worked-example`.
