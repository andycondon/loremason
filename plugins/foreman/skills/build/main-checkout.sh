#!/bin/sh
# main-checkout.sh prints the folder a build run keeps its run folder and
# worktree under: the workspace's folder in the repository's main checkout, or
# the workspace root as given when git gives no main checkout.
#
# Usage: main-checkout.sh <workspace root>
#
# It follows mason's own rule (MainCheckout in internal/vcs), step for step, so
# the run folder lands where mason resolves product folders from. It always
# exits 0 and prints one line, except on a usage error (exit 2). It uses only
# git and shell builtins.

if [ "$#" -ne 1 ]; then
	echo "usage: main-checkout.sh <workspace root>" >&2
	exit 2
fi
root=$1

# as_given prints the workspace root unchanged and ends the script.
as_given() {
	printf '%s\n' "$root"
	exit 0
}

out=$(git -C "$root" rev-parse --path-format=absolute --absolute-git-dir --git-common-dir --show-toplevel --show-prefix 2>/dev/null) || as_given

# The prefix line is missing at the top of the work tree and reads as empty.
{
	IFS= read -r gitdir
	IFS= read -r common
	IFS= read -r top
	IFS= read -r prefix
} <<END
$out
END

# Git older than 2.31 echoes --path-format as its first line and exits 0.
for p in "$gitdir" "$common" "$top"; do
	case $p in
	/*) ;;
	*) as_given ;;
	esac
done
prefix=${prefix%/}

if [ "$gitdir" = "$common" ]; then
	dir=$top
else
	# A linked worktree: the main checkout holds the common dir, when that is
	# a folder named .git in a repository that isn't bare.
	[ "${common##*/}" = .git ] || as_given
	[ "$(git -C "$root" config --bool core.bare 2>/dev/null)" != true ] || as_given
	dir=${common%/*}
	[ -n "$dir" ] || dir=/
fi
printf '%s\n' "$dir${prefix:+/$prefix}"
