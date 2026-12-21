# Shipped toolsets

Each `*.yaml` file here is a toolset foreman ships, compiled into mason. `go.yaml` is the one shipped toolset, `go`.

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
```

- `name`: what a product's config calls the toolset.
- `files`: base-name patterns, where `*` matches any run of characters except `/`, `?` matches one character and `[...]` matches a class, for the files the toolset covers.
- `install`: the command setup runs in the workspace root; it runs on every setup, so it must be safe to rerun.
- `gate`: one command for each of the five gate steps (`format`, `build`, `check`, `api`, `test`), run in the product's checkout.
- `fixers`: commands that fix what the gate found, each with its own `name` and the command to `run`. A name can't repeat another tool's.
- `symbols`: the command that produces the product's symbols.
- `lookup`: the command that starts the code lookup server.

A tool named `measure`, with the measure role, comes from the product's config rather than the toolset file, and `mason toolset` lists it last.
