# Targets for working on loremason from a clone. CI runs `make check`, so
# the laptop and CI run the same commands.

# bash, for `set -o pipefail` in check's plugin loop.
SHELL := /bin/bash

.DEFAULT_GOAL := check

.PHONY: install test test-slow bench check

# install builds mason, sparky and foreman from this clone into $GOBIN, or
# $(go env GOPATH)/bin when GOBIN is unset.
install:
	go install ./cmd/...

# test runs the fast tests (those without the slow build tag) with the race
# detector, then lists the five slowest against a soft budget of one second.
test:
	tools/test.sh -race -timeout 2m ./...

# test-slow runs the whole suite with the slow build tag, the fast tests
# included, since Go can't select tests by tag. It runs with no race detector
# and no test cache, because a slow test talks to things outside the build.
# CI runs it in its own job.
test-slow:
	tools/test.sh -tags slow -count=1 -timeout 5m ./...

# bench runs the benchmarks on the merge base with main and on this tree, and compares
# them with benchstat. On demand only: it is in neither check nor CI.
bench:
	tools/bench.sh

# check runs everything a commit must pass, in order, and stops at the first
# that fails: gofmt (which exits 0 even when it lists files, so the recipe
# fails when it lists any), go vet and golangci-lint with .golangci.yml (the
# host build, then with the slow tag, then, for lint, with the race tag and for
# Windows, so depguard also reads the files behind those build constraints),
# the fast tests (the slow suite is make test-slow), then claude plugin
# validate on the marketplace and on each plugin it lists. It also fails when
# a *_slow_test.go file or a .go file in internal/slowtest lacks the slow
# build tag, or a tagged _test.go file isn't named *_slow_test.go
# (tools/slowtag.sh). It also fails when one of foreman's skills or agents,
# outside the testing method, names a language's tools (tools/nolanguage.sh). It also runs the build
# workflow's tests under a JavaScript shell when one is installed
# (tools/workflowtest.sh).
check:
	@out="$$(gofmt -l .)" || exit 1; \
	if [ -n "$$out" ]; then echo "gofmt -l . lists files that need gofmt:"; echo "$$out"; exit 1; fi
	tools/slowtag.sh
	tools/nolanguage.sh
	tools/workflowtest.sh
	go vet ./...
	go vet -tags slow ./...
	go tool -modfile=tools/go.mod golangci-lint run
	go tool -modfile=tools/go.mod golangci-lint run --build-tags slow
	go tool -modfile=tools/go.mod golangci-lint run --build-tags race
	GOOS=windows "$$(go tool -modfile=tools/go.mod -n golangci-lint)" run
	$(MAKE) --no-print-directory test
	claude plugin validate .
	set -o pipefail; \
	jq -r '.plugins[].source | select(type == "string")' .claude-plugin/marketplace.json | \
	while read -r p; do claude plugin validate "$$p" </dev/null || exit 1; done
