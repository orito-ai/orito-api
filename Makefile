# Every check CI runs is a target here, so a local `make check` matches CI.

# aqua.yaml pins the CLI tools (buf, govulncheck, ruff, npm, Node.js), and
# scripts/setup-aqua.sh installs aqua and them on first use.
# Every recipe finds them first on PATH.
AQUA_PATH := $(shell ./scripts/setup-aqua.sh --path)
export PATH := $(AQUA_PATH):$(PATH)
# Tests run tools in temporary directories, where aqua would not find aqua.yaml.
export AQUA_GLOBAL_CONFIG := $(CURDIR)/aqua.yaml$(if $(AQUA_GLOBAL_CONFIG),:$(AQUA_GLOBAL_CONFIG))

CHECK_JSONSCHEMA_VERSION := 0.38.2
# What `make breaking` compares against. CI sets it to the pull request's base.
BREAKING_AGAINST ?= .git\#branch=main

# check-jsonschema, run without installing it: uvx if present, else pipx.
JSONSCHEMA := $(shell command -v uvx >/dev/null 2>&1 && echo "uvx -q check-jsonschema@$(CHECK_JSONSCHEMA_VERSION)" || echo "pipx run check-jsonschema==$(CHECK_JSONSCHEMA_VERSION)")

# tools/package-lock.json pins tsc, which the SDK's TypeScript checks use, with
# its integrity hashes. npm ci installs exactly that, and only when it changes.
# npm 12 blocks install scripts by default; --ignore-scripts also keeps them off
# with any other npm.
NPM_TOOLS := tools/node_modules/.package-lock.json
export ORITO_TSC ?= $(CURDIR)/tools/node_modules/.bin/tsc

.PHONY: check
check: lint contract test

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

# The contract, and every conformance case, against their JSON Schemas.
.PHONY: contract
contract:
	$(JSONSCHEMA) --check-metaschema contract/contract.schema.json
	$(JSONSCHEMA) --schemafile contract/contract.schema.json contract/contract.yaml
	$(JSONSCHEMA) --check-metaschema conformance/case.schema.json
	$(JSONSCHEMA) --schemafile conformance/case.schema.json conformance/cases/*/*.yaml

# The generator: gofmt, vet, and its tests (model validation, golden output,
# and a build of the golden output). The TypeScript build needs tsc; the Python
# checks need python3 and ruff; the Java checks need javac, java and a
# google-java-format jar. Each comes from PATH or an ORITO_* variable (ORITO_TSC,
# ORITO_PYTHON, ORITO_RUFF, ORITO_JAVAC, ORITO_JAVA, ORITO_GJF_JAR), and its check
# is skipped without it. ruff comes from aqua, and tsc from tools/package-lock.json.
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
