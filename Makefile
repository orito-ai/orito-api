# Every check CI runs is a target here, so a local `make check` matches CI.

# aqua.yaml pins the CLI tools (buf, govulncheck, ruff, npm, Node.js), and
# scripts/setup-aqua.sh installs aqua and them on first use.
# Every recipe finds them first on PATH.
AQUA_PATH := $(shell ./scripts/setup-aqua.sh --path)
export PATH := $(AQUA_PATH):$(PATH)
# Tests run tools in temporary directories, where aqua would not find aqua.yaml.
export AQUA_GLOBAL_CONFIG := $(CURDIR)/aqua.yaml$(if $(AQUA_GLOBAL_CONFIG),:$(AQUA_GLOBAL_CONFIG))

# What `make breaking` compares against. CI sets it to the pull request's base,
# or in the merge queue to the merge group's base commit.
BREAKING_AGAINST ?= .git\#branch=main

# tools/package-lock.json pins ajv, which checks the JSON Schemas, and tsc, which
# the SDK's TypeScript checks use, with their integrity hashes. npm ci installs
# exactly that, and only when it changes.
# npm 12 blocks install scripts by default; --ignore-scripts also keeps them off
# with any other npm.
NPM_TOOLS := tools/node_modules/.package-lock.json
export ORITO_TSC ?= $(CURDIR)/tools/node_modules/.bin/tsc

.PHONY: check
check: lint test

# Install aqua and the tools in aqua.yaml.
.PHONY: setup
setup:
	./scripts/setup-aqua.sh

.PHONY: lint
lint: setup
	scripts/check-protobuf-version.sh
	buf build
	buf lint
	buf format --diff --exit-code

.PHONY: format
format: setup
	buf format --write

.PHONY: breaking
breaking: setup
	buf breaking --against '$(BREAKING_AGAINST)'

# gofmt, vet, and the tests: the contract and the conformance cases against
# their JSON Schemas, and the generator (model validation, golden output, and a
# build of the golden output). The JSON Schema checks need node and ajv; the
# TypeScript build needs tsc; the Python checks need ruff; the Java checks need
# javac, java and a google-java-format jar. The tools come from PATH or an
# ORITO_* variable (ORITO_NODE, ORITO_TSC, ORITO_RUFF, ORITO_JAVAC, ORITO_JAVA,
# ORITO_GJF_JAR), ajv from tools/node_modules, and a check is skipped without
# its tool. node and ruff come from aqua, and ajv and tsc from
# tools/package-lock.json.
# go test does not count these tools as inputs of its cached results, so
# -count=1 runs the tests again after a tool changes.
.PHONY: test
test: setup $(NPM_TOOLS)
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "unformatted:"; echo "$$out"; exit 1; fi
	go vet ./...
	go test -count=1 ./...

$(NPM_TOOLS): tools/package.json tools/package-lock.json | setup
	npm ci --prefix tools --ignore-scripts --no-audit --no-fund

# Known vulnerabilities in the code and its dependencies.
.PHONY: vulncheck
vulncheck: setup
	govulncheck ./...

# Rewrite testdata/golden from the current generator output. Review the diff.
.PHONY: golden
golden:
	go test -count=1 ./internal/lang/... -run TestGolden -update

# Run after the protos under proto/orito/ are replaced: regenerate the golden
# files, then lint, compare with main and test. Our publish job runs it before
# each push, so what it runs is what a published copy must pass. It needs only
# Go: it installs buf with aqua.
.PHONY: accept-protos
accept-protos: golden lint breaking test
