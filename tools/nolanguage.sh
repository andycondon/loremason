#!/bin/sh
# nolanguage.sh fails, naming each file and line, when a skill or agent under
# plugins/foreman/skills/ or plugins/foreman/agents/ names a language's tools.
# It skips plugins/foreman/skills/testing-method/, because that skill is the
# go toolset's testing method.
cd "$(dirname "$0")/.." || exit 1
out="$(grep -rnE '(^|[^[:alnum:]_])Go([^[:alnum:]_]|$)|[Gg]olang|`go`|gopls|go/packages|gofmt|go[[:space:]]+(test|vet|doc|list|build|install)' plugins/foreman/skills plugins/foreman/agents | grep -v '^plugins/foreman/skills/testing-method/')"
status=$?
if [ "$status" -gt 1 ]; then
	echo "nolanguage.sh couldn't read foreman's skills and agents"
	exit 1
fi
if [ -n "$out" ]; then
	echo "foreman's skills and agents name a language:"
	echo "$out"
	exit 1
fi
exit 0
