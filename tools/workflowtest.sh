#!/bin/bash
# Runs the build workflow's tests (tools/workflowtest/) under the first
# JavaScript shell found: node, bun, deno or jsc. The workflow script is
# wrapped as a function and run against fake agents. With no shell installed
# it says so and exits 0, so a machine without one still passes make check.
set -euo pipefail
cd "$(dirname "$0")/.."
src=plugins/foreman/skills/build/build.workflow.js
out="$(mktemp -d)/all.js"
{
  echo 'if (typeof print === "undefined") { var print = console.log }'
  echo 'async function main(args, agent, log) {'
  sed 's/^export const meta/const meta/' "$src"
  echo '}'
  cat tools/workflowtest/fake.js tools/workflowtest/tests.js
} > "$out"
if command -v node >/dev/null; then node "$out"
elif command -v bun >/dev/null; then bun "$out"
elif command -v deno >/dev/null; then deno run "$out"
elif command -v jsc >/dev/null; then jsc "$out"
else
  jsc=$(ls /System/Volumes/Preboot/Cryptexes/OS/System/Library/Frameworks/JavaScriptCore.framework/Versions/A/Helpers/jsc 2>/dev/null || true)
  if [ -n "$jsc" ]; then "$jsc" "$out"
  else echo "workflowtest: no JavaScript shell (node, bun, deno or jsc) found; skipped"; fi
fi
