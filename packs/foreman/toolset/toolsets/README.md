# Shipped toolsets

Each `*.yaml` file here is a toolset foreman ships, compiled into mason. There are three: `go`, `javascript` and `markdown`.

A toolset file looks like this:

```yaml
name: example
files: ["*.ext"]
install: example-install
gate:
  format: example-format
  build: example-build
  check: example-check
  api: example-api
  test: example-test
fixers:
  - name: tidy
    run: example-tidy
symbols: example-symbols
lookup: example-lookup
mutate: example-mutate --since "$base"
```

- `name`: what a product's config calls the toolset.
- `files`: base-name patterns, where `*` matches any run of characters except `/`, `?` matches one character and `[...]` matches a class, for the files the toolset covers.
- `install`: the command setup runs in the workspace root; it runs on every setup, so it must be safe to rerun.
- `gate`: one command for each of the five gate steps (`format`, `build`, `check`, `api`, `test`), run in the product's checkout.
- `fixers`: commands that fix what the gate found, each with its own `name` and the command to `run`. A name can't repeat another tool's.
- `symbols`: the command that produces the product's symbols.
- `lookup`: the command that starts the code lookup server.
- `mutate`: optional. The command that mutation-tests what changed since the commit in the shell variable `base`, with the fast tests, run in the product's checkout. A build run runs it once for each task, for at most 2 minutes, and gives what it prints to the code review, so it should print only the mutants no test caught.

A tool named `measure`, with the measure role, comes from the product's config rather than the toolset file, and `mason toolset` lists it last.
