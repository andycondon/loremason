# CLAUDE.md

Guidance for agents working on loremason.

- **Read [docs/development.md](docs/development.md) before changing code.** It holds the principles, the test layout and the steps for building a task. This file doesn't repeat them.
- **Working in a workspace** (IDs, links, revising, re-checking): [docs/reference/records.md](docs/reference/records.md).
- **Docs:** each folder in `docs/` is for one kind of reader. [`.loremason.yaml`](.loremason.yaml) says which, and [Docs](docs/development.md#docs) how to change one.
- **The design is in [docs/context-graph/](docs/context-graph/).** When code and design disagree, say so; don't quietly follow either.
- **Model first.** Don't write code for a new concept until its types and methods are written down and a person has reviewed them.
- **Before committing:** `make check` must pass. CI runs the same target; the [Makefile](Makefile) says what it runs.
- **This repository is public.** Commits, comments and docs don't mention private notes, people's details or IDs from outside this repository.
