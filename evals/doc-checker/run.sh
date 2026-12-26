#!/bin/sh
# run.sh runs the doc checker's eval with `claude plugin eval`: pages with known
# mistakes, checked three times each. Run it when the checker's instructions or
# model change, never in CI or a build run: a full run costs several dollars.
# Arguments go to `claude plugin eval`, such as --case build-runs-recheck.
#
# A grader for each known mistake says whether it was reported. nothing-else
# fails when something not on the list was: look at it, and when it is true, add
# it to that grader's list.
#
# The cases stay out of plugins/foreman, so that installing the plugin doesn't
# bring the answers along. They run in a copy of the plugin made here. It needs
# loremason's whole git history.
set -e
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)
results=$here/results
copy=$(mktemp -d)
trap 'rm -rf "$copy"' EXIT
cp -R "$repo/plugins/foreman/." "$copy"
mkdir "$copy/evals"
for case in "$here"/*/case.yaml; do cp -R "$(dirname "$case")" "$copy/evals/"; done
cp "$here/layout.sh" "$copy/evals/"
for f in "$copy"/evals/layout.sh "$copy"/evals/*/scaffold.sh; do
	sed "s|@CASES@|$copy/evals|g; s|@REPO@|$repo|g" "$f" >"$copy/f"
	cat "$copy/f" >"$f"
done
rm "$copy/f"
mkdir -p "$results"
claude plugin eval "$copy" --trust-plugin --scaffold --ablation none --allow-tools Bash Agent \
	--concurrency 3 --no-publish --output-dir "$results" --report "$results/report.html" "$@"
