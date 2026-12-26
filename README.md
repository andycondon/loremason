<p align="center"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/hero-dark.svg"><img src="docs/images/hero-light.svg" alt="loremason: a project's decisions, requirements and tasks, linked and under version control. An arch of stones, from idea to code, with a decision as the keystone." width="100%"></picture></p>

<p align="center"><b><a href="#quick-start">Quick start</a></b> · <b><a href="docs/guide/idea-to-finished-work.md">First project</a></b> · <b><a href="#where-to-go-next">Guides</a></b> · <b><a href="docs/internals/what-loremason-is.md">How it works</a></b></p>

loremason keeps a project's decisions, requirements and tasks as linked markdown files under version control, in the code's repo or one of their own. When a requirement changes, the links show which work was built on it.

Claude Code writes the files during ordinary conversation and reads them back in later sessions, while the `mason` command checks them and follows the links.

## An example

Take a password reset feature, where one requirement says that a reset link works for an hour and two tasks are built on it. Later, the requirement changes to a day.

<p align="center"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/when-it-changes-dark.svg"><img src="docs/images/when-it-changes-light.svg" alt="A requirement changes from an hour to a day. The two tasks that implement it are marked for another look. Another requirement and its task are not. Below, mason stale lists the two tasks." width="100%"></picture></p>

`mason stale` lists both tasks (shortened here), including the one that's easy to forget: the email says how long the link works.

This works because each task records the version of the requirement it was written for, much as a project pins a library's version. loremason only points at the tasks, and a person decides whether they need work.

## Keeping records

Most records start as a sentence to Claude:

| Said to Claude | What it leaves behind |
|---|---|
| "Keep that as an idea: a dry run for every command" | An idea, for later |
| "Record that we keep the old API" | A decision, with its reasons and the options turned down |
| "Draft the PRD for billing" | A PRD (product requirements document), to read and accept |
| "Re-check what `mason stale` lists" | Each listed task updated, or a note of why it still holds |

Agents only propose decisions and requirements, and a person accepts them.

## Building from them

The `foreman` plugin turns an accepted PRD into code on a separate branch, with agents that plan small steps, write the code and tests, and review them.

<p align="center"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/how-it-goes-dark.svg"><img src="docs/images/how-it-goes-light.svg" alt="A person describes the work, agents write it up, the person accepts it, agents plan, build and review, and the person merges." width="100%"></picture></p>

A build asks no questions, though Claude Code may ask before it runs a command that hasn't been allowed. A task that gets stuck is set aside while the tasks that don't need it carry on, and the build ends with a list of what to look at before merging. The plugin is optional, since the records work without it.

## Where it fits, and where it doesn't

**`CLAUDE.md` still has its place.** Claude Code loads it whole in every session, which suits short rules such as build commands. Records are read one at a time, when they're needed, so a project can have hundreds.

**Not every change is traced.** Tasks link to the requirements they carry out, so a changed requirement is noticed, but a changed decision isn't yet.

**It's meant for one developer** whose project has outgrown a single session, and is more than a small script needs. At version 0.0.1, the file format may still change.

## Quick start

loremason needs [Claude Code](https://code.claude.com/docs/en/overview) and [Go](https://go.dev/dl/) 1.21 or later.

**1. Install the commands** (`mason`, `sparky` and `foreman`):

```sh
go install github.com/andycondon/loremason/cmd/...@latest
mason --version
```

If `mason` isn't found, add this to the shell's profile and open a new terminal:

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

**3. Set up a project.** In the top folder of the repo for the records:

```sh
mason init
```

That folder is now a *workspace*, with its settings in `.loremason/` and its records in `graph/`. Commit both.

**4. Try it.** Start Claude Code there and type these, one at a time:

```text
Start an initiative called "Home page"
Capture a question: do we need a dark mode?
```

An *initiative* is a goal that groups work. In the same folder, run:

```sh
mason where home-page
```

The output includes the question, now a file in `graph/`:

```text
open questions
  q_swc75s  question  -  Do we need a dark mode?
```

<details>
<summary>Optional tools, and how to update</summary>

- Reading datasheets needs Poppler. Moving tasks to GitHub issues needs [`gh`](https://cli.github.com/).
- To update, repeat step 1. Then run `claude plugin marketplace update loremason`, and `claude plugin update` for each plugin, such as `loremason@loremason`.

</details>

## Where to go next

| Task | Guide |
|---|---|
| Take an idea to merged code (start here) | [From an idea to finished work](docs/guide/idea-to-finished-work.md) |
| Write down, find or change a record | [Adding and changing records](docs/guide/records-and-links.md) |
| See what's left, or why | [Asking where work stands, and why](docs/guide/answering-questions.md) |
| Deal with something that changed | [Keeping work up to date](docs/guide/staying-current.md) |
| Have a PRD built | [Building from a PRD](docs/guide/build-runs.md) |
| Approve each step of a single task | [Building one task by hand](docs/guide/building-one-task.md) |
| Keep a task as a GitHub issue | [Tracking tasks on GitHub](docs/guide/tracking-tasks-on-github.md) |
| Check that a circuit gets enough voltage | [Adding datasheets and checking a power path](docs/guide/parts-and-margin-checks.md) |

To look something up: [commands, skills and agents](docs/reference/commands-and-skills.md), [settings](docs/reference/configuration.md), and the rules for [records](docs/reference/records.md), [parts](docs/reference/parts-and-boms.md) and [margin checks](docs/reference/margin-checks.md). For how it works underneath, start with [What loremason is made of](docs/internals/what-loremason-is.md). To change loremason, read [Developing loremason](docs/development.md).

The name joins *lore*, what a project knows about itself, and *mason*, who builds with it.

## Licence

[MIT](LICENSE)
