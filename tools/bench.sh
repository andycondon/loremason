#!/bin/bash
# bench.sh runs the benchmarks on the merge base with `main` (in a temporary git
# worktree, removed afterwards) and on the current tree, then prints benchstat's
# comparison. It runs on demand only: it is in neither `make check` nor CI.
set -eu
tmp="$(mktemp -d)"
trap 'git worktree remove --force "$tmp/main" 2>/dev/null; rm -rf "$tmp"' EXIT
git worktree add --detach --quiet "$tmp/main" "$(git merge-base HEAD main)"
(cd "$tmp/main" && go test -run '^$' -bench . -count 6 ./... >"$tmp/main.txt")
go test -run '^$' -bench . -count 6 ./... >"$tmp/tree.txt"
go tool -modfile=tools/go.mod benchstat main="$tmp/main.txt" tree="$tmp/tree.txt"
