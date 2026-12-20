---
name: testing-method
description: "Go testing method: the layer proving a situation, ports and fakes, the slow tag, golden files, test cost. Use when writing, moving or deleting Go tests."
argument-hint: "[the situation to prove]"
---

# Testing method for Go

Prove each behaviour once, in the layer that owns it, with fast tests by default and slow ones behind a build tag. These rules apply to new tests. Where a repo's own development guide states a different test rule, the guide wins until that repo takes the method up; once it has, the guide's stated exceptions and the rules this skill doesn't cover still stand. When asked how to prove a situation, or when writing a test, answer with the four things the next section gives, in its order: the layer, the port and fake, the `slow` tag, and the golden file.

## Where to prove a situation

| Situation | Layer | Port and fake | `slow` tag | Golden file |
|---|---|---|---|---|
| A rule over values the domain holds | the domain | no port and no fake | not needed | not needed |
| Code that reads or writes disk | an adapter, tested on a temp folder, fast | a port and a fake only when the domain asks the disk during its work | not needed | not needed |
| Code that runs another program, a container, a long-running server or the network | an adapter, tested against the real thing; where a test can't reach it (a remote service), through a faked runner, fast | a port only when the domain asks during its work, with a fake; otherwise main reads the value and passes it in | needed for the real thing, not for the faked runner | not needed |
| Code that reads the clock or the environment | the domain, given the value as an argument; main, or an adapter, reads it | no port | not needed | not needed |
| A new output mode or output flag on a command | the command | no new port | not needed | needed for the new output mode |
| That a command calls the domain and prints what it returns | the command, in its one wiring test | no new port | not needed | not needed |

A situation that fits no row is placed by the same four questions in order: where its answer comes from, whether that is a port, whether its test is slow, whether it adds an output mode.

## Test rules

- A domain test builds real domain values and calls real domain code. It fakes only a port (a small interface the domain asks through, named for its question, whose answer comes from outside the process).
- A domain type hard to build without faking another is a design to fix, not a fake to write.
- Domain code takes the clock and the environment as values; main reads them. A value needs no port and no fake.
- Each adapter is tested against the real thing where a test can reach it, its own logic (queries, reply parsing, error classification) included; where it can't (a remote service), through a faked runner.
- An adapter with a fake shares one contract test with it, run against both; for a remote service, the contract test runs the adapter over its faked runner.
- Each command keeps one wiring test, and at least one golden-file test per output mode.
- No test checks a wall-clock bound, except that a test proving a duration cuts a wait short may bound it, with a comment. To guard against a blow-up, count the work (queries run, rows visited, records loaded) when that's cheap. Otherwise write a benchmark (`make bench`).
- A timeout test gives a short deadline and asserts the error that comes back (`ctx.Err()`, the classified error). A hang is caught by `go test -timeout`.
- No test sleeps to wait for an event: wait on the event itself. The one exception is a test proving something blocks, which may wait briefly, with a comment saying why.

## Slow tests

- A test that runs a container, another program, a long-running server or the network carries the `slow` build tag, so `make test` never builds it. Every other test is fast, a test on a temp folder included.
- A slow test calls `t.Parallel()` unless it shares state.
- An expensive fixture starts once per package, in `TestMain`, and each test gets its own namespace in it.

```go
//go:build slow

package store_test

import (
	"testing"

	"example.com/repo/internal/slowtest"
)

var db *slowtest.Database

func TestMain(m *testing.M) {
	db = slowtest.StartDatabase()
	defer db.Stop()
	m.Run()
}

func TestStoreSavesARecord(t *testing.T) {
	t.Parallel()
	ns := db.Namespace(t)
	_ = ns // test the adapter against ns
}
```

Keep the tag hard to miss. One test-support package, whose files all carry the tag, holds every helper that runs a container, another program, a long-running server or the network. The repo's depguard refuses imports of the container library and `os/exec` in test files and test-support packages outside it. So a test that uses one of its helpers without the tag fails to build in `make test`. Name the package so it ends in `test` (`slowtest`), so the reference's `.golangci.yml` exclusions already hold it.

## Make targets and CI

- `make check` runs the linters, again with the `slow` tag, then `make test`.
- `make test` runs only the fast tests (no `slow` tag), with the race detector and `-timeout`.
- `make test-slow` runs the whole suite with the `slow` tag (Go can't select tests by tag), with `-timeout`, no race detector and no test cache. It runs on demand and in CI.
- `make bench` compares benchmarks on the tree against its merge base with `main` using benchstat. It runs on demand only.
- Each test run lists its slowest tests against a soft budget of about one second per fast test; none fails on it.
- CI tests each tree once. It keeps Go's build and test cache between runs; the fast suite never runs with `-count=1`; a change touching no code (records, docs, the README) skips the Go jobs.
- Mutation testing runs only as `make mutate`, on demand, never in a build loop.

## Where rules live

- A rule a tool can check (an import, a call) is held by a linter, not by a test or an agent instruction.
- Each new linter starts from one line on what it takes off agents and how often that breaks.
- A repo's development guide names the method and lists no domain packages.
- An exception to a linter's rule is a `//nolint` with its reason at the line, or a path exclusion in the linter config with its reason.
- Any other exception is stated in the package doc comment (one package) or the development guide (the repo).

## The reference to copy

loremason's `Makefile`, `tools/go.mod` and `.golangci.yml`, at the root of https://github.com/andycondon/loremason, are the reference. A repo copies them once and owns the copy.

What a repo copies and adapts:

- the `install`, `test`, `test-slow`, `bench` and `check` targets, and `tools/test.sh`, which lists the slowest tests, and `tools/bench.sh`;
- golangci-lint and benchstat pinned in `tools/go.mod` and run with `go tool`;
- depguard's layer rule, which counts every package outside `cmd/` and the named adapter folders as domain;
- forbidigo refusing reads of the environment and the clock outside main and the adapters. The reference's rule also holds its adapters, so a repo whose adapter reads either exempts that adapter;
- depguard's rule refusing `os/exec` in test files and test-support packages outside the slow one;
- nolintlint requiring a reason on each `//nolint`.

Where the reference differs from the method:

- Its `check` also runs `claude plugin validate`, which only a plugin repo needs. A copying repo drops the loremason-only steps.
- Its `check` also lints with the `race` tag and for Windows, for files behind those constraints; a copying repo keeps them only for such files.
- It has no `mutate` target: the first repo needing one writes it.
