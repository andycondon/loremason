#!/bin/sh
# slowtag.sh keeps the slow build tag and the *_slow_test.go name together:
# every *_slow_test.go file and every .go file in internal/slowtest carries a
# //go:build line mentioning slow, and no other _test.go file does.
# Depguard can't see build tags, so make check runs this beside it.
cd "$(dirname "$0")/.." || exit 1
tagged='^//go:build (.*[^[:alnum:]_])?slow([^[:alnum:]_].*)?$'
bad=""
for f in $(find . -name '*_slow_test.go' -not -path './internal/slowtest/*') $(find ./internal/slowtest -name '*.go'); do
	grep -Eq "$tagged" "$f" || bad="$bad\n$f: no //go:build slow line"
done
for f in $(find . -name '*_test.go' -not -name '*_slow_test.go' -not -path './internal/slowtest/*' -not -path './.git/*' -not -path './.worktrees/*'); do
	grep -Eq "$tagged" "$f" && bad="$bad\n$f: has the slow tag but isn't named *_slow_test.go"
done
if [ -n "$bad" ]; then printf "slow tag and file name disagree:$bad\n"; exit 1; fi
