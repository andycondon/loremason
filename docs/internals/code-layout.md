# How the code is organised

loremason is one Go module with three programs, a core they share, and two packs. This page shows the parts, follows one command through them, and says which package to open for what. If you're going to change the code, [Developing loremason](../development.md) has the rules. [What loremason is made of](what-loremason-is.md) shows the programs, plugins and packs from the outside.

## How it works

### The parts, and which may use which

An arrow means "imports". Blue marks the programs.

```mermaid
flowchart TD
  foremancmd["<b>cmd/foreman</b><br/>tools for code<br/>and docs"]:::cmd
  mason["<b>cmd/mason</b><br/>the commands<br/>for records"]:::cmd
  sparkycmd["<b>cmd/sparky</b><br/>checks margins<br/>and drawings,<br/>accepts drawings"]:::cmd
  foreman["<b>packs/foreman</b><br/>issues, toolsets,<br/>build runs, docs"]
  subgraph sparky["packs/sparky"]
    direction LR
    schema["<b>schema</b><br/>the chain type"]
    margin["<b>margin</b><br/>its calculations"]
    kicad["<b>kicad</b><br/>reads a KiCad<br/>drawing"]
    circuit["<b>circuit</b><br/>the intended<br/>circuit, and<br/>its checks"]
    kicad --> circuit
  end
  core["<b>the core</b><br/>internal/ (its code)<br/>and schema/ (its<br/>record types)"]
  foremancmd --> foreman
  mason --> foreman
  mason --> schema
  sparkycmd --> schema
  sparkycmd --> margin
  sparkycmd --> kicad
  sparkycmd --> circuit
  foreman --> core
  sparky --> core
  mason --> core
  classDef cmd fill:#cfe3ff,stroke:#2f6db5,color:#111
  style sparky fill:none,stroke:#888
```

The other two programs import the core as well. The arrows that are missing matter most: the core imports no pack, and a pack imports no other pack. `mason` has sparky's record type so that it can check a chain, but none of its calculations. Lint rules in `.golangci.yml` refuse an import that would add one.

Inside the core there's less order. Most of its packages may import each other, as long as Go finds no cycle.

### One command, from its arguments to the file

The example project in loremason's tests has a task, `task_9w4hzd`. We ran this on a synced copy of it, with the task in progress (here and below, we left out a warning about the copy's version):

```text
$ mason progress done task_9w4hzd
task_9w4hzd: in_progress -> done
```

In the task's file, one line changed. The blue box is the command itself: `cmd/mason/progress.go`, with the steps it shares with `mason status` in `status.go`. The white ones are packages of the core.

```mermaid
flowchart TD
  args(["progress done<br/>task_9w4hzd"])
  cli["<b>cli</b><br/>finds the command,<br/>reads its flags"]
  progress["<b>cmd/mason</b><br/>asks three<br/>packages in turn"]:::cmd
  workspace["1. <b>workspace</b><br/>finds the folder<br/>and locks it"]
  check["2. <b>check</b><br/>has the records<br/>loaded, lists<br/>what is wrong"]
  pinning["3. <b>pinning</b><br/>plans the<br/>change, then<br/>writes it"]
  links["<b>graph</b><br/>reads the files<br/>and connects the links"]
  splice["<b>splice</b><br/>replaces the<br/>field's lines"]
  file[("graph/task/<br/>task_9w4hzd.md")]
  args --> cli --> progress
  progress --> workspace
  progress --> check --> links -->|reads| file
  progress --> pinning --> splice -->|"new text for"| file
  classDef cmd fill:#cfe3ff,stroke:#2f6db5,color:#111
```

Two of the packages `graph` uses matter here. `record` parses the YAML header, and `registry` knows the record types, so it can say which fields are links.

`pinning` first makes the change in memory and has the records checked with it. That's how a wrong value is refused before anything is written:

```text
$ mason progress doing task_9w4hzd
task_9w4hzd: not changed: setting this task's progress to doing would give: `progress` is `doing`; it must be one of todo, in_progress, blocked, done; did you mean `done`?
```

That list of values isn't in the Go code. It comes from `schema/task.json`.

If the change is fine, `pinning` writes the whole new file beside the old one and renames it into place. If it sees that somebody edited the file in the meantime, it writes nothing. The command then syncs, as `mason sync` does.

### Reaching git, GitHub and the database

A package that talks to something outside the process, such as git, is called an *adapter*. Most other packages may not import one. They take the answer as a value, or ask through an interface that the program fills in.

This is how `mason where` gets the state of a GitHub issue. A solid arrow is a call, and a dotted one is `mason` putting the parts together.

```mermaid
flowchart LR
  mason["<b>cmd/mason</b>"]:::cmd
  observe["<b>observe.Provider</b><br/>the core's<br/>interface for<br/>outside state"]
  issues["<b>foreman/issues</b><br/>implements it,<br/>keeps a cache"]
  tracker["<b>foreman/tracker</b><br/>an interface for<br/>issue trackers"]
  github["<b>tracker/github</b><br/>the adapter:<br/>runs gh"]
  mason -->|asks| observe --> issues --> tracker --> github
  mason -.->|builds| issues
  mason -.->|builds| github
  classDef cmd fill:#cfe3ff,stroke:#2f6db5,color:#111
```

So the core's code never calls GitHub, and a test can put a stand-in at either interface.

The adapters are `internal/vcs` for git, `internal/index` for SQLite, `internal/pdftext` for Poppler's `pdftotext`, foreman's `tracker/github`, `toolset/shell`, `gosymbols/goload`, `ctags` and `buildrun/gitrepo`, and sparky's `kicad`, which runs `kicad-cli`. Two packages break the rule: `page` and `session` import `index`, and a comment in each leaves that for later.

## Where to look in the code

Start with `internal/graph/graph.go`, then `load.go` beside it, then `internal/check/check.go`. `go doc ./internal/graph` prints what a package says about itself, and works for almost every one below.

| To change                                                                     | Open, in `internal/`                                                                      |
| ----------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------- |
| How a file is read, or a type is defined                                      | `record`, `registry`, `id`, and `schema/` at the top of the repo                          |
| What a record or a link means                                                 | `graph`, `fingerprint`                                                                    |
| What `mason validate` reports                                                 | `check`, `diag`                                                                           |
| What a command writes                                                         | `pinning` and `splice` for existing records, `graph/create.go` and `publish` for new ones |
| What `where`, `show` and `find` answer                                        | `index`, `observe`                                                                        |
| The pages `mason pages` writes                                                | `page`, `mdlink`                                                                          |
| How a PDF's text is read                                                      | `pdftext`                                                                                 |
| The extraction file's format and checks, and the new part record made from it | `extraction`                                                                              |
| How a part record's sections, tables and rows are laid out                    | `partrecord`                                                                              |
| What a reread keeps, changes and reports, the title included                  | `reread`, `retitle`                                                                       |
| How a spot check's report is read and filed                                   | `spotcheck`                                                                               |
| Whether two texts say the same, and the quantities in a text                  | `wording`                                                                                 |
| How a rating's Value cell is written: its labels, ranges and notes            | `ratingcell`                                                                              |
| How a number is found in text, however it's written                           | `number`                                                                                  |
| Workspaces, sessions and versions                                             | `workspace`, `session`, `version`                                                         |
| Help, flags and wording                                                       | `cli`, `suggest`, `words`                                                                 |
| Comparing texts or tables of symbols                                          | `textdiff`, `symbols`                                                                     |
| Workspaces and helpers for tests                                              | `testws`, `slowtest`, `observe/observetest`                                               |

| To change                                         | Open, in `packs/`                                         |
| ------------------------------------------------- | --------------------------------------------------------- |
| foreman's commands in `mason`                     | `foreman` itself                                          |
| Issues: fetching, keeping and showing them        | `foreman/tracker`, `foreman/issuecache`, `foreman/issues` |
| What `mason run` does in a build                  | `foreman/buildrun`                                        |
| Which tools a language uses                       | `foreman/toolset`                                         |
| `foreman docs`                                    | `foreman/docscheck`, `foreman/repoprofile`                |
| `foreman`'s lists of symbols, and its code lookup | `foreman/gosymbols`, `foreman/ctags`, `foreman/mcpfilter` |
| The margin check                                  | `sparky/margin`, `sparky/schema`                          |
| `sparky check`, with its part swap, and `sparky accept` | `sparky/circuit` |
| How a KiCad drawing is read | `sparky/kicad` |

`cmd/mason/foreman.go` and `cmd/mason/provider.go` join foreman to `mason`, and `cmd/mason/types.go` adds the record types.
