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
| What a doc says, or what an agent or a skill is told or does | none: no test reads them | no port | not needed | not needed |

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

A test using `os/exec` or the container library goes in a `*_slow_test.go` file with the tag; helpers with real logic live in the repo's one slow test-support package (`slowtest`), whose files all carry the tag.

## Running tests

- `make test` runs the fast tests, `make test-slow` the whole suite with the `slow` tag, and `make bench` compares benchmarks, on demand.
- Each run lists its slowest tests against a soft budget of about one second per fast test; none fails on it.
- Mutation testing runs only as `make mutate`, on demand, never in a build loop. The one exception is `foreman:build`, which runs its toolset's mutation tool once on what each task changed.

## Where rules live

- A rule a tool can check (an import, a call) is held by a linter, not by a test or an agent instruction.
- An exception to a linter's rule is a `//nolint` with its reason at the line, or a path exclusion in the linter config with its reason.
- Any other exception is stated in the package doc comment (one package) or the development guide (the repo).

## Setting up a repo

When setting up or changing a repo's Makefile, linters or CI, read [setup.md](setup.md).
