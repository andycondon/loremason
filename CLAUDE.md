# CLAUDE.md

Guidance for agents working on loremason.

- **Read [docs/development.md](docs/development.md) before changing code.** It holds the principles, the test layout and the steps for building a task. This file doesn't repeat them.
- **Working in a workspace** (IDs, links, revising, re-checking): [docs/conventions.md](docs/conventions.md).
- **The design is in [docs/context-graph/](docs/context-graph/).** When code and design disagree, say so; don't quietly follow either.
- **Model first.** Don't write code for a new concept until its types and methods are written down and a person has reviewed them.
- **Before committing:** `gofmt -l .`, `go vet ./...`, `go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...`, `go test -race ./...` and `go run ./cmd/mason lint` must all be clean, and `claude plugin validate` must pass on `.` and on each plugin the marketplace lists. CI runs the same checks, with `go test` without `-race`.
- **This repository is public.** Commits, comments and docs don't mention private notes, people's details or IDs from outside this repository.
