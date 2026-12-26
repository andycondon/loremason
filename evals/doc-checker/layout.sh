# Sourced by each case's scaffold.sh, in an empty folder, with $case, $page and
# $versions set. It makes a git repository with a commit for each version of
# loremason's files, each with the case's page in place and, if it has one, the
# page's claims file. Nothing in it says it is a test, or holds the answers.
set -e
git init -q --template= -b main
for v in $versions; do
	git ls-files -z | xargs -0r rm -f
	git -C @REPO@ archive "$v" | tar -x
	mkdir -p "$(dirname "$page")"
	cp "$case/page.txt" "$page.md"
	[ ! -f "$case/claims.yaml" ] || cp "$case/claims.yaml" "$page.claims.yaml"
	git add -Af
	git -c user.name=dev -c user.email=dev@example.com -c commit.gpgsign=false commit -qm Update
done
