# Developing loremason

Read this before you change loremason's code or docs. [How the code is organised](internals/code-layout.md) shows which package does what, and [context-graph/](context-graph/) has the design of the records.

## Check your work

| Command          | What it does                                                                                                    |
| ---------------- | --------------------------------------------------------------------------------------------------------------- |
| `make check`     | Everything a commit must pass, with the linters and the fast tests. It needs Go, `jq` and the `claude` command. |
| `make test`      | The fast tests alone, with the race detector.                                                                   |
| `make test-slow` | Every test, including those that run other programs.                                                            |
| `make bench`     | Compares the benchmarks with those where your branch left `main`.                                               |
| `make install`   | Installs `mason`, `sparky` and `foreman` from your clone.                                                       |

Run `make check` before you commit. CI (continuous integration) runs it and `make test-slow` on a pull request, unless only `docs/` and the Markdown files at the top of the repo changed.

## Principles

**Model the domain first.** Before you write a command or a check, name the types it works on and what each can answer. A link is an `Edge` with a target `Ref`, not a string in a map. A person reviews a new concept's types and methods before its code is written.

**Keep untyped data at the edges.** `record.Parse` wraps a file's YAML in `Map` and `Value` at once. `Record.Data` holds the same header as plain values, for the JSON Schema check and the index's copy of the header. Read it nowhere else.

**Ask the model, don't reach through it.** To compare two records, call `node.Identity()`, and don't work it out from the header. If callers reach more than two levels deep, or repeat a nil check or a string operation, the answer belongs in a method.

**Let the type declare it.** The packages `graph`, `index`, `check` and `pinning` don't name a record type or one of its fields in Go. When behaviour depends on the type, declare it in `schema/types.yaml` and read it through `registry.Type`. Prove it with a test that builds a type with other names, as `TestReadyAndOptionalSectionsComeFromTheType` does. Only the fields every record has may be named (`id`, `title`, `status`, `aliases`, `revisions`, `created`), and the names [listed below](#names-that-stay-in-go). Read a status with `Node.Status()`, because a type can keep it in another field.

**Load, then check.** `graph.Load` reports only what keeps a file, name or link out of the graph, such as a second record with the same ID. Whatever got in but is wrong is for a rule in `check` to find. When the schema can report a bad value, the loader skips it silently, so that it isn't reported twice.

**Keep workflows out of the graph.** That a task is tracked in an issue is a fact about the record. Promoting it is a workflow, and belongs in `packs/foreman`. The core learns an issue's state only through `observe.Provider`, and `packs/foreman/tracker` never imports `graph`.

**A pack only adds.** Its record types are data in `packs/<name>/schema/`, and `registry.Parse` refuses a pack that changes a core type. Its commands go in its own `cmd/<name>`; only foreman also has commands compiled into `mason`. A new pack needs its own lists in `.golangci.yml`, where a comment says which.

**Keep commands thin.** A `cli.Command` declares its arguments and flags, calls the domain, prints the result and returns an error. A rule, such as what counts as a valid title, lives in a domain package, so that every caller gets it.

**Read the environment and the clock in the commands.** Pass plain values down: a path, a session key, a `time.Time`. A variable's name, and any rule about which one wins, stay in the command too. The package checks the value it's given, and its tests pass values. Only a command's tests set loremason's variables, though any test may set `PATH` to find a stand-in program.

**Plan, then write.** A command that changes existing records first decides every change and says each in plain words, then applies them. That lets a test check the plan without writing a file. It leaves alone the files in `check`'s `Result.Broken`, the one place that decides whether a file is safe to write. Edits go through `splice`, which keeps every byte it wasn't asked to change, and each file is replaced in one step.

**Write messages for people.** An error about a record names the file, line and field, says what is wrong in plain words, and suggests a fix when one is likely. Wording that packages share is in `internal/words`.

## One home for each rule of syntax

Each of these is decided in one place, and other code calls it.

| What                                                                                                     | Where                              |
| -------------------------------------------------------------------------------------------------------- | ---------------------------------- |
| A reference, such as `bel_7k3m9q/s1@r2`                                                                  | `internal/graph/ref.go`            |
| Where a record's file is                                                                                 | `internal/graph/layout.go`         |
| A pinned link: `to`, `rev`, `fp`, `acked`, `via`                                                         | `internal/graph/pin.go`            |
| An entry in `revisions`                                                                                  | `internal/graph/revision.go`       |
| The trail `mason status` leaves on a record                                                              | `internal/graph/statusset.go`      |
| A status taken from another record, such as a requirement's from its PRD (product requirements document) | `internal/graph/heldstatus.go`     |
| Whether something a task waits on is finished                                                            | `internal/graph/work.go`           |
| Whether a task's link to a requirement counts                                                            | `internal/graph/requiredlink.go`   |
| Headings and code fences in a body                                                                       | `internal/graph/headings.go`       |
| A table in a body                                                                                        | `internal/graph/table.go`          |
| The list of requirements in a PRD's body                                                                 | `internal/graph/list.go`           |
| A held file's path and product, such as `iot:docs/a.pdf`                                                 | `internal/graph/heldfile.go`       |
| A field's path, such as `support[0].direction`                                                           | `record.Path` in `internal/record` |
| A number in text, in whatever form it is written                                                         | `internal/number`                  |
| The label words, ranges and notes of a rating cell                                                       | `internal/ratingcell`              |
| A volt, amp or ohm quantity, and those in a rating cell                                                  | `packs/sparky/margin/quantity.go`  |
| A part record's sections, tables and columns                                                             | `internal/partrecord`              |
| The extraction file's format                                                                             | `internal/extraction/format.yaml`  |
| A list's items in a body | `internal/graph/listitems.go` |
| Whether a drawn part's value is the intended one, however each is written, such as `4k7` or `100nF` | `packs/sparky/circuit/values.go` |

When a schema states the same rule, a test keeps the two in agreement, as `TestParseRefAgreesWithTheSchema` does. `TestCellValuesAgreesWithRatingcell` does the same for the two readers of a rating cell.

## Names that stay in Go

These are the exceptions in the four packages named above. Move one into `types.yaml` when a pack or another store needs a different name, not before.

| File                            | Names                                                                                                                                                                                                                                                             |
| ------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `internal/graph/belief.go`      | Beliefs are in Go on purpose: `support`, `direction`, `evidence`, `supports`, `disputes`, `undercuts`, `undermines`                                                                                                                                               |
| `internal/graph/create.go`      | `initiative`, `slug`, `generated_by`                                                                                                                                                                                                                              |
| `internal/graph/graph.go`       | `part_of`, `activity`, `generated_by`, `observed_at`                                                                                                                                                                                                              |
| `internal/graph/load.go`        | `evidence`                                                                                                                                                                                                                                                        |
| `internal/graph/outside.go`     | `url`, where an artifact's content is tracked                                                                                                                                                                                                                     |
| `internal/index/build.go`       | `initiative`, `slug`, `purpose`, `goals`, and a link's `role`                                                                                                                                                                                                     |
| `internal/index/stage.go`       | `accepted`, `part_of`                                                                                                                                                                                                                                             |
| `internal/index/where.go`       | the types `initiative`, `idea`, `prd`, `task`, `finding` and `bom_line`; the links `blocked_by`, `mentions` and `part`; the progress values `todo`, `in_progress` and `blocked`; and a bill of materials line's `quantity`, `candidates`, `selected` and `decide` |
| `internal/check/consistency.go` | `observed_at`                                                                                                                                                                                                                                                     |
| `internal/check/tracked.go`     | `artifact`, its `kind`, and the kind `issue`                                                                                                                                                                                                                      |
| `internal/pinning/pinning.go`   | `artifact`, its `kind` and `url`, and the kind `issue`                                                                                                                                                                                                            |

If you declare `url`, declare it together with `held_file`, because both say where an artifact's content is. `internal/session` and `cmd/mason` name initiatives and activities too, and the rule doesn't cover them.

## What the linters hold

`make check` runs golangci-lint with [`.golangci.yml`](../.golangci.yml), whose messages say what to do instead.

- **Imports:** which part of the code may use which. [How the code is organised](internals/code-layout.md) shows them.
- **Calls:** outside tests, nothing in `internal/` or `packs/` calls `os.Getenv`, `os.LookupEnv`, `os.Environ` or `time.Now`. The linters don't catch `Environ` on an `exec.Cmd`, which `vcs.LastCommitted` calls so that it can run git without `GIT_DIR` and similar variables. Only a command calls `registry.Parse`, which builds the types.
- **Tests:** a test that imports `os/exec` goes in a `*_slow_test.go` file with `//go:build slow`, so `make test` leaves it out. Helpers for such tests go in `internal/slowtest`. A fast test can still have the code it tests run a stand-in shell script, as those that use `sparkytest.FakeKiCad` or `sparkytest.FakeGit` do. A package of test helpers needs a name that ends in `test`, or the linters treat it as ordinary code.

To make an exception in the code, put `//nolint` with the linter's name and your reason on the line. Without a reason, the lint fails.

Reviewers have to catch what no linter does, such as:

- a variable named below the commands, or set in the tests of anything but a command
- a type named in generic code
- `tracker` importing `graph`
- a new package that runs other programs and isn't listed as an adapter

## Tests

Follow the [`foreman:testing-method`](../plugins/foreman/skills/testing-method/SKILL.md) skill. It says which layer proves a behaviour, and when to use a fake, a golden file or the `slow` tag. loremason adds:

- **Commands.** Foreman's commands are tested in `packs/foreman`, and `cmd/mason` tests only that it wires them in. Four behaviours are tested in `cmd/mason`, because it decides when to apply the rule. They are adding a requirement under an accepted PRD, filling in `part_of` from the session, making a new initiative the session's, and `mason gate` refusing an issue's address. Check the files or the returned error where you can, not printed text. Put new logic of this kind in a domain package.
- **A new check rule** needs a small workspace in `testdata/check/`, whose `want.txt` holds exactly what is reported. To accept changed wording, run `go test ./internal/check -update` and read the diff.
- **The worked example,** `testdata/worked-example/`, must check with no errors or warnings.
- **Other tests** write the records they need inline, with `internal/testws`, so that what they prove is on the page. A test that loads a workspace from a folder must fail if it holds no records, so that a wrong path can't pass.
- **Layout.** Test `load.go` in `load_test.go`, in the same order as the code, with sections marked `// ---- name ----`. Shared helpers go in `helpers_test.go`.
- **Assertions.** New tests use testify: `require` for setup, `assert` for checks. Don't rewrite an old test just for that.

## Doc comments

A comment must be true of the code as it is now.

- **Say what it's for, or how it differs from its neighbours.** `Node`, `Lookup` and `Resolve` all return a node, and their comments say which one to call.
- **Describe today's code.** Plans belong in the task. Reread the comments of code that moved or changed meaning.
- **Name what a caller needs** when it isn't obvious: what a flag means, which exit code, when it panics.
- **Explain a rule once,** where it's implemented, and point there from elsewhere.
- **Give each field that mirrors a config file** one line, worded like the config's key.
- **Use Go's form:** the name, then a verb. A package comment states the design and points to the section of the design doc it implements.
- **Don't pad.** A small unexported helper with a clear name, or a `String` or `Error` method, can go without.

## Steps for a task

[Building one task yourself](guide/building-one-task.md) has the commands. In this repo:

1. **Agree on the change.** Every task that changes Go code gets a change contract, a list of the symbols it changes with a test for each scenario. A person accepts it before any code is written. A task that changes only a skill, an agent, a page or config is built from its own text.
2. **Build to it.** If the contract doesn't fit the code, stop and say what doesn't fit. Report anything else that departs from the contract or the task, and why.
3. **Have it reviewed** with `foreman:review-change`, by an agent that didn't write it, against the task and the principles on this page.
4. **Check the comments.** After the review's fixes, reread every comment on code that changed.

A [build run](internals/build-runs.md) from a PRD has its own, shorter steps and no change contract. The tests of its script, `build.workflow.js`, are in `tools/workflowtest/`. `make check` runs them, but skips them when none of node, bun, deno and jsc is installed.

## Docs

A page is for one kind of reader. [`.loremason.yaml`](../.loremason.yaml) says which folder is for which, and each kind of page has a word limit, which `foreman docs --help` gives.

`go run ./cmd/foreman docs check` checks every Markdown file in the repo. Run `git add` on a new page first, because the checks of links, diagrams and style skip a file git doesn't know. `make check` doesn't run it, but CI does on every pull request. It fails on a dead link inside the repo, a file path, command or flag that doesn't exist, and a diagram that doesn't render. Style and length only get a warning. It needs git, lychee, Vale and Mermaid's `mmdc`.

With [Nix](https://nixos.org), `nix profile add github:andycondon/loremason#docs-tools` installs the last three, along with the browser that `mmdc` draws with. CI gets them the same way. [`flake.nix`](../flake.nix) lists them, and `nix flake update` moves them to newer versions. Without Nix, use the `install` line in [`markdown.yaml`](../packs/foreman/toolset/toolsets/markdown.yaml).

Before you merge a change to what someone sees, run the `foreman:recheck-docs` skill. An agent reads all the pages against the change, and what it made wrong is corrected. Nothing reminds you: CI can't tell whether a sentence is still true.

### The pictures

The README's pictures are drawn by [`tools/pictures.py`](../tools/pictures.py), in a light and a dark version each. Change the script, never an SVG, and run `python3 tools/pictures.py`. It writes nothing when a text colour on its list is too faint to read, so add any new colour to that list.

- **The theme is masonry,** after the name: records are stones, and what holds the rest up sits below it or is the keystone.
- **Amber marks what a person decides or has to look at:** a decision, or work to look at again. Blue is for the other records and the agents' work.
- **Few words.** Someone should get the point in five seconds, on a phone too.
- **Output is real,** and may be shortened. Show what a person gets by just talking to Claude.

## Plugins

The three plugins are in `plugins/core` (named `loremason`), `plugins/foreman` and `plugins/sparky`, and `.claude-plugin/marketplace.json` lists them. [Commands and skills](reference/commands-and-skills.md) says what each skill and agent does.

To try yours for one session without installing anything, run this from your clone and leave out the packs you don't want:

```text
claude --plugin-dir plugins/core --plugin-dir plugins/foreman --plugin-dir plugins/sparky
```

- **Name a skill or agent with its plugin's prefix,** in a code span: `foreman:planner`, never the bare name.
- **Keep the core plugin working with no pack installed.**
- **Keep foreman's skills and agents free of any one language's tools.** `make check` fails when one names Go's. Only `testing-method` may.
- **Run a review skill in the session, not as a fork.** This is for a skill that gives `loremason:reviewer` a checklist, so that it can stop before an agent starts, for example when the core plugin is missing.

## The name

Write **loremason** in lowercase everywhere, even in prose. If a sentence would start with it awkwardly, rephrase. `mason` is the command and goes in code font. Only a logo may style the name.
