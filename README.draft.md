<img src="docs/images/loremason-icon.png" alt="loremason icon: a beaver with crab claws in a cap and tool belt, laying code blocks into a wall" width="160" align="right">

# loremason

*lore: everything your project knows, and why. mason: the one who builds with it.*

**Build real projects with Claude Code without losing the thread.**

Claude Code can write a lot of code in an afternoon. A few weeks later it's hard to say why the code is the way it is, because the reasons were in a chat that's gone. You end up explaining the project again to a new session, and it may undo a choice you made on purpose.

loremason keeps that knowledge in your repo, as short Markdown files that you and Claude can both read. It also uses it: once you've agreed what to build, it can take the work from a written description to reviewed code on a branch.

It's made for one person working with Claude Code. It's still early, and the format of the files may change between versions.

## What it looks like

Say you're adding user accounts to an app. You talk it through with Claude as you normally would, and ask it to keep what matters:

```text
> Start an initiative for user accounts
> Keep that as an idea: reset a forgotten password by email
> Capture a question: should reset links expire after an hour or a day?
> Record that we'll send a link by email, because we already have the address
```

An *initiative* is a goal that the rest of the work belongs to. The other three become an idea, a question and a decision, saved as files under `graph/`. A decision starts out as proposed, and it's up to you to accept it.

When you know what you want, Claude writes it up:

```text
> Accept that decision, then draft the PRD for user accounts
```

A PRD (product requirements document) says what will be built and why, as a list of requirements that rest on the decisions you've accepted. You read it, change what's wrong and accept it. Then you can hand it over:

```text
> Build the accepted PRD
```

Claude splits it into tasks, then plans, builds, tests and reviews them one after another. It doesn't stop to ask you things. At the end you have a branch to look at and merge, and a list of anything that didn't get finished or needs a decision from you.

If you come back in a month, or start a new session, `mason where` shows where things stand. This is part of what it prints:

```text
$ mason where user-accounts
next up
  task_f88nrz  task  accepted  Email a reset link to someone who forgot their password

open questions
  q_99n49d  question  -  Should reset links expire after an hour or a day?
```

The task links to the requirement it's for, and the requirement links to the decision behind it, so you can follow the reasons back from there.

Those links have another use. If you change a requirement after a task was written for it, `mason stale` lists the task as needing another look. It can only follow links that somebody wrote, and not all kinds of link count. [How loremason notices something is out of date](docs/how-it-works/staying-current.md) explains which ones do.

## Do you need it?

For a small project, probably not. A good `CLAUDE.md` is enough while you can still hold the whole thing in your head.

`CLAUDE.md` is read in full at the start of a session, so it suits things that are always true, like how to run the tests. It's a poor place for a year of decisions and unfinished work. loremason keeps those in separate files, and Claude can look one up when it needs it.

There's a cost. You'll have more files in your repo, and you'll spend time reading and accepting things before they're built. A build also uses a lot of tokens, since it runs many agents.

## Quick start

You need [Claude Code](https://claude.com/claude-code), git and [Go](https://go.dev/dl/) 1.21 or later.

**1. Install the commands.**

```sh
go install github.com/andycondon/loremason/cmd/...@latest
mason --version
```

If your shell can't find `mason`, add Go's folder to your path: `export PATH="$(go env GOPATH)/bin:$PATH"`.

**2. Set up your project.** At the top of your project's repo:

```sh
mason init
```

This makes a `.loremason/` folder for settings. Commit it, along with the `graph/` folder that appears when you save your first record.

**3. Add the plugins,** inside Claude Code:

```text
/plugin marketplace add andycondon/loremason
/plugin install loremason@loremason
/plugin install foreman@loremason
```

`loremason` keeps the records and `foreman` does the building. There's a third, `sparky`, for electronics projects.

**4. Start something.** Open a new Claude Code session in your project and tell it what you're working on:

```text
> Start an initiative for <what you're about to build>
```

**5. Before your first build,** tell loremason where the code is. Add this to `.loremason/config.yaml`, with a short name of your own in place of `myapp`:

```yaml
products:
  myapp: .
```

The `.` means the code is in this same repo. Builds happen in a `.worktrees/` folder, so add that to your `.gitignore`. A build also needs to know how to run your tests, and it looks for the command in your README or development guide.

## Where to go next

- **Using it:** [working with records](docs/conventions.md), or `mason --help` for the commands.
- **How it works:** [build runs](docs/how-it-works/build-runs.md), and [noticing what's out of date](docs/how-it-works/staying-current.md).
- **Working on loremason itself:** [the development guide](docs/development.md).

## Licence

[MIT](LICENSE)
