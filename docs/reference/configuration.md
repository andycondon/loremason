# Configuration

loremason reads its settings from three places:

| Where | What it sets | Read by |
|---|---|---|
| [`.loremason/config.yaml`](#loremasonconfigyaml), in the workspace | Products, toolsets, GitHub and review settings | `mason` and `sparky` |
| [Environment variables](#environment-variables) | The workspace, the session and who is working | `mason`, and some by `sparky` |
| [`.loremason.yaml`](#loremasonyaml), at the top of any git repo | How that repo's docs are checked | `foreman docs check` |

## `.loremason/config.yaml`

`mason init` creates this file with only a `version`. This one has every key:

```yaml
version: 0.0.1
review: tools/review.sh
allow:
  - "*.comments.json"
issues:
  expiry: 1h
  fetch: on
products:
  myapp: ../myapp
toolsets:
  myapp:
    - toolset: go
      paths: [server]
      commands:
        build: make build
      fixers:
        - name: imports
          run: goimports -w .
      skip: [mutate]
      measure: go test -tags mutate -run Mutate ./...
```

When the file has a fault or an unknown key, every `mason` and `sparky` command that uses the workspace refuses to run and names it. An older `mason` therefore refuses a newer key.

| Key | What it accepts | Default |
|---|---|---|
| `version` | The version of loremason the workspace uses. Required. A version other than the running one only gives a warning, and no command updates it | written by `mason init` |
| `review` | A command that opens a record for review. `mason show <id> --review` prints it with the record's ID, ready to run | none, and `--review` fails |
| [`allow`](#allow) | A list of file name patterns | none |
| `issues.expiry` | How long a fetched GitHub issue is used before GitHub is asked again: a Go duration above zero, such as `5m` or `1h`. `mason gate` always asks | `5m` |
| `issues.fetch` | `on`, or `off` to never ask GitHub, even with `--refresh` | `on` |
| [`products`](#products) | Product ids, each with a folder | none |
| [`toolsets`](#toolsets) | Product ids, each with a list of toolsets | none |

With fetching off, `mason` uses the last copy it fetched. `where`, `show` and `gate` say so, and `gate` refuses an issue it has no copy of.

### `allow`

`mason` reports any file in a folder of records that isn't a record, unless its name starts with a `.`. List patterns here for files that another tool keeps beside them.

A pattern is matched against the file's name, and case counts. `*`, `?` and `[...]` work as in Go's `path.Match`. A pattern is refused when it contains a `/`, ends in `.md` or is malformed.

These are reported whatever the patterns say: a file ending in `.md`, a folder, a broken symlink, and a file directly in `graph/`.

### `products`

A product is a repository that loremason helps to build, or that holds files your records point to.

- **The id** has only lowercase letters, digits and `-`, and doesn't start with `-`.
- **The folder** is the product's checkout. A relative one starts from the workspace's main checkout, so it means the same from a git worktree. Without git, it starts from the workspace. Write `.` when the workspace is the product's own repository. A folder that is empty, has spaces around it or starts with `~` is refused.

A folder that doesn't exist isn't refused. [`mason validate`](parts-and-boms.md) warns when a record names a file there that it can't find or open. A build run refuses a product that isn't listed.

### `toolsets`

A *toolset* is the set of commands a build uses for one kind of file. A product can list each of foreman's three once:

| Toolset | Files | Tools |
|---|---|---|
| `go` | `*.go`, `go.mod`, `go.sum` | `format`, `build`, `check`, `api`, `test`, `gofmt`, `tidy`, `symbols`, `lookup`, `mutate` |
| `javascript` | `*.js`, `*.mjs` | `symbols` |
| `markdown` | `*.md` | `check` (only warns), `rumdl`, `symbols` |

`mason toolset <product> <file>` prints the command behind each tool. `mason install-toolsets` installs what they need.

Each entry under a product takes these keys:

| Key | What it accepts |
|---|---|
| `toolset` | The name of a toolset. Required |
| `paths` | The folders or files it covers in the product, such as `server`, or `.` for all of it. Required. An absolute path, `..`, `~` and forms such as `./server` are refused |
| `commands` | Your own command for a tool, by the tool's name |
| `fixers` | More commands that fix files, each with a `name` and a `run`. The name can't be that of a tool the toolset has, of another fixer, or any of `format`, `build`, `check`, `api`, `test`, `symbols`, `lookup` and `mutate`. With `measure` set, it can't be `measure` either |
| `skip` | Only `[mutate]`, to leave out mutation testing |
| `measure` | One slow measurement for the product, written for the whole checkout |

The product has to be under `products` too. A toolset or tool that foreman doesn't have, a wrong `skip` and a fixer named like a tool are refused later: by a build run, `mason toolset` or `mason install-toolsets`.

**What a build run uses.** For each brief (one part of a task), it runs the fixers, then `format`, `build` and `check`, then the brief's own test. It runs `mutate` once for each task. Its planner is told to run `symbols`. It doesn't run `test`, `api`, `lookup` or `measure`, so setting those changes nothing in a run. An agent is told to find the command for all the tests in the product's development guide.

**When files fall under two toolsets.** `markdown` gives way to the other one. Any other two are refused: `mason toolset` fails, and so does a brief with files of both.

**Writing `mutate`.** The command finds the commit to compare with in the shell variable `base`. A run stops it after two minutes.

**Writing `measure`.** It has to contain `./...`, as an argument the command reads as Go packages. Nothing checks more than that.

## Environment variables

`mason` reads all of these, `sparky` the first and those named below the table, and `foreman` none.

| Variable | What it sets | When unset |
|---|---|---|
| `LOREMASON_WORKSPACE` | The workspace to use. Refused when the folder has no `.loremason` folder. `mason init` ignores it, with a warning | The nearest workspace in this folder or above |
| `LOREMASON_SESSION` | The session's name, on one line. New findings, ideas, evidence and tasks are linked to it once it has an initiative. Blank counts as unset | `CLAUDE_CODE_SESSION_ID` |
| `CLAUDE_CODE_SESSION_ID` | The same, set by Claude Code | No session: ideas and tasks need `--part-of`, and findings and evidence stay unattached |
| `LOREMASON_ACTOR` | Who is working, noted in the session and when a status is set. It can't contain spaces. `mason status --by` wins over it | Nobody is noted |
| `LOREMASON_ISSUES_FETCH` | `on` or `off`, in place of `issues.fetch`. Most `mason` commands refuse any other value | `issues.fetch` decides |

`sparky accept` takes no approval while any of these is set, even to nothing: `CLAUDE_CODE_SESSION_ID`, `CLAUDECODE`, `AI_AGENT`, `CODEX_SANDBOX`, `CODEX_SANDBOX_NETWORK_DISABLED`, `CURSOR_AGENT` and `GEMINI_CLI`.

`mason` asks GitHub through the `gh` program, which uses its own login and settings.

## `.loremason.yaml`

This file stands beside the repo's `.git`. Only `foreman docs check` needs it, and fails without it.

```yaml
docs:
  areas:
    - {paths: [docs/guide], kind: guide, max_words: 600}
    - {paths: [README.md], kind: readme}
  linters:
    - name: style
      run: vale docs
      warn_only: true
  programs:
    - {name: myapp, run: go run ./cmd/myapp}
  pass_over:
    - myapp old-command
```

Only `docs` is required, and `docs: {}` is enough. An unknown key is refused.

| Key | What it accepts |
|---|---|
| `areas` | The kind of page in some folders. Agents writing docs are told to use it, and rechecks read these pages |
| `areas[].paths` | Folders or pages from the repo's top level, or `.` for all of it. Required. The longest path that holds a page decides. One listed twice, or outside the repo, is refused |
| `areas[].kind` | `readme`, `guide`, `internals`, `runbook` or `reference`. Required |
| `areas[].max_words` | A whole number of 1 or more. Default by kind: `guide` 600, `readme` and `internals` 1000, `reference` 1500. A `runbook` or a page in no area has 2500 |
| `linters` | Commands to run from the repo's top level. One that exits with anything but 0 fails the check |
| `linters[].name`, `linters[].run` | The linter's name, used once, and its shell command. Both required |
| `linters[].warn_only` | `true` to only warn. Default `false` |
| `programs` | Programs whose commands and flags the pages name. The check compares them with what `--help` prints |
| `programs[].name`, `programs[].run` | The word a page types, used once, and the command that runs the program. Both required |
| `pass_over` | Paths, commands and flags the check should not report, each written as the check prints it |

A page over its word limit gives only a warning. Words inside Mermaid diagrams don't count.

A `runbook` page gives a warning until its front matter has `last_followed: YYYY-MM-DD`, the day somebody last followed it.
