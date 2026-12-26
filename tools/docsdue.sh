#!/bin/bash
# docsdue.sh shows what `foreman docs due`, built from this checkout, lists: the
# saved claims that may no longer hold. It shows them as one GitHub warning, and
# writes the whole list to the job's summary when GITHUB_STEP_SUMMARY names one.
# A list it can't make is a warning too, saying why. It prints nothing when no
# claim is doubtful, and always exits 0: a doubtful claim fails no pull request.
cd "$(dirname "$0")/.." || exit 0

# warn prints its argument as one warning. A workflow command is one line, so %
# and line breaks are written as GitHub reads them back, the % first.
warn() {
	local text=$1
	text=${text//\%/%25}
	text=${text//$'\r'/%0D}
	text=${text//$'\n'/%0A}
	printf '::warning::%s\n' "$text"
}

# summarise adds a heading and a text to the job's summary. The text is an
# indented code block, so that Markdown leaves it as written.
summarise() {
	[ -n "${GITHUB_STEP_SUMMARY:-}" ] || return 0
	{
		printf '## %s\n\n' "$1"
		printf '%s\n' "$2" | sed 's/^/    /'
		printf '\n'
	} >>"$GITHUB_STEP_SUMMARY"
}

# not_compared says that there is no list, and why.
not_compared() {
	warn "The claims weren't compared:"$'\n'"$1"
	summarise "The claims weren't compared" "$1"
}

tmp=$(mktemp -d) || {
	not_compared "mktemp couldn't make a temporary folder"
	exit 0
}
trap 'rm -rf "$tmp"' EXIT

# Built first and then run, so that what is shown of a failure is foreman's or
# the compiler's own words, without go run's "exit status 1".
go build -o "$tmp/foreman" ./cmd/foreman 2>"$tmp/stderr" &&
	"$tmp/foreman" docs due >"$tmp/list" 2>"$tmp/stderr"
status=$?

if [ "$status" -ne 0 ]; then
	# Go says what it downloads on stderr, which is no part of the reason.
	why=$(grep -v '^go: downloading ' "$tmp/stderr")
	not_compared "${why:-it failed with exit status $status and said nothing}"
elif [ -s "$tmp/list" ]; then
	list=$(cat "$tmp/list")
	where=""
	[ -n "${GITHUB_STEP_SUMMARY:-}" ] && where=" The job's summary has the whole list; this warning may be cut short."
	warn "These claims may no longer hold.$where"$'\n'"$list"
	summarise "Claims that may no longer hold" "$list"
fi
exit 0
