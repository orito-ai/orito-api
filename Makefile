# Every check CI runs is a target here, so a local `make check` matches CI.

CHECK_JSONSCHEMA_VERSION := 0.38.2
# What `make breaking` compares against. CI sets it to the pull request's base.
BREAKING_AGAINST ?= .git\#branch=main

# check-jsonschema, run without installing it: uvx if present, else pipx.
JSONSCHEMA := $(shell command -v uvx >/dev/null 2>&1 && echo "uvx -q check-jsonschema@$(CHECK_JSONSCHEMA_VERSION)" || echo "pipx run check-jsonschema==$(CHECK_JSONSCHEMA_VERSION)")

.PHONY: check lint format breaking contract test golden accept-protos

check: lint contract test

lint:
	scripts/check-protobuf-version.sh
	buf build
	buf lint
	buf format --diff --exit-code

format:
	buf format --write

breaking:
	buf breaking --against '$(BREAKING_AGAINST)'

# The contract, and every conformance case, against their JSON Schemas.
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
# is skipped without it.
test:
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "unformatted:"; echo "$$out"; exit 1; fi
	go vet ./...
	go test ./...

# Rewrite testdata/golden from the current generator output. Review the diff.
golden:
	go test ./internal/lang/... -run TestGolden -update

# Run after the protos under proto/orito/ are replaced: regenerate the golden
# files, then lint, compare with main and test. Our publish job runs it before
# each push, so what it runs is what a published copy must pass. It needs only
# Go and buf.
accept-protos: golden lint breaking test
