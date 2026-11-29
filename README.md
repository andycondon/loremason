<img src="docs/images/loremason-icon.png" alt="loremason icon: a beaver with crab claws in a cap and tool belt, laying code blocks into a wall" width="160" align="right">

# loremason

*lore: everything your project knows, and why. mason: the one who builds with it.*

**Build real projects with Claude Code without losing the thread.**

AI agents are good at writing code and bad at remembering why. Once a project outgrows a single session, the same problems keep coming back:

- the reasons behind a choice disappear with the chat they were made in;
- a vague task gets a confident guess, and you find out at review;
- you re-explain the same context to every new session;
- an assumption changes, and nothing tells you which work relied on it.

loremason paves the way for keeping a project on course:

- **A build loop.** You agree what to build and how the code should be shaped. A planner splits that into small, exact steps that cheaper models can build, and an independent reviewer checks the result.
- **A memory you can read.** Tasks, decisions, questions and findings are short linked Markdown files in your repo. Any session, or any person, can pick up where the last one left off.
- **Only the calls that need you.** When a belief changes, loremason lists exactly the work that rests on it, so you re-check that and nothing else.

It's made for solo developers using Claude Code. The records and the `mason` command don't depend on Claude Code, so other agents can follow later.

### What it looks like

A session working on a small app, one feature at a time. Lines starting with `>` are what you type.

```
> Start an initiative for user accounts
    an initiative: what it's for and what done looks like
> Write up a task to let users reset their password
    a task: why it matters, what's in scope, and how we'll know it works
> Capture a question: should reset links expire after an hour or a day?
    a question for you to decide; mason where lists it until it's answered
> Draft the code model for the task
    the types, where they live, and which tests prove each criterion
    you review it before any code is written
> Plan it
    loremason:planner splits the model into small steps, and flags anything it leaves open
> Build the steps
    loremason:implementer builds each step on a branch, on a cheaper model where it can
> Review it
    loremason:reviewer checks the change against the task, not the author's reasoning
> Fix what the review found and open a PR
    you read the pull request and merge it
> Record that the email service allows 100 sends an hour
    a finding, linked to this session; if it's ever revised, mason stale lists what relied on it
> Where are we on user accounts?
    mason where: what's in progress, blocked and still open
```

You make the calls: what to build, the answers to open questions, how the code should be shaped, and whether to merge. The agents do the rest, and the records keep track of why.

> **Status: early.** loremason is being built with itself, milestone by milestone. Nothing here is stable yet.

## Quick start

Needs [Go](https://go.dev/dl/) 1.21 or later. The toolchain named in `go.mod` (Go 1.27) is fetched automatically.

```sh
go install github.com/andycondon/loremason/cmd/mason@latest
export PATH="$(go env GOPATH)/bin:$PATH"   # add to your shell profile if `mason` isn't found
mason --version
```

A workspace is any folder with a `.loremason/config.yaml` naming the loremason version it uses:

```sh
mkdir my-graph && cd my-graph
mkdir .loremason && echo "version: 0.0.1" > .loremason/config.yaml

mason new initiative --title "Smoke test"                      # prints graph/initiative/ini_….md
mason new task --title "Make the widget blue" --part-of smoke-test
mason sync                                                     # pin links and write the pages
mason validate                                                 # check every record; exits 1 on errors
mason where smoke-test                                         # what's in progress, blocked and open
```

Records are Markdown files with YAML front matter under `graph/<type>/`. Edit them in your editor, then run `mason sync`. `mason` finds the workspace by walking up from the current folder, the way git finds `.git`. Set `LOREMASON_WORKSPACE` to point it at another.

## Using it with Claude Code

loremason ships as a Claude Code plugin with the record skills, three agents and a session-start hook:

```
/plugin marketplace add andycondon/loremason
/plugin install loremason@loremason
```

Install `mason` first (above), since the skills call it. `promote-task` also needs the [GitHub CLI](https://cli.github.com/) (`gh`). Skills are namespaced by the plugin, for example `/loremason:new-task`, and most trigger from a plain request:

| Skill | Ask for example | Writes |
|---|---|---|
| `new-initiative` | "Start an initiative for the billing rewrite" | an initiative, with its purpose and goals |
| `capture-question` | "Capture a question: do we keep the old API?" | a question, part of the initiative |
| `new-task` | "Write up a task to add retries" | a task, part of the initiative, with its outcome and approach |
| `record-finding` | "Record that the cache is never warm on deploy" | a finding, attached to this session |
| `recheck` | "Re-check what `mason stale` lists" | for each link: drop it, retarget it, record that it still holds, or revise the record |
| `promote-task` | `/loremason:promote-task <task> [owner/repo]` (run only by you) | a GitHub issue, and an artifact the task is `tracked_in` |

Each skill finishes with `mason sync` and `mason validate` and reports the new record's ID. The agents are `loremason:planner`, which cuts an accepted code model into step briefs, `loremason:implementer`, which builds one, and `loremason:reviewer`.

The hook names each Claude session to `mason` (`LOREMASON_SESSION`), so findings recorded in it trace back to the session and its initiative. It prints one line of context at startup, including a warning if `mason` isn't on your `PATH`.

Plugin updates aren't automatic for this marketplace. Turn auto-update on in `/plugin` under Marketplaces, or update by hand there.

## Everyday commands

| Command | Does |
|---|---|
| `mason new <type> --title "…"` | Create a record and print its path. Links are flags named after the type's edges (`--part-of`, `--blocked-by`, …), each repeatable. `mason new <type> --help` lists them |
| `mason sync` | Pin links, record fingerprints and regenerate the pages. Run it after editing records |
| `mason validate` | Check every record against its schema and the graph |
| `mason show <id>` | Print a record and its links in both directions |
| `mason find <words>` | List the records whose title or body has all the words |
| `mason where <initiative>` | Show what's in progress, blocked and open in an initiative |
| `mason dependents <id>` | List what relies on a record, directly or through others |
| `mason stale` | List links that need a re-check because their target changed |
| `mason recheck <id> <target>` | Show what changed in a link's target, or with `-m` record that it still holds |
| `mason revise <id>` | Open a new revision before changing a record's meaning |
| `mason reopened` | List commitments resting on a belief that has fallen |

An `<id>` is a record's ID, such as `task_v6420t`. Link flags on `mason new` also take an initiative's slug. Run `mason <command> --help` for a command's flags.

| Variable | Means |
|---|---|
| `LOREMASON_WORKSPACE` | Use this workspace instead of searching up from the current folder |
| `LOREMASON_SESSION` | The session's name; `new` and `recheck` attach each finding and evidence to its activity. The plugin's hook sets it |
| `LOREMASON_INITIATIVE` | The session's initiative. `mason new --initiative` overrides it |
| `LOREMASON_ACTOR` | Who ran the session |

[docs/conventions.md](docs/conventions.md) is the short guide to working in a workspace: IDs, links, revising, re-checking, and who decides. Each type's fields are defined by a JSON Schema in [`schema/`](schema/), and [`schema/types.yaml`](schema/types.yaml) holds the rest: ID prefixes, which edges point where, and which fields make up a record's meaning.

## Developing

```sh
go test ./...                       # run the tests
go test ./internal/check -update    # rewrite the expected diagnostics of the check fixtures
go run ./cmd/mason --version        # run without installing
go install ./cmd/mason              # install from your clone
claude --plugin-dir .               # run Claude Code with the plugin loaded from your clone
```

With `--plugin-dir`, edits to skills, agents and the hook take effect in the next session or after `/reload-plugins`. Run `mason` against a scratch workspace while you develop, never your real one.

[docs/development.md](docs/development.md) covers how the code is organised, the principles it follows, and the loop for building a milestone.

## How it works

Each record is a Markdown file with YAML front matter under `graph/<type>/`, linked to the records it relies on. The files are the source of truth: readable in an editor, reviewable in a pull request, and mergeable like code. `mason` checks them against their schemas and answers questions such as "what is stale?" and "what relies on this?" from a SQLite index it builds from the files. Links are pinned to the version of the record they point at, so when a record changes, everything that relied on it is flagged for a re-check.

## Design

| Part | What it covers |
|---|---|
| [1. The model](docs/context-graph/01-model.md) | The record types, how they link, and the principles behind them |
| [2. The landscape](docs/context-graph/02-landscape.md) | How others solve the same problems, and what we borrowed |
| [3. The implementation](docs/context-graph/03-implementation.md) | Files, schemas, pins and fingerprints, the index, and the `mason` command |

## Licence

[MIT](LICENSE)
