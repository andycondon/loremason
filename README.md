<img src="docs/images/loremason-icon.png" alt="loremason icon: a beaver with crab claws in a cap and tool belt, laying code blocks into a wall" width="160" align="right">

# loremason

*lore: everything your project knows, and why. mason: the one who builds with it.*

**Build real projects with Claude Code without losing the thread.**

AI agents are good at writing code and bad at remembering why. Once a project outgrows a single session, the same problems keep coming back:

- the reasons behind a choice disappear with the chat they were made in;
- a vague task gets a confident guess, and you find out at review;
- you re-explain the same context to every new session;
- an assumption changes, and nothing tells you which work relied on it.

loremason keeps a project on course with three things:

- **A build loop.** You agree what to build and how the code should be shaped. A planner splits that into small, exact steps, so most of the code is written by cheaper, faster models, and an independent reviewer checks the result.
- **A memory you can read.** Tasks, decisions, questions and findings are short linked Markdown files in your repo. Agents load only the records a step needs, and any session, or any person, can pick up where the last one left off.
- **Only the calls that need you.** When an assumption changes, loremason lists exactly the work that rests on it, so you re-check that and nothing else.

It's made for solo developers using Claude Code, and loremason is built with loremason. The records and the `mason` command don't depend on Claude Code, so other agents can follow later.

## What it looks like

<p align="center"><img src="docs/images/loop.svg" alt="The build loop: task, change contract, plan, build, review, pull request, then the next task. You approve the change contract and merge the pull request; agents plan, build and review." width="760"></p>

A session on a small app. An *initiative* is a feature or goal that groups the work, and a *change contract* is what a task's change adds, changes or removes in the code, with code examples and a test for each criterion, agreed before any code. Lines starting with `>` are what you type.

```
> Start an initiative for user accounts
  → an initiative: what it's for and what done looks like
> Build the accepted PRD for user accounts
  → foreman:build writes the tasks, accepts what passes review as run:<run id>, drafts their change contracts, then plans, builds and reviews each in turn on one branch, building a task's briefs wave by wave (wave 0 first, a wave's briefs in parallel), without stopping
> Or, one task at a time: write up a task to let users reset their password
  → a task: why it matters, what's in scope, and how we'll know it works
> Capture a question: should reset links expire after an hour or a day?
  → a question for you to decide; mason where lists it until it's answered
> Accept the task
  → mason status accepted <id>; the planner and implementer refuse a task that isn't accepted, or has no task record
> Draft the change contract for the task
  → foreman:draft-change-contract: a table of the symbols the task adds, changes or removes, code examples at their paths, and the test that proves each criterion
  → foreman:review-change-contract checks the table against the examples and builds them in a scratch clone, then has loremason:reviewer check the contract against the task and the code, in up to three rounds
  → you review it before any code is written
> Plan it
  → foreman:planner checks mason gate lets the task through (accepted, and its change contract accepted), then splits the contract into small steps, and flags anything it leaves open; a task that changes no symbols is planned from its own text
> Build the steps
  → foreman:implementer checks each brief's task the same way, then builds it on a branch, on a cheaper model where it can, ending each commit with a `Brief:` line
> Review it
  → foreman:review-change has loremason:reviewer check the change against the task, not the author's reasoning, with foreman's code checks
> Fix what the review found and open a PR
  → you read the pull request and merge it
> Record that the email service allows 100 sends an hour
  → a finding, linked to this session; if it's ever revised, mason stale lists what relied on it
> Where are we on user accounts?
  → mason where: what's in progress, next, blocked and open, and the initiative's notes
```

You make the calls: what to build, the answers to open questions, how the code should be shaped, and whether to merge. The agents do the rest, and the records keep track of why.

## Why not just CLAUDE.md?

CLAUDE.md is the right place for how to work in your repo: build commands, style, rules. It's a poor home for what the project knows:

- **It's loaded whole into every session.** As it grows, every session pays for all of it in tokens and attention, and the part that matters gets lost. loremason's records stay out of context until an agent asks for them: `mason where` for where an initiative stands, `mason show` for one record and what it links to.
- **Nothing checks it.** A stale note reads just as true as a fresh one. Each loremason record is linked to what it relies on, and when one of those changes, the record is flagged for a re-check.
- **It holds rules, not work.** Tasks, decisions, open questions and findings each get a small record of their own, linked to the others, so the reasons behind the code survive the chat they came from.

Keep CLAUDE.md for how to work, and let loremason hold what the project knows and why. [The landscape](docs/context-graph/02-landscape.md) compares other tools and what loremason borrowed from them.

## Quick start

**1. Install `mason`, `sparky` and `foreman`.** One command installs all three. It needs [Go](https://go.dev/dl/) 1.21 or later. The toolchain named in `go.mod` (Go 1.27) is fetched automatically.

```sh
go install github.com/andycondon/loremason/cmd/...@latest
export PATH="$(go env GOPATH)/bin:$PATH"   # add to your shell profile if `mason` or `sparky` isn't found
mason --version
sparky --version
```

**2. Make your project a workspace.** At the root of your project's repo:

```sh
mason init
```

The records live beside your code and change in the same pull requests. loremason adds three folders: `.loremason/` (settings, plus an index that git ignores), `graph/` (the records) and `initiatives/` (a generated page per initiative). Commit all three.

The workspace records which version of `mason` made it. loremason is early, so the record format may still change between versions, and `mason` warns when a workspace was made by a different one.

**3. Install the plugins** in Claude Code. loremason's marketplace offers three: the core, `loremason`, which every workspace needs, and two packs, `foreman` (the build loop) and `sparky` (electrical design). Install the core and the packs you want:

```
/plugin marketplace add andycondon/loremason
/plugin install loremason@loremason
/plugin install foreman@loremason
/plugin install sparky@loremason
```

If you added the marketplace before it offered three plugins, refresh it first, or the packs aren't found: `/plugin marketplace update loremason` (or `claude plugin marketplace update loremason` in a shell).

| Plugin | Brings |
|---|---|
| `loremason` (the core) | the skills `new-initiative`, `new-task`, `capture-question`, `capture-idea`, `record-decision`, `record-finding`, `recheck`, `part-intake`, `review-prd`, `draft-prd` and `draft-tech-spec`; the agents `part-intake`, `part-spot-check`, `reviewer`, `prd-drafter` and `tech-spec-drafter`; the session-start hook |
| `foreman` | the skills `draft-task`, `group-findings`, `review-task`, `promote-task`, `draft-change-contract`, `review-change-contract`, `review-change`, `build` and `testing-method`; the agents `task-drafter`, `task-reviewer`, `change-contract-drafter`, `pre-planner`, `planner` and `implementer` |
| `sparky` | the skill `review-design` |

**Upgrading from the single plugin.** Before the split, the `loremason` plugin held everything. It is now the core alone, so after it updates, install `foreman@loremason` to keep `draft-task`, `review-task`, `promote-task`, and the `foreman:planner` and `foreman:implementer` agents.

**4. Start.** Open Claude Code in your project and ask:

```
> Start an initiative for <something you're about to build>
```

## Using it with Claude Code

The plugins ship the skills, the agents and a session-start hook. The skills call `mason`, so install it first. `promote-task` also needs the [GitHub CLI](https://cli.github.com/) (`gh`). Skills and agents are namespaced by their plugin, for example `/loremason:new-task` or `/foreman:draft-task`, and most skills trigger from a plain request:

| Skill | Ask for example | Writes |
|---|---|---|
| `loremason:new-initiative` | "Start an initiative for the billing rewrite" | an initiative, with its purpose and goals |
| `loremason:capture-question` | "Capture a question: do we keep the old API?" | a question, part of the initiative |
| `loremason:capture-idea` | "Keep that as an idea: a dry-run mode for every command" | an open idea, part of the initiative and attached to this session, holding the thought in the words it was said |
| `loremason:new-task` | "Write up a task to add retries" | a task, part of the initiative and attached to this session, with its intent, value, scope and acceptance criteria |
| `foreman:draft-task` | "Draft a task from what we just discussed" | a proposed task drafted by `foreman:task-drafter`, with open questions and any history it proposes as a decision or finding |
| `foreman:group-findings` | "Group the findings of billing-rewrite into tasks" | nothing until you pick: groups of the initiative's findings that no task covers yet, each with why; then a proposed task per picked group, drafted by `foreman:task-drafter`, that covers its findings |
| `loremason:draft-prd` | "Draft the PRD for billing-rewrite from what we just discussed" | a proposed PRD and its requirements drafted by `loremason:prd-drafter`: each requirement its own record mentioning the accepted decision it rests on, the PRD linking the ideas it drew on; an initiative can have several PRDs, so it writes a new one or works on the one you name; it revises a proposed PRD in place, leaves an accepted one unchanged, lists a requirement the new draft drops, and shows the questions and choices it met for you to record |
| `loremason:review-prd` | "Review the PRD of billing-rewrite" | nothing: `loremason:reviewer` reviews one PRD (name it when the initiative has several) and its requirements against the initiative's accepted decisions, and any tech spec against the PRD and its requirements, with the spec checklist, and ends with a verdict; pass the round and the last report for a second or third round |
| `loremason:draft-tech-spec` | "Draft a tech spec for billing-rewrite from what we just discussed" | a proposed tech spec drafted by `loremason:tech-spec-drafter`: what several of the initiative's tasks share, elaborating its PRD and the requirements it addresses; it revises a proposed one in place, leaves an accepted one unchanged, and shows the questions and choices it met for you to record |
| `foreman:review-task` | "Review task_… against the shape" | nothing: `foreman:task-reviewer` reports one finding per problem |
| `foreman:draft-change-contract` | "Draft the change contract for task_…" | a proposed plan derived from the accepted task, drafted by `foreman:change-contract-drafter` from the product repo, which it leaves unchanged: a change table with a row for each symbol the task adds, changes or removes (package, name, kind and operation), code examples headed with the paths they belong at, and a test for each scenario, with no diagrams. Every task that changes code with symbols gets one, however small; on a task that changes no symbols it stops, writes nothing and says the task builds from its own text. It revises the task's proposed change contract in place, and refuses a task that isn't accepted, has no acceptance criteria or already has an accepted change contract |
| `foreman:review-change-contract` | "Review the change contract plan_…" | an evidence record on the plan for each round: before each round it checks the change table against the examples and builds the examples in a scratch clone, and a failure goes back to the drafter as that round; otherwise `loremason:reviewer` reviews the proposed change contract against its task's scenarios and the product repo with foreman's change-contract checklist, reproducing each claim in a scratch clone, and `foreman:change-contract-drafter` applies the fixes between rounds; at most three rounds on the plan's revision since its latest re-draft, the third giving only paste-in fixes, then it hands the contract to you with its verdict and open findings; `foreman:draft-change-contract` runs it itself |
| `loremason:record-decision` | "Record that we keep the old API" | a proposed decision, part of the initiative: who stated or proposed it, the choice, why, and the options with their costs; it checks for conflicts with other decisions first |
| `loremason:record-finding` | "Record that the cache is never warm on deploy" | a finding, attached to this session |
| `loremason:recheck` | "Re-check what `mason stale` lists" | for each link: drop it, retarget it, record that it still holds, or revise the record |
| `foreman:promote-task` | `/foreman:promote-task <task> [owner/repo]` (run only by you) | a GitHub issue that takes the task's content, and a link from the hollowed task to it |
| `loremason:part-intake` | "Add a part record from this datasheet" | a part record and its held datasheet, spot-checked by `loremason:part-spot-check`, with the spot check as evidence; needs `pdftotext`, `pdftoppm` and `pdfinfo` (Poppler), and `shasum` or `sha256sum` |
| `foreman:review-change` | "Review the change for task_…" | nothing: `loremason:reviewer` reviews the change against the task with foreman's checklist (type names, tests, doc comments, a verification for each acceptance criterion) |
| `foreman:build` | "Build the accepted PRD prd_… for <product>" | a run that writes the PRD's tasks in build order, accepts each that passes review, drafts and reviews a change contract where one is needed, then plans, builds, slow-tests, reviews and fixes each task in turn, all on one worktree and branch (`.worktrees/<run id>` in the workspace's main checkout, branch `<run id>`), building a task's briefs wave by wave, a wave's briefs in parallel on that one worktree, with wave 0 first on Sonnet for a task with a change contract, and reading each brief's commits from git by its `Brief:` line, running the product's fixers and then a gate (steps in order, stopping at the first failure, counting only failures that name the brief's own files) on each brief's last commit once its wave's implementers return, and the full test suite after each wave, which must pass after a task's last wave or the task blocks, restarting a brief that fails once in all (re-runs included), then having the planner re-cut it once or blocking the task as unbuildable, and sending a 'contract wrong' report to the planner without using the restart (a second one blocks the task), each task's review covering only the commits that task made; it takes no `--from`, `--to` or `--task`; running it again for the same PRD and product resumes the run that isn't finished, on its worktree and branch, skipping saved stages, finished tasks and briefs whose gate passed, and reusing the saved plan (a stage is redone by deleting its saved output by hand); it saves each stage's input and output under `.loremason/runs/<run id>/` in the workspace's main checkout (the workspace root when git can't give one), so removing the worktree it was started from loses neither, while the records it writes go to the checkout its first pass was started from, saved in its run.json, so a pass started again from another checkout still writes them there, and stops, naming that checkout, when it no longer exists, and accepts as `run:<run id>`, which `mason show` names in the trail; it refuses a PRD that isn't accepted, refuses a task that isn't accepted, blocks a task that can't be accepted, doesn't trace to an accepted requirement, goes past the PRD's scope, changes an interface the PRD doesn't call for or isn't settled by review (with its dependents only, and the block stays on a re-run until its block file is deleted), records a choice above the bar as a proposed decision and builds on it (blocking only when it contradicts an accepted record), notes other choices in the report, and asks nothing until it ends |
| `foreman:testing-method` | "How do I prove this adapter?", or loaded on its own when Go tests are written, moved or deleted | nothing: the method for Go tests (the layer, ports and fakes, the slow tag, golden files, the make targets and CI) and loremason's build files as the reference a repo copies |
| `sparky:review-design` | "Review the design in chain_…" | nothing: `loremason:reviewer` reviews the record with sparky's checklist (every value cited, the worst case used where a limit matters) |

Each skill that writes a record finishes with `mason sync` and `mason validate` and reports the new record's ID. A pack's lens (`foreman:review-change`, `foreman:review-change-contract`, `sparky:review-design`) runs the core's `loremason:reviewer` agent, so it needs the core plugin: without it, the lens says so, names the command that installs it, and stops. The core's own lens, `loremason:review-prd`, needs no pack.

| Agent | Does |
|---|---|
| `foreman:planner` | Cuts an accepted task into small step briefs, from its accepted change contract or, when it changes no symbols, from its own text, in waves that can run in parallel, and reports any gaps; each brief's bounds list symbols with one operation each, the helper files and packages moved, or files alone when there is no change contract or its files hold no symbols (where no toolset covers its code, the planner works out its symbols, and a run their call sites, from the code itself), with one fast test command and a contract-wrong exit, and a run derives the call sites and golden files; for a task with a change contract the first brief is wave 0; in a run it reads the run's saved symbol table and a fresh one for code changed since; stops on a task that changes code with symbols and has no accepted change contract, offering `foreman:draft-change-contract` |
| `foreman:pre-planner` | Splits an accepted PRD into task outlines in build order; writes nothing |
| `foreman:implementer` | Builds one accepted task or brief against its acceptance criteria, committing as it goes, each commit ending with the brief's `Brief:` line; stops and reports when the change contract doesn't fit the code; refuses a task that isn't accepted or has no record; stops on a whole task that changes code with symbols and has no accepted change contract |
| `loremason:reviewer` | Reviews a change against its intent, and tries to break it; a lens (`loremason:review-prd`, `foreman:review-change-contract`, `foreman:review-change`, `sparky:review-design`) gives it a checklist for its domain |
| `foreman:task-drafter` | Drafts one task from a conversation, as proposed, and flags a scope with more than one outcome |
| `foreman:task-reviewer` | Checks a task against the shape and changes nothing |
| `foreman:change-contract-drafter` | Drafts or revises an accepted task's change contract as a proposed plan (a change table, examples at their paths, a test per scenario), or applies a review round's fixes to it, and reads the product repo without changing it; writes nothing for a task that changes no symbols |
| `loremason:prd-drafter` | Drafts a new PRD for an initiative, or revises one it has, with its requirements, as proposed, each requirement resting on an accepted decision, and reads design docs in a product repo without changing them |
| `loremason:tech-spec-drafter` | Drafts or revises an initiative's tech spec, as proposed, holding only what several of its tasks share, and reads design docs in a product repo without changing them |
| `loremason:part-intake` | Reads one datasheet into an extraction file, then, in a separate run, writes the part record from that file alone, each value with its page and how it was read |
| `loremason:part-spot-check` | Confirms a sample of a part record's values against the datasheet, seeing only the two |

Inside Claude Code, `mason` reads the session's ID from `CLAUDE_CODE_SESSION_ID`, so findings and tasks recorded in it trace back to the session and its initiative. `LOREMASON_SESSION` overrides it, and names the session anywhere else. The core's hook only prints context. At startup, usually one line: the session's initiative, or a hint to name one with `mason session <slug>`; if `mason` isn't on your `PATH`, it says how to install it. With no usable session ID, it says to pass `--part-of <slug>` to `mason new`.

Plugin updates aren't automatic for this marketplace. Turn auto-update on in `/plugin` under Marketplaces, or update by hand there.

## Everyday commands

The skills run these for you, but every record is a plain file and `mason` works on its own.

| Command | Does |
|---|---|
| `mason init [folder]` | Make a folder (by default this one) a workspace. It refuses a folder inside another workspace, or one that already holds a workspace further down, unless you pass `--nested` |
| `mason new <type> --title "…"` | Create a record and print its path. Links are flags named after the type's edges (`--part-of`, `--blocked-by`, …), each repeatable except where the field takes one link, such as `--generated-by`, or an idea's `--part-of`. `--part-of` defaults to the session's initiative where the type allows only an initiative. `mason new <type> --help` lists them. A task in an initiative with no accepted requirement is still created, with a warning on stderr. An accepted PRD is locked: adding a requirement to it needs `--reopen`, which puts the PRD back to proposed, with a note on stderr |
| `mason sync` | Pin links, record fingerprints and regenerate the initiative pages. Run it after editing records. A file that is still the bare template `mason new` wrote is left alone, with a warning, until it is first written; after that sync may add header lines at any time, and if a file changed while sync ran, sync writes nothing (pages included), says so and exits failing; run it again |
| `mason validate [record]` | Check every record against its schema and the graph, or only the one record named (its own file and the held files it touches, no page checks); exits 1 if the file has errors |
| `mason show <id>` | Print a record, its shown fields and entries (a bill-of-materials line's candidates), and its links in both directions. `--links` writes each record as a Markdown link to its file; `--review` prints the command that opens it in the review tool set by `review` in the config. A promoted task is shown from its issue; `--refresh` asks GitHub about it now, ignoring the expiry |
| `mason gate <id or issue address>` | Say whether a task may be planned or built. Exit 0 prints the task's content (a promoted task's from its issue, or a cached copy with a note); exit 1 says why not: not a task, not accepted, its code model isn't accepted (a plan derived from the task, proposed or out of force), its accepted code model's link needs a re-check because the task was revised since, or isn't pinned yet (run `mason sync`), no record or two tracking the issue, the issue unread or deleted. A task that never had a code model passes on its status. It writes nothing and asks GitHub only for an accepted promoted task whose code model passes |
| `mason find <words>` | List the records whose title or body has all the words. `--links` writes each record as a Markdown link to its file |
| `mason session [initiative]` | Name this session's initiative, or with no argument show it |
| `mason where [initiative]` | Show an initiative's stage and loose ideas, what's in progress, next, blocked and open, a section for each type with a heading (such as a bill of materials), and its notes. With no argument, it uses the session's initiative. `--links` writes each record as a Markdown link to its file. Promoted tasks are listed from their issues; `--refresh` asks GitHub about all of them now, ignoring the expiry |
| `mason symbols check <table>`, `mason symbols diff <old> <new>` | Check that a symbol table is well formed in the shared format (`mason symbols --help` states it), or diff two tables: the symbols added, removed and changed, with the old and new signature under a signature change. Needs no workspace; exits 1 when a table isn't well formed or can't be read |
| `sparky margin <chain>` | The `sparky` command, which installs with `mason`. Compute a chain's voltage and current margins from the supply to each load, from its elements and the part records they cite, and print each step and the result. Exits 0 only when every step passes |
| `mason dependents <id>` | List what relies on a record, directly or through others |
| `mason stale` | List links that need a re-check because their target changed or a newer acknowledgement of it was recorded |
| `mason recheck <id> <target>` | Show what changed in a link's target, or with `-m` record that it still holds (an issue or file change is acknowledged with `rehash` first) |
| `mason rehash <artifact>` | Show a held file's checksums or an issue's change, or with `-m` acknowledge it; the records that follow it are then flagged for `recheck` |
| `mason revise <id>` | Open a new revision before changing a record's meaning. An accepted PRD is locked, with its requirements: revising either needs `--reopen`, which puts the PRD back to proposed, with a trail naming what changed |
| `mason status <status> <id>...` | Set the status of one or more tasks, decisions, ideas, plans, PRDs, requirements and initiatives. A requirement under a PRD takes the PRD's status, so only rejected, deprecated or superseded can be set on it. A change validate would call an error is refused and the rest go through. Each record changed carries a trail (the status, session and actor, and for a PRD that `mason new` or `mason revise` put back to proposed, which command and which requirement) that `mason show` names, and the command then syncs. `--by <actor>` names the actor recorded in each trail, such as `run:<run id>`, in place of `LOREMASON_ACTOR`. Setting a status a record already has, under a different actor (or none when one was recorded), rewrites its trail instead of reporting it already set |
| `mason progress <progress> <id>...` | Set the progress of one or more tasks (todo, in_progress, blocked or done). A value the schema doesn't allow, a promoted task (its progress lives in its issue) and any other type are refused and the rest go through; exit 1 when any record wasn't changed. Progress is no part of a task's meaning, so there is no revision and no trail, and the command then syncs |
| `mason issue-body <task>` | Print a task's body to file as an issue, warning about links that won't work there. Refuses a task that is promoted or not ready |
| `mason hollow <task> --tracked-in <artifact>` | Promote a task: replace its content with a link to the issue artifact. The issue becomes the source of truth. `mason new task --tracked-in` is refused; use this |
| `mason toolset <product> <file>...` | Print, as JSON, the toolset that covers the files and each of its tools' commands. It refuses files that two of the product's listed toolsets cover |
| `mason install-toolsets` | Install each toolset a product lists in the config. It exits 1 naming each toolset it couldn't install |
| `mason reopened` | List the work resting on an assumption that has turned out wrong |

`issue-body`, `hollow`, `toolset` and `install-toolsets` are foreman's commands. They run in `mason`, which compiles in foreman's package, [`packs/foreman/`](packs/foreman/), with its tracker code (GitHub through `gh`, and the issue cache).

An `<id>` is a record's ID, such as `task_v6420t`. Link flags on `mason new` also take an initiative's slug. Run `mason <command> --help` for a command's flags.

A first run by hand, in a scratch folder:

```sh
mason init smoke-test && cd smoke-test
export LOREMASON_SESSION=smoke-1                               # an exported LOREMASON_SESSION overrides Claude Code's own session ID
mason new initiative --title "Smoke test"                      # prints graph/initiative/ini_….md; it's now the session's initiative
mason session                                                  # smoke-test
mason new task --title "Make the widget blue"                  # part of smoke-test, the session's initiative
mason sync                                                     # pin links and write the pages
mason validate [record]                                        # check every record, or just one; exits 1 on errors
mason where                                                    # what's in progress, next, blocked and open, and its notes
```

In another session, `mason session smoke-test` names the initiative once. `--part-of` still names a different one for a single record.

`mason` finds the workspace by walking up from the current folder, the way git finds `.git`. Edit records in your editor, then run `mason sync`.

| Variable | Means |
|---|---|
| `LOREMASON_WORKSPACE` | Use this workspace instead of searching up from the current folder. `sparky` reads this variable and no other |
| `LOREMASON_SESSION` | The session's name; `new` attaches each finding, idea, evidence and task it writes to the session's activity, and `recheck -m` and `rehash -m` attach the evidence they write. Overrides `CLAUDE_CODE_SESSION_ID`; use it outside Claude Code |
| `CLAUDE_CODE_SESSION_ID` | The session's name inside Claude Code, which sets it. Used when `LOREMASON_SESSION` is unset or blank |
| `LOREMASON_ACTOR` | Who ran the session |
| `LOREMASON_ISSUES_FETCH` | `on` or `off`: whether `where`, `show`, `find` and `gate` may ask GitHub about promoted tasks' issues in this run. Wins over `issues.fetch` in the config. Every `mason` command refuses any other value |

`.loremason/config.yaml` takes two keys for promoted tasks' issues:

| Key | Means |
|---|---|
| `issues.expiry` | How long a fetched issue is used before GitHub is asked again, a Go duration such as `5m` or `1h`. Default `5m` |
| `issues.fetch` | `on` (the default) or `off`. `off` stops `where`, `show`, `find` and `gate` asking GitHub |

The `toolsets` key, which lists the toolsets each product uses and the paths each covers, is described in [docs/conventions.md](docs/conventions.md#config-keys-and-command-flags).

[docs/conventions.md](docs/conventions.md) is the short guide to working in a workspace: IDs, links, revising, re-checking, how work moves from ideas to done, and who decides. Each core type's fields are defined by a JSON Schema in [`schema/`](schema/), and a pack's in `packs/<name>/schema/` (the sparky pack's chain is in [`packs/sparky/schema/`](packs/sparky/schema/)). [`schema/types.yaml`](schema/types.yaml), and a pack's own `types.yaml`, hold the rest: ID prefixes, which edges point where, and which fields make up a record's meaning.

## How it works

Each record is a Markdown file with YAML front matter under `graph/<type>/`, linked to the records it relies on. The files are the source of truth: readable in an editor, reviewable in a pull request, and mergeable like code. `mason` checks them against their schemas and answers questions such as "what is stale?" and "what relies on this?" from a SQLite index it builds from the files. Links are pinned to the version of the record they point at, so when a record changes, everything that relied on it is flagged for a re-check.

| Design | What it covers |
|---|---|
| [1. The model](docs/context-graph/01-model.md) | The record types, how they link, and the principles behind them |
| [2. The landscape](docs/context-graph/02-landscape.md) | How others solve the same problems, and what we borrowed |
| [3. The implementation](docs/context-graph/03-implementation.md) | Files, schemas, pins and fingerprints, the index, and the `mason` command |

## Contributing

```sh
make test                           # run the fast tests, with the race detector
make test-slow                      # run every test, the slow ones that run git or go included
make bench                          # compare benchmarks with main (benchstat), on demand
make check                          # run every check a commit must pass, as CI does
go test ./internal/check -update    # rewrite the expected diagnostics of the check fixtures
go run ./cmd/mason --version        # run without installing
make install                        # install mason, sparky and foreman from your clone
claude --plugin-dir plugins/core --plugin-dir plugins/foreman --plugin-dir plugins/sparky   # run Claude Code with the plugins loaded from your clone
```

With `--plugin-dir`, edits to skills, agents and the hook take effect in the next session or after `/reload-plugins`. Run `mason` against a scratch workspace while you develop, never your real one.

[docs/development.md](docs/development.md) covers how the code is organised, the principles it follows, and the loop for building a task.

## Licence

[MIT](LICENSE)
