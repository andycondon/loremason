#!/bin/bash
# test.sh runs `go test` with the given arguments and prints what a plain run
# prints (a line per package, and the output of each failing test), then the
# five slowest tests against a soft budget of one second each. No test fails
# on the budget. It exits with go test's status. It needs jq.
set -u
out="$(mktemp)"
trap 'rm -f "$out"' EXIT
go test -json "$@" >"$out"
status=$?
jq -rj --slurp '
  def key: .Package + " " + (.Test // "");
  . as $all
  | [$all[] | select(.Action == "fail" and .Test) | key] as $failed
  | ($all[]
      | select((.Action == "output" or .Action == "build-output")
               and (.Test == null or (key | IN($failed[]))))
      | .Output // empty | select(. != "PASS\n")),
    "\nSlowest tests (soft budget 1s each; none fails on it):\n",
    ([$all[] | select(.Action == "pass" and .Test)] | sort_by(-.Elapsed) | .[:5][]
      | "  \(.Elapsed)s  \(.Package | sub("^github.com/andycondon/loremason/"; ""))  \(.Test)\(if .Elapsed > 1 then "  (over budget)" else "" end)\n")
' "$out"
exit "$status"
