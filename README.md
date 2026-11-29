<img src="docs/images/loremason-icon.png" alt="loremason icon: a beaver with crab claws in a cap and tool belt, laying code blocks into a wall" width="160" align="right">

# loremason

A context graph for AI agent work: small, typed, linked records in plain files that track what we believe and why, what we chose to do, and what to reopen when a belief turns out to be wrong. `mason` is the command that creates, checks and queries them.

> **Status: early.** The tool is being built up milestone by milestone. Nothing here is stable yet.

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

loremason ships as a Claude Code plugin with the record skills, two agents and a session-start hook:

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

Each skill finishes with `mason sync` and `mason validate` and reports the new record's ID. The agents are `loremason:implementer` and `loremason:reviewer`.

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

## Why

Agents doing real work need the right context at the right moment. Hand-kept notes go stale, mix everything together, and rely on someone remembering what matters. loremason replaces them with records that:

- **trace every claim** back to the evidence and source behind it;
- **know what a change touches**, so a fallen belief reopens only the work built on it;
- **stay quiet**, so most changes are handled by agents and a person sees only proposals worth their attention;
- **survive interruption**, so any agent can pick up where another left off, from the files alone.

The files are the source of truth: readable in an editor, reviewable in a pull request, and mergeable like code. A SQLite index built from them answers questions such as "what is stale?" and "what relies on this?".

## Design

| Part | What it covers |
|---|---|
| [1. The model](docs/context-graph/01-model.md) | The record types, how they link, and the principles behind them |
| [2. The landscape](docs/context-graph/02-landscape.md) | How others solve the same problems, and what we borrowed |
| [3. The implementation](docs/context-graph/03-implementation.md) | Files, schemas, pins and fingerprints, the index, and the `mason` command |

## Licence

[MIT](LICENSE)
