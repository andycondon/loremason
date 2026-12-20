# Setting up a repo for the testing method

The rules for writing tests are in [SKILL.md](SKILL.md). This file is for setting up or changing a repo's Makefile, linters and CI.

## The slow tag

Keep the tag hard to miss. A test that runs a container, another program, a long-running server or the network lives in a `*_slow_test.go` file with `//go:build slow`, and calls `os/exec` or the container library directly. The repo's depguard refuses those imports in untagged test files and in test-support packages. Depguard can't see build tags, so it skips `*_slow_test.go` files, and a step in `make check` keeps the name and the tag together. Helpers with real logic live in one test-support package whose files all carry the tag; name it to end in `test` (`slowtest`), so the reference's `.golangci.yml` exclusions already hold it.

## Make targets

- `make check` runs the linters, again with the `slow` tag, then `make test`.
- `make test` runs only the fast tests (no `slow` tag), with the race detector and `-timeout`.
- `make test-slow` runs the whole suite with the `slow` tag (Go can't select tests by tag), with `-timeout`, no race detector and no test cache. It runs on demand and in CI.
- `make bench` compares benchmarks on the tree against its merge base with `main` using benchstat. It runs on demand only.
- Each test run lists its slowest tests against a soft budget of about one second per fast test; none fails on it.

## Linters and the guide

- Each new linter starts from one line on what it takes off agents and how often that breaks.
- A repo's development guide names the method and lists no domain packages.

## The reference to copy

loremason's `Makefile`, `tools/go.mod`, `.golangci.yml` and `.github/workflows/ci.yml`, at the root of https://github.com/andycondon/loremason, are the reference. A repo copies them once and owns the copy.

What a repo copies and adapts:

- the `install`, `test`, `test-slow`, `bench` and `check` targets, and `tools/test.sh`, which lists the slowest tests, and `tools/bench.sh`;
- golangci-lint and benchstat pinned in `tools/go.mod` and run with `go tool`;
- depguard's layer rule, which counts every package outside `cmd/` and the named adapter folders as domain;
- forbidigo refusing reads of the environment and the clock outside main and the adapters. The reference's rule also holds its adapters, so a repo whose adapter reads either exempts that adapter;
- depguard's rule refusing `os/exec` in untagged test files and test-support packages, and the `make check` step (`tools/slowtag.sh`) that keeps `*_slow_test.go` names and the `slow` tag together;
- nolintlint requiring a reason on each `//nolint`.
- the CI workflow, whose comments give its rules; a repo keeps the jobs it needs.

Where the reference differs from the method:

- Its `check` also runs `claude plugin validate`, which only a plugin repo needs. A copying repo drops the loremason-only steps.
- Its `check` also lints with the `race` tag and for Windows, for files behind those constraints; a copying repo keeps them only for such files.
- It has no `mutate` target: the first repo needing one writes it.
