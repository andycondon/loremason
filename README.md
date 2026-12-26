<p align="center"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/hero-dark.svg"><img src="docs/images/hero-light.svg" alt="Claude writes the code, loremason remembers why. A beaver under an arch of stones, from idea to code, with a decision as the keystone." width="100%"></picture></p>

<p align="center"><b><a href="#quick-start">Quick start</a></b> · <b><a href="docs/guide/idea-to-finished-work.md">First project</a></b> · <b><a href="#where-to-go-next">Guides</a></b> · <b><a href="docs/internals/what-loremason-is.md">How it works</a></b></p>

You open a project you haven't touched for six weeks. The code is fine. But why does a reset link expire after an hour? Somebody decided that, for a good reason, in a chat that's long gone. So you explain the project to Claude again, and it guesses at the rest.

**loremason keeps the why next to the code.** Decisions, questions, findings and tasks become short markdown files in your repo, linked to the reasons behind them. Any session can pick up where the last one stopped, and so can you.

## Change your mind, and see what that touches

A password reset link should last an hour. No, a day. Which tasks need another look?

<p align="center"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/when-it-changes-dark.svg"><img src="docs/images/when-it-changes-light.svg" alt="A requirement changes from an hour to a day. The two tasks that implement it are marked for another look. Other work isn't." width="100%"></picture></p>

That's real output, shortened. Tasks link to the requirements they carry out, and the `mason` command follows those links. What to do about it is up to you.

## You decide, agents build

<p align="center"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/how-it-goes-dark.svg"><img src="docs/images/how-it-goes-light.svg" alt="You say what you want, agents write it up, you accept it, agents plan, build and review, and you merge." width="100%"></picture></p>

Agree on the requirements, start the build and go for a walk. Agents split the work into small steps, write the code and tests, and review it, all on its own branch. They ask you nothing on the way, but Claude Code may ask before running a command you haven't allowed. If a task gets stuck, they carry on with those that don't need it, and leave you a list of what to look at.

Just talk to Claude:

| You say | You get |
|---|---|
| "Keep that as an idea: a dry run for every command" | A thought that outlives the chat |
| "Record that we keep the old API" | A decision with its reasons and the options you turned down |
| "Draft the PRD for billing" | A PRD (product requirements document) for you to read and accept |
| "Build prd_3ynd38 for myapp" | A branch with code and tests, already reviewed |
| "Re-check what `mason stale` lists" | Old conclusions, looked at again |

## Isn't that what CLAUDE.md is for?

Keep `CLAUDE.md` for how to work in your repo, such as build commands and style. It's a poor memory:

| | `CLAUDE.md` | loremason |
|---|---|---|
| **Loaded** | Whole, in every session | One record at a time, when it's needed |
| **When a requirement changes** | An old note looks as true as a new one | `mason stale` lists the tasks built on it |
| **Holds** | Rules | Decisions, questions, findings and tasks, with their links |

**It isn't for everything.** It suits one developer whose project has outgrown a single session. A small script isn't worth the reading. This is version 0.0.1, so the record format may change.

## Quick start

You need [Claude Code](https://code.claude.com/docs/en/overview) and [Go](https://go.dev/dl/) 1.21 or later.

**1. Install the commands** (`mason`, `sparky` and `foreman`) in a terminal:

```sh
go install github.com/andycondon/loremason/cmd/...@latest
mason --version
```

If `mason` isn't found, add this to your shell's profile and open a new terminal:

```sh
export PATH="$(go env GOPATH)/bin:$PATH"
```

**2. Install the plugins**, which teach Claude Code to use the commands:

```sh
claude plugin marketplace add andycondon/loremason
claude plugin install loremason@loremason   # keeps the records: always install it
claude plugin install foreman@loremason     # plans, builds and reviews code
claude plugin install sparky@loremason      # only for electronics
```

**3. Set up your project.** In the top folder of its repo:

```sh
mason init
```

That folder is now your *workspace*. Its settings are in `.loremason/`, and your records will go in `graph/`. Commit both.

**4. Try it.** Start Claude Code there and type these, one at a time:

```text
Start an initiative called "Home page"
Capture a question: do we need a dark mode?
```

An *initiative* is a goal that groups the work. Now run this in the same folder:

```sh
mason where home-page
```

There it is. Close the session, come back next month, and it will still be there:

```text
open questions
  q_swc75s  question  -  Do we need a dark mode?
```

<details>
<summary>What else you may need, and how to update</summary>

- Reading datasheets needs Poppler. Moving tasks to GitHub issues needs [`gh`](https://cli.github.com/).
- To update, repeat step 1. Then run `claude plugin marketplace update loremason`, and `claude plugin update` for each plugin, such as `loremason@loremason`.

</details>

## Where to go next

| What you want to do | Guide |
|---|---|
| Take an idea to merged code (start here) | [From an idea to finished work](docs/guide/idea-to-finished-work.md) |
| Write down, find or change a record | [Adding and changing records](docs/guide/records-and-links.md) |
| See what's left, or why | [Asking where work stands, and why](docs/guide/answering-questions.md) |
| Deal with something that changed | [Keeping work up to date](docs/guide/staying-current.md) |
| Have a PRD built | [Building from a PRD](docs/guide/build-runs.md) |
| Approve each step of a single task | [Building one task yourself](docs/guide/building-one-task.md) |
| Keep a task as a GitHub issue | [Tracking tasks on GitHub](docs/guide/tracking-tasks-on-github.md) |
| Check that a circuit gets enough voltage | [Adding datasheets and checking a power path](docs/guide/parts-and-margin-checks.md) |

To look something up: [commands, skills and agents](docs/reference/commands-and-skills.md), [settings](docs/reference/configuration.md), and the rules for [records](docs/reference/records.md), [parts](docs/reference/parts-and-boms.md) and [margin checks](docs/reference/margin-checks.md). For how it works underneath, start with [What loremason is made of](docs/internals/what-loremason-is.md). To change loremason, read [Developing loremason](docs/development.md).

*lore: everything your project knows, and why. mason: the one who builds with it.* loremason is built with loremason.

## Licence

[MIT](LICENSE)
