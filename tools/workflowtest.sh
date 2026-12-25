#!/bin/bash
# Runs the build workflow's tests (tools/workflowtest/) under the first
# JavaScript shell found: node, bun, deno or jsc. The workflow script is
# wrapped as a function and run against fake agents. With no shell installed
# it says so and exits 0, so a machine without one still passes make check.
# Some shells (jsc) exit 0 on an unhandled promise rejection, so the script
# fails unless the output ends with the marker the tests print when all pass.
# Setting WORKFLOWTEST_ONLY runs only the tests whose names match it.
set -euo pipefail
cd "$(dirname "$0")/.."
src=plugins/foreman/skills/build/build.workflow.js
out="$(mktemp -d)/all.js"
# file_var declares $1 as the text of file $2, for the tests that read a page
file_var() {
  printf 'var %s = [\n' "$1"
  sed 's/[\\"]/\\&/g; s/	/\\t/g; s/^/"/; s/$/",/' "$2"
  printf '].join("\\n")\n'
}
{
  echo 'if (typeof print === "undefined") { var print = console.log }'
  echo 'async function main(args, agent, log) {'
  sed 's/^export const meta/const meta/' "$src"
  echo '}'
  file_var SKILL_MD plugins/foreman/skills/build/SKILL.md
  file_var RUN_PLANNER_MD plugins/foreman/agents/run-planner.md
  file_var TASK_WRITER_MD plugins/foreman/agents/task-writer.md
  file_var COMMAND_RUNNER_MD plugins/foreman/agents/command-runner.md
  # WORKFLOWTEST_ONLY, when set, is a JavaScript regular expression: only the tests whose names match it run
  printf 'var ONLY = "%s"\n' "$(printf '%s' "${WORKFLOWTEST_ONLY:-}" | sed 's/[\\"]/\\&/g')"
  cat tools/workflowtest/fake.js tools/workflowtest/tests.js
} > "$out"
run() {
  if command -v node >/dev/null; then node "$out"
  elif command -v bun >/dev/null; then bun "$out"
  elif command -v deno >/dev/null; then deno run "$out"
  elif command -v jsc >/dev/null; then jsc "$out"
  else
    jsc=$(ls /System/Volumes/Preboot/Cryptexes/OS/System/Library/Frameworks/JavaScriptCore.framework/Versions/A/Helpers/jsc 2>/dev/null || true)
    if [ -n "$jsc" ]; then "$jsc" "$out"
    else echo "workflowtest: no JavaScript shell (node, bun, deno or jsc) found; skipped"; fi
  fi
}
log="$(dirname "$out")/out.txt"
status=0
run 2>&1 | tee "$log" || status=$?
if grep -q '^workflowtest: no JavaScript shell' "$log"; then exit 0; fi
if [ "$status" -ne 0 ] || grep -q '^FAIL' "$log" || [ "$(tail -n 1 "$log" | grep -c '^workflowtest: all [0-9]* passed$')" -ne 1 ]; then
  echo "workflowtest: failed" >&2
  exit 1
fi
