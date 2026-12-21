#!/bin/sh
# run-usage.sh prints, as one line of JSON, the turns and tokens of the agents
# of one workflow run, read from the host's agent transcripts on disk. It
# changes nothing.
#
# Usage: run-usage.sh <marker label> [label ...]
#
# The host keeps each workflow run in a folder of its own,
# <config>/projects/<project>/<session>/subagents/workflows/<run>/, where
# <config> is CLAUDE_CONFIG_DIR, else ~/.claude. The folder holds journal.jsonl,
# whose "started" lines give each agent's id and label, and one transcript,
# agent-<id>.jsonl, per agent. The run's folder is the one whose journal started
# an agent labelled exactly <marker label> (the newest, should two).
#
# A turn is a distinct assistant message: the transcript may split one message
# across several lines that repeat its usage, so each message counts once, with
# the usage of its last line. tokens holds input, cacheCreation, cacheRead and
# output.
#
# The output is {"found", "agents", "notAvailable", "total", "labels"}: agents
# counts the run's agents, notAvailable those whose transcript is missing or
# can't be read, and total sums the tokens of the rest. labels has one entry
# for each label given that the journal names: {"label", "available", "turns",
# "tokens"}, summed over the agents with that label; when one of them can't be
# read it is {"label", "available": false}. With no journal found, found is
# false, the counts are 0 and labels is empty.
#
# It exits 0 with that output, and 2, saying why on stderr, when it is given no
# marker label or jq is missing.

marker=${1:-}
if [ -z "$marker" ]; then
	echo 'usage: run-usage.sh <marker label> [label ...]' >&2
	exit 2
fi
shift
if ! command -v jq >/dev/null 2>&1; then
	echo 'run-usage.sh: jq not found' >&2
	exit 2
fi

root="${CLAUDE_CONFIG_DIR:-$HOME/.claude}/projects"
wanted=$(jq -cn '$ARGS.positional' --args "$@")
# the marker as the journal writes it, to pick the candidate journals quickly
needle=$(jq -cn --arg l "$marker" '{label: $l}' | sed 's/^{//; s/}$//')

journal=$(find "$root" -path '*/subagents/workflows/*/journal.jsonl' -type f -exec grep -lF -- "$needle" {} + 2>/dev/null | {
	newest=
	while IFS= read -r j; do
		started=$(jq -nR --arg l "$marker" '[inputs | fromjson? | select(.type == "started" and .label == $l)] | length > 0' "$j" 2>/dev/null)
		[ "$started" = true ] || continue
		if [ -z "$newest" ] || [ "$j" -nt "$newest" ]; then newest=$j; fi
	done
	printf '%s' "$newest"
})

if [ -z "$journal" ]; then
	echo '{"found":false,"agents":0,"notAvailable":0,"total":{"input":0,"cacheCreation":0,"cacheRead":0,"output":0},"labels":[]}'
	exit 0
fi
dir=$(dirname "$journal")

# one line per started agent: its id and its label
jq -nRc '[inputs | fromjson? | select(.type == "started" and (.agentId | type) == "string")] | unique_by(.agentId) | .[] | [.agentId, .label]' "$journal" 2>/dev/null |
	while IFS= read -r pair; do
		id=$(printf '%s' "$pair" | jq -r '.[0]')
		case $id in
		*[!A-Za-z0-9_-]* | '') continue ;;
		esac
		t="$dir/agent-$id.jsonl"
		u=
		if [ -r "$t" ]; then
			u=$(jq -nRc '[inputs | fromjson? | select(.type == "assistant" and (.message.id | type) == "string") | .message] | group_by(.id) | map(last.usage // {}) |
				{turns: length, tokens: {input: (map(.input_tokens // 0) | add // 0), cacheCreation: (map(.cache_creation_input_tokens // 0) | add // 0), cacheRead: (map(.cache_read_input_tokens // 0) | add // 0), output: (map(.output_tokens // 0) | add // 0)}}' "$t" 2>/dev/null)
		fi
		if [ -n "$u" ]; then
			printf '%s' "$pair" | jq -c --argjson u "$u" '{label: .[1], available: true} + $u'
		else
			printf '%s' "$pair" | jq -c '{label: .[1], available: false}'
		fi
	done |
	jq -sc --argjson want "$wanted" '
		def total: {input: (map(.tokens.input) | add // 0), cacheCreation: (map(.tokens.cacheCreation) | add // 0), cacheRead: (map(.tokens.cacheRead) | add // 0), output: (map(.tokens.output) | add // 0)};
		. as $all
		| {found: true, agents: length, notAvailable: (map(select(.available | not)) | length), total: (map(select(.available)) | total),
			labels: [$want[] as $l | $all | map(select(.label == $l)) | select(length > 0)
				| if all(.available) then {label: $l, available: true, turns: (map(.turns) | add), tokens: total} else {label: $l, available: false} end]}'
