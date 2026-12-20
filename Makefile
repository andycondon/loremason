# Targets for working on loremason from a clone. CI runs `make check`, so
# the laptop and CI run the same commands.

# bash, for `set -o pipefail` in check's plugin loop.
SHELL := /bin/bash

.DEFAULT_GOAL := check

.PHONY: install test check

# install builds mason and sparky from this clone into $GOBIN, or
# $(go env GOPATH)/bin when GOBIN is unset.
install:
	go install ./cmd/...

# test runs every test with the race detector.
test:
	go test -race ./...

# check runs everything a commit must pass, in order, and stops at the first
# that fails: gofmt (which exits 0 even when it lists files, so the recipe
# fails when it lists any), go vet, golangci-lint with .golangci.yml (the host
# build, then with the race tag, then for Windows, so depguard also reads the
# files behind those build constraints), the
# tests, then claude plugin validate on the marketplace and on each plugin
# it lists.
check:
	@out="$$(gofmt -l .)" || exit 1; \
	if [ -n "$$out" ]; then echo "gofmt -l . lists files that need gofmt:"; echo "$$out"; exit 1; fi
	go vet ./...
	go tool -modfile=tools/go.mod golangci-lint run
	go tool -modfile=tools/go.mod golangci-lint run --build-tags race
	GOOS=windows "$$(go tool -modfile=tools/go.mod -n golangci-lint)" run
	$(MAKE) --no-print-directory test
	claude plugin validate .
	set -o pipefail; \
	jq -r '.plugins[].source | select(type == "string")' .claude-plugin/marketplace.json | \
	while read -r p; do claude plugin validate "$$p" </dev/null || exit 1; done
