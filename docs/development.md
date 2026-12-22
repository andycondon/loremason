# Developing loremason

How the code is organised, and the principles it follows. Read this before adding a command or a check. The design of the graph itself is in [`context-graph/`](context-graph/); this page is about the code that implements it.

## The shape of the code

```
cmd/mason/          the commands: each calls the domain and prints what it returns; wires in foreman's commands and its issue provider
cmd/sparky/         the sparky commands (margin), built the same way; it carries the core types and sparky's
cmd/foreman/        foreman's binary: the go toolset's symbol producer (go-symbols) and its code lookup filter (lookup)
internal/cli/       commands, flags, help and exit codes; knows nothing about loremason
internal/graph/     the model: Graph, File, Node, Edge, Ref, Pin; Load and Create
internal/check/     rules over a loaded graph, and the disk pass over held files that `validate` runs
internal/words/     wording helpers shared across packages, check included
internal/index/     a SQLite index of the graph, rebuilt when the files change, and the queries over it
internal/vcs/       asks git about a workspace's files and finds the main checkout
internal/pinning/  sync, revise, recheck and rehash: plan the changes, then apply them
internal/page/     the generated initiative pages: render them, check them against disk, plan what sync writes
internal/fingerprint/ the fp1 method, pure functions
internal/splice/   rewrite the header fields tools own; leave every other byte
internal/record/    reading a record file (Parse; ParseFields for a template's fields; Map, Value and Path over the header)
                    and writing YAML in the one form tools use (Out, Render, Rewrite)
internal/registry/  the core's record types (schema/types.yaml) and every pack's, given to Parse, and their JSON Schemas
internal/diag/      errors and warnings, each at a place in a file
internal/workspace/ finding or creating the workspace, and reading its config
internal/id/        making and recognising IDs
internal/version/    the version each binary prints and compare with a workspace's
internal/suggest/   "did you mean"
internal/observe/   what the core knows of records tracked elsewhere, through a provider; the core reads tracked content only through it
internal/observe/observetest/ an in-memory stand-in provider for tests
internal/textdiff/  a line diff
internal/symbols/   the shared symbol table format, its check (Parse) and the diff of two tables; holds no language's code
internal/testws/    workspaces for tests
internal/testws/coretypes/ the core's types alone, for core tests
schema/             the core's types: types.yaml and one JSON Schema per record type, embedded
packs/sparky/schema/ the sparky pack's record types, as data mason carries: types.yaml and chain.json, embedded
packs/sparky/margin/ the chain type's code: reading a chain and computing its margins; reads only records
packs/sparky/sparkytest/ the core's types and the sparky pack's, for sparky's tests
packs/foreman/      foreman's commands, issue-body, hollow, toolset, install-toolsets, time-limit and run, compiled into mason; they take what they need from it through foreman.Mason
packs/foreman/tracker/ work that lives in an issue tracker: its types, and the checks before a task is copied out; never imports graph. `tracker/github` is the `gh` adapter that `cmd/mason` builds the provider over
packs/foreman/tracker/trackertest/ a recording stand-in tracker for tests
packs/foreman/toolset/ a toolset is data foreman ships in its `toolsets/` folder; picks the toolset that covers a product's files, and installs through the Installer port and runs a command through the Runner port
packs/foreman/toolset/shell/ the adapter that runs a toolset's install command, and any command under a time limit, with sh
packs/foreman/toolset/toolsettest/ a recording stand-in Installer and Runner, and the contract each meets
packs/foreman/gosymbols/ the go toolset's symbol producer: builds the symbol table from type-checked packages; loads nothing
packs/foreman/gosymbols/goload/ the adapter that loads a module's packages with golang.org/x/tools/go/packages
packs/foreman/buildrun/ a build run's state: the run, each task's state and plan, the moves between statuses, the build order, the checks of a wave and a task, the run log, end-of-run list and stats, and the run folder's files; asks git through the Git port and runs commands through a Shell over toolset.Runner
packs/foreman/buildrun/gitrepo/ the adapter that asks git for a build run
packs/foreman/buildrun/transcripts/ reads what a workflow's host keeps of one pass's agents: its journal and their transcripts, with each agent's turns, tokens and times
packs/foreman/buildrun/buildruntest/ an in-memory fake of the Git port, and the contract it and the adapter meet
packs/foreman/mcpfilter/ lets an MCP client reach only the tools an allow list names, over JSON-RPC on stdio
packs/foreman/issuecache/ the local cache of fetched issues, one file per issue
packs/foreman/issuecache/cachetest/ puts issues in a test workspace's issue cache
packs/foreman/issues/ refreshes the cache for promoted tasks and says how each stands; implements `observe.Provider` and imports no core package but `observe`, `workspace` and `fingerprint`
testdata/           workspaces the tests load
```

Start reading at `internal/graph/graph.go`, then `load.go`, then `internal/check/check.go`.

## Principles

**Model the domain first.** Before writing a command or a check, name the types it works on and what they can answer. A link is an `Edge` with a target `Ref`, not a string in a map. A record is a `Node` with a `registry.Kind`. New features start by extending the model, then use it.

**Untyped data stays at the edges.** YAML nodes are wrapped by `record.Map` and `record.Value` as soon as a file is parsed. The header as plain values (`Record.Data`) exists only because the JSON Schema library needs it. Nothing else should read it.

**Ask the model; don't reach through it.** When a caller needs something like "do these two records look the same?", it calls `node.Identity()` instead of assembling the answer from `node.File.Type.Identity` and the header. If a caller reaches more than two levels deep, or repeats a nil check or a string operation, the answer probably belongs on a type as a method.

**Each rule of syntax has one home.**
- References (`bel_7k3m9q/s1@r2`) are read and written only in `graph/ref.go`.
- The file layout (`graph/<folder>/<id>.md`) lives only in `graph/layout.go`.
- How a record stands as something a task waits on (`graph.Work`) is decided only in `internal/graph/work.go`.
- Whether a record's requires_link link counts (`graph.Node.RequiredLinkMet`) is decided only in `internal/graph/requiredlink.go`; validate's warning and mason where's stage both read it.
- Field paths (`support[0].direction`) are written only by `record.Path`.
- A revision entry is read and written only in `graph/revision.go`, and a pinned link (`{to, rev, fp, via}`) only in `graph/pin.go`. Tools decide what they say; those files decide how it's written.
- A markdown table in a body section is read only in graph/table.go (Node.Table).
- A body's member list (a PRD's requirements: its marker comments, its lines, where sync puts it, and what the fingerprint leaves out) is read and written only in `internal/graph/list.go`.
- A quantity with its unit, and the quantities and labels a rating cell holds, are read only in `packs/sparky/margin/quantity.go`.
- Product ids and held paths (`iot:docs/a.pdf`) are read only in `internal/graph/heldfile.go`.
- Whether a file is safe to write is decided once, by `check` (`Result.Broken`), and every writing tool takes that set.
- The status trail (`{status, by, changed, session, actor}`) is read and written only in `internal/graph/statusset.go`.
- The status a record reads as, when its type takes it from another record (`status_from`: a step's plan, a requirement's PRD), is decided only in `internal/graph/heldstatus.go` (`graph.Node.HeldStatus`); in force, seals, validate, sync and the index's status column read it.

When a rule is also stated in a schema, a test keeps the two in agreement, as `TestParseRefAgreesWithTheSchema` does.

**The type declares it; the model reads it.** `graph`, `index`, `check` and `pinning` don't name a record type or field (task, progress, tracked_in, Intent) in Go. When behaviour depends on the kind of record, the type declares it in `schema/types.yaml` and code reads it through `registry.Type`. A test builds a type with different names and checks the code honours it, as `TestReadyAndOptionalSectionsComeFromTheType` does. The fields every record has (`id`, `title`, `status`, `aliases`, `revisions`) are the record's envelope, not the type's, and are exempt from the rule. A type may name its status field (`status_field`, a part's `lifecycle`); code reads a record's status through `Node.Status()`, never the field `status` directly. Exceptions: beliefs (`belief.go`, deliberately in Go), and these names, which stay in Go until a pack or another store needs the types to declare them:
- `internal/index/where.go`: the `'task'` type; the progress values, `'in_progress'` in the in-progress query (~line 263), and `'todo'` and `'blocked'` in the waiting query (~line 380); the `"initiative"` type check (~line 171); the `'blocked_by'` edge, in the blockers query (~line 387); the `"prd"` and `"task"` names (~line 427); the `'finding'` type (~line 463); the `'involves'` edge (~line 487).
- `internal/index/stage.go`: the `'accepted'` status and the `'part_of'` edge in the spec queries; the spec types come from `registry.Spec`.
- `internal/index/build.go`: the `initiative` kind and its `slug`, `purpose` and `goals` fields (~lines 342-357).
- `internal/graph/graph.go`: the `part_of` edge name (~line 782), the `activity` kind and `generated_by` edge (~lines 808-812), the `observed_at` field (~line 548), and `TrackedURL` (~line 646), which reads the tracking target's `url` field. The artifact type doesn't declare which field locates it; that waits too, with the `url` reads in `pinning.go`. `held_file` and `url` both say where an artifact's thing is, so declaring them should fold them into one declaration.
- `internal/graph/create.go`: the `initiative` kind and the `slug` field (~lines 217 and 229), and the `generated_by` link (~line 99).
- `internal/graph/load.go`: the `evidence` target of `ViaEdge` (~line 247); `internal/graph/belief.go` names `EdgeEvidence` and is already excepted.
- `internal/check/tracked.go` and `internal/pinning/pinning.go`: the `artifact` kind, its `kind` field and the `issue` value; `pinning.go` also reads the artifact's `url` and `title` (~lines 356-369).
- `internal/check/consistency.go`: the `observed_at` field (~lines 67-82).

There is no plan to declare these names in the types: do it when a pack or another store needs different ones. The rule covers those four packages only. `internal/session` and `cmd/mason` (the session and `mason new`) also name the initiative concept, such as `initiative`, `activity`, `slug`, `session`, `part_of`, `generated_by`; they are excepted in the same way and are not listed.

Line numbers are hints; search for the name.

**The graph holds facts about records, not workflows.** That a record is tracked elsewhere is a graph fact. Promoting a task (preview, confirm, filing the issue, hollowing) is a workflow; issue behaviour goes through `packs/foreman/tracker`, which never imports `graph`. Tracker code is foreman's pack, `packs/foreman/` and every folder below it (the tracker, the issue cache, the issues provider, and the `issue-body` and `hollow` commands). It is imported only by foreman's own packages, by `cmd/mason`, which wires it in (it builds the commands with `foreman.Mason` and the provider over `tracker/github`), and by `cmd/foreman`, which the rules allow on purpose: like every pack, foreman may have its own binary. The core reaches issue state only through `observe.Provider`. The depguard rules in `.golangci.yml` fail a core package, or another pack, that imports any of it.

**Packs add types as data.** A pack lives in `packs/<name>/`: its record types in `packs/<name>/schema/` (a `types.yaml` that declares only `types:`, and a JSON Schema per type at the pack's own address), and its code beside them. A pack only adds types and never changes a core type: `registry.Parse` refuses a pack that declares a type named like a core type, a document type, a common edge, or a link that settles a core type, and a name, ID prefix, folder, where heading (case ignored) or schema address another type already has, and a type declaring `taken_in_by` when another type already does (the core's idea declares it, so a pack's type can't). Each binary builds its own registry: `cmd/mason` the core's types and every built-in pack's schema (`cmd/mason/types.go`), `cmd/sparky` the core's and sparky's (`cmd/sparky/types.go`); a core package uses the registry it is given, and core tests take the core's types from `internal/testws/coretypes`. The depguard rules in `.golangci.yml` fail a core file, or another pack's, that imports a pack; a file under `cmd/` that imports a pack, unless it is in `cmd/mason` or in the pack's own `cmd/<pack>`; `cmd/mason` importing a pack's code (its schema is allowed, and so is foreman's code, which it compiles in); and a non-test file of a pack's schema that imports the rest of the pack. Test files are included in the import rules. Its forbidigo rules fail a call to `registry.Parse`, whatever it is given, in a non-test file outside `cmd/`, the files of `internal/registry` itself and the test-support packages: only a command builds the types. A pack's code is imported only by the pack and its own `cmd/<pack>`, except foreman's, which `cmd/mason` compiles in. The sparky pack (`chain` and the margin check) is the first, and `cmd/sparky` is its binary. `cmd/foreman` is foreman's binary, for the go toolset's producer and lookup filter; its other commands run in `mason`.

**Loading and checking have a fixed boundary.** `graph.Load` reports only what keeps a file, name or link out of the graph: a folder no type has, a second record with the same ID, an alias already taken. Everything that made it into the graph but is wrong (a link to the wrong type, a field the schema rejects) is found by a rule in `check`. When the schema can report a bad value, the loader skips that value silently rather than reporting it twice.

**The command stays thin.** A command is a `cli.Command`: it declares its arguments and flags, calls the domain, prints the result, and returns an error. Package `cli` does the parsing, the help and the exit codes, and imports only the standard library and `internal/suggest`, so it stays general; a depguard rule in `.golangci.yml` holds this. Domain rules, such as what counts as a valid title or which type a name means, live in the domain packages, so a later caller (a skill, a server) gets the same rules.

**The environment is read in the commands.** Environment variables and the clock are the program's inputs. `cmd/mason` and `cmd/sparky` read them and pass plain values down: a session key, a workspace path, a `time.Time` or a `func() time.Time`, the environment a subprocess runs with (`github.New(repo, env)`). Packages under `internal/` and `packs/` never call `os.Getenv`, `os.LookupEnv`, `os.Environ` or `time.Now`, and don't name the variables: a variable's name is part of the command's interface, so the command owns it, and so does any rule about which variable wins (one over another, or over the config). A package checks the value it is given (a session key must be one line), and its tests pass values; only the commands' tests set loremason's variables (a test may still set `PATH` to find a stand-in program). forbidigo in `.golangci.yml` refuses those four calls outside test files and the test-support packages; naming the variables, and which tests set them, is left to review. `internal/vcs` runs `git` with the environment the program inherited, as `Commit` does. Inside a git hook `GIT_DIR` is set, and git then treats the folder given with `-C` as the top of the worktree, so from a linked worktree `MainCheckout` resolves a workspace in a subfolder from the main checkout's top; with `GIT_DIR` naming the main repository's `.git`, a linked worktree is taken as the main checkout. A workspace at the repository's top is unaffected.

**The linters hold these rules.** The import rules, the rule that the environment and the clock are read in the commands, and the rule that only a command builds the types are held by golangci-lint's config, [`.golangci.yml`](../.golangci.yml), which `make check` runs; no test checks them. Its depguard rules hold the imports: the pack rules above; domain code (every non-test file outside `cmd/`, the adapters and the test-support packages) imports no adapter (`internal/vcs`, `internal/index`, `packs/foreman/tracker/github`, `packs/foreman/toolset/shell`, `packs/foreman/gosymbols/goload`, `packs/foreman/buildrun/gitrepo`) unless the import carries `//nolint:depguard` with its reason; only test files and the test-support packages import `internal/testws` or `packs/foreman/issuecache/cachetest`; and `internal/cli`'s non-test files import only the standard library and `internal/suggest`. Its forbidigo rules hold the calls: `os.Getenv`, `os.LookupEnv`, `os.Environ` and `time.Now` in a non-test file under `internal/` or `packs/`, and `registry.Parse` as above. The test-support packages are `internal/testws` and the packages below it, and every package whose name ends in `test`, with the packages below it (today `internal/observe/observetest`, `packs/sparky/sparkytest`, `packs/foreman/tracker/trackertest`, `packs/foreman/toolset/toolsettest`, `packs/foreman/issuecache/cachetest` and `packs/foreman/buildrun/buildruntest`); the adapter rule and the forbidigo rules don't hold them. nolintlint fails a `//nolint` without a reason. `make check` lints the host build, the `race` build tag and Windows, so files behind those build constraints are held too.

**Tools that write plan first.** A writing command decides everything it will change, as a list of actions said in plain words, before it touches a file. Then it applies them. That gives `--dry-run` for free, and lets tests check the plan without writing files. Writes go through `splice`, so only the fields a tool owns are rewritten, and each file is replaced in one step.

**Messages are for people.** Every error names the file, the line and the field, says what was wrong in plain words, and suggests a fix when one is likely. Wording helpers live in `check/words.go`, and in `internal/words` for what packages share, check included.

## Tests

- **The method.** loremason's testing method is the `foreman:testing-method` skill: the layer that proves a situation, ports and fakes, the `slow` tag, golden files and test cost. This repo's `Makefile`, `.golangci.yml`, `tools/test.sh`, `tools/bench.sh` and `tools/go.mod` are its reference. Foreman's commands are tested in `packs/foreman`, and `cmd/mason` tests only that it wires them in. Four behaviours of `cmd/mason` decide when it calls a domain rule: a new requirement refused under an accepted PRD, or with `--reopen` putting it back to proposed, a new initiative binding the session, `new` filling in `part_of` from the session's initiative, and `gate`'s issue-address refusals. Each has a behaviour test that runs the command in-process on a `testws` workspace and checks state on disk, or for `gate` which refusal's error value it returned, never printed text. New logic of that kind belongs in a domain package, not in another such test.
- **Fixture workspaces.** Each folder in `testdata/check/` is a small workspace for one check rule, with `want.txt` holding exactly the diagnostics it reports. To add a rule, add a fixture. To accept a wording change, run `go test ./internal/check -update` and review the diff.
- **The worked example.** `testdata/worked-example/` is the design's worked example as records, and it must always check clean. The design's "a belief changes" walk-through runs as tests in `pinning`.
- **Test files mirror source files.** `load.go` is tested in `load_test.go`, in the same order as the code, with sections marked `// ---- … ----`. Shared helpers go in `helpers_test.go`. A test writes the records it needs inline, so what it proves is on the page; fixture folders are for `check`, whose rules need whole workspaces.
- **Assertions.** New tests assert with testify (`require` for setup that must succeed, `assert` for checks). Existing tests aren't rewritten just for that.
- **Workspaces in tests.** `internal/testws` writes records into a temporary workspace and reads, edits and loads them, so tests in every package set up the same way.
- **Tests that run another program.** Those tests live in `*_slow_test.go` files with `//go:build slow` and call `os/exec` directly. `internal/slowtest` holds the helpers with real logic (git, a fake `gh`, `go list`), and all its files carry the tag. `.golangci.yml` refuses `os/exec` in any other test file or test-support package, and `tools/slowtag.sh`, run by `make check`, fails when a `*_slow_test.go` file or a `slowtest` file lacks the tag or a tagged test file isn't named `*_slow_test.go`.
- **Tests that can't pass by accident.** A test that loads a workspace fails if the workspace has no records, so a wrong path can't pass as an empty graph.

Run `make check` before committing; CI runs the same target, and the [Makefile](../Makefile) says what it runs. It needs Go, the `claude` CLI and `jq` on your `PATH`. `make test` runs the fast tests with the race detector and lists the five slowest. `make test-slow` runs the whole suite with the `slow` tag, without the race detector or the test cache; CI runs it in its own job. `make bench` compares the benchmarks on this tree against its merge base with `main` using benchstat, on demand only. `make install` installs `mason`, `sparky` and `foreman` from your clone.

## Doc comments

A comment is checked like code: it must be true of the code as it is now.

- **Say what it's for, or how it differs from its neighbours.** `Node`, `Lookup` and `Resolve` all return a node; their comments say which takes an ID, which parses text and returns an error, and which takes a parsed reference and returns nil.
- **Describe today's code.** Plans belong in the task, not in a comment. Re-read the comments of anything that moved or changed meaning, after every restructure.
- **Name what callers need** when it isn't obvious: what a flag means, which exit code, when it panics.
- **One home per rule.** Explain a rule where it's implemented; elsewhere, point there.
- **Fields that mirror a config file** each get one line, worded like the config's key.
- **Go's form:** start with the name and a verb ("Lookup returns…", "Sealed reports whether…"). Package comments state the design and point to the section of the design doc they implement.
- **No padding.** Small unexported helpers whose name says it all, and `String` and `Error` methods, can go without.

## Building a task

Each task goes through the same steps:

1. **Change contract, when the task changes code with symbols.** A task whose build adds, changes or removes a symbol, however small, gets one; a task that changes only a skill, an agent, a document or config changes no symbols and is built from the task. Draft it with `foreman:draft-change-contract`, which stops on a task that changes no symbols; `foreman:review-change-contract` checks its change table against its examples and builds the examples in a scratch clone before each round, then reviews it before a person does, and the person accepts it before any code. In loremason, every task that changes Go code gets one.
2. **Plan the steps.** The task must have a task record that `mason gate` lets through: `foreman:planner` runs it first and refuses one it doesn't, and stops on a task that changes code with symbols and has no accepted change contract, offering `foreman:draft-change-contract`. It then cuts the accepted change contract into step briefs, or, for a task that changes no symbols, the task's acceptance criteria, in waves that can run in parallel, and reports any gap they leave. Each brief's bounds list the symbols it may touch, each with one operation, the helper files and packages moved, or files alone when there is no change contract or its files hold no symbols (where no toolset covers its code, the planner works out its symbols, and a run their call sites, from the code itself); it has one fast test command, and a task with a change contract starts with wave 0, its tests written first. Fix or settle each gap before building.
3. **Build** against the change contract, or against the task when it has none, one `foreman:implementer` per brief; each checks its brief's task the same way, is guided by its bounds and ends each commit with a `Brief:` line. An implementer whose change contract doesn't fit the code stops and reports what doesn't fit, rather than working around it; one whose brief can't be done within its bounds, when the contract fits, makes the change and lists it in its report. Report any departure from the contract or the task, and why.
4. **Review** with `foreman:review-change`: it has the core's `loremason:reviewer`, which didn't write the change, check correctness and design (the principles above) against the task, with foreman's checklist: untyped data past the boundary and callers reaching through types, type names `types.yaml` could declare, tests (each rule proven in its own package, and Go tests judged by the `foreman:testing-method` skill), doc comments, and a verification for each acceptance criterion.
5. **Comment pass.** After the review's fixes, re-read every comment on code that changed.

A run from an accepted PRD (`foreman:build`) takes these steps itself, task by task in build order, accepting each task and change contract that passes as `run:<run id>` through `mason status accepted --by`; a later status set by a person replaces the run's trail. The run builds every task on one worktree and branch, building a task's briefs wave by wave, with wave 0 first on Sonnet and a wave's briefs in parallel (no two share a file), derives the call sites and golden files each brief's changes reach, reads each brief's commits from git by its `Brief:` line (once a wave's implementers have returned, each brief gets the product's fixers and a gate on a throwaway checkout of its last commit, running its steps in order, stopping at the first failure and counting only failures that name its own files; no change outside the bounds fails it: each file outside them, each file another brief of the wave owns, each commit with no `Brief:` line and each exported symbol changed beyond them is listed on the brief's line in the run log and given to the task's code review beside the change, with why when its symbols couldn't be compared; the full test suite runs after each wave and must pass after the task's last wave, or the task blocks), restarts a brief that fails its gate, ends without a report (the run writes a fallback report from its commits in git) or reports failure once in all, re-runs included, with a new implementer given the gate's output and the old diff, then has the planner re-cut it once or blocks the task as unbuildable, sends a 'contract wrong' report to the planner without using the restart, sends the change contract back to its drafter with the report when the planner finds that no re-cut brief can fit a task's first one and the task has a change contract (once per task; once the revision's examples build and its review passes, the planner re-plans the briefs it affects and the run builds them), and blocks the task as contract broken on a second report, or when the planner can neither re-cut the brief nor send the change contract back, lists each agent's turn cap in the run's result, runs the product's listed slow measurement before each task's plan, on the packages the change contract touches, for the planner to read, runs the slow tests once per round after the task's last wave, each under a 60-minute limit, reviews each task's own commits in up to three rounds, in which a failing or stopped slow run and every finding but a low-severity one (left for the next build) is cut by the planner into fix briefs that run in waves through the gate like the build's briefs, blocks the task when findings are still open after round 3, keeps a run log and ends with an end-of-run list for the person to confirm (the build skill has the detail), and resumes when run again, skipping what its run folder shows saved or finished. Before each task's stages the run refuses a task accepted neither by a person nor by the run; it blocks a task left unaccepted because a step failed, and a task or change contract that doesn't trace to an accepted requirement, goes past the PRD's scope, changes a public interface the PRD doesn't call for, or isn't settled by review or doesn't build after the third round, and a block stops only that task and the tasks that depend on it; a block set by the run stays on a re-run until its block file is deleted. In a run, a task review or change contract review whose only findings are low severity counts as ready: low-severity findings, by the code review's definition (a finding that changes no behaviour, test, type or interface: wording, naming, comment style), don't hold back a task or change contract, and the end-of-run list lists those the settling round left open under the findings left for the next build. After a task or change contract's third review round, the run applies that round's paste-in fixes and accepts it unless a block remains: a finding above low severity with no paste-in fix, a fix that needs a decision or contradicts an accepted decision or requirement, a fix the drafter couldn't apply, a change contract whose examples don't build after the fixes, or a trace, scope or public interface block; a change contract revision's review after a 'contract wrong' report settles the same way. A choice above the bar is recorded as a proposed decision and built on, blocking only when it contradicts an accepted decision or requirement; every other choice is noted in the brief's report and commit message. The build skill has the detail.

## Developing the plugin

The repo is a Claude Code marketplace of three plugins. `.claude-plugin/marketplace.json` lists them, and each has a folder under `plugins/` with its own `.claude-plugin/plugin.json`, `skills/` and `agents/`:

- `plugins/core`, the plugin named `loremason`: the record skills, part intake and its two agents (`loremason:part-intake` and `loremason:part-spot-check`), the generic `loremason:reviewer` agent and its `review-prd` lens, the `draft-prd` skill and its drafter (`loremason:prd-drafter`), and `hooks/`, which holds the session-start hook. It works with no pack installed.
- `plugins/foreman`, named `foreman`: the agents `foreman:task-drafter`, `foreman:task-reviewer`, `foreman:change-contract-drafter`, `foreman:pre-planner`, `foreman:planner` and `foreman:implementer`, their skills, the `build` skill, the `review-change-contract` and `review-change` lenses, and the `testing-method` skill.
- `plugins/sparky`, named `sparky`: the `review-design` lens.

A skill or agent names another skill or agent in a code span with its plugin's prefix (`foreman:planner`, `loremason:reviewer`), never by its bare name; the role word "the reviewer" after a prefixed mention is plain text.

A lens on the reviewer runs in the session, not as a fork: a pack's lens so it can say the core is missing instead of running a general agent, and the core's `review-prd` so it can refuse a round before any agent starts.

To try your checkout in one session, run `claude --plugin-dir <checkout>/plugins/core --plugin-dir <checkout>/plugins/foreman --plugin-dir <checkout>/plugins/sparky`, leaving out the packs you don't want; nothing is installed. The hook's tests are in `cmd/mason/hook_test.go`.

## The name

Write **loremason** in lowercase everywhere, in prose too, as the repo, module, plugin and `.loremason/` folder are. Where a sentence would start with it awkwardly, rephrase rather than capitalise. `mason` means the command and goes in code font. Only a logo or wordmark may style the name.
