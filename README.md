# orito-api

The shared schema for the Orito SDKs ([Go](https://github.com/orito-ai/orito-sdk-go),
[TypeScript](https://github.com/orito-ai/orito-sdk-typescript),
[Python](https://github.com/orito-ai/orito-sdk-python),
[Java](https://github.com/orito-ai/orito-sdk-java)).

It defines, once, everything the four SDKs must agree on: the RPCs they call, the shape of those
messages on the wire, and the constants around them (headers, error codes, retry and token
settings). A generator turns it into the internal layer of each SDK. The SDKs' public APIs stay
hand-written.

**Status:** pre-release. The API is published here but not served yet. Its production endpoints
in `contract/contract.yaml` are on `orito-api.com`, a domain kept for API clients so that it stays
put when the product's own domains change. Until v1.0.0, a minor release may contain breaking
changes.

`orito-sdkgen -lang go|typescript|python|java` generates, for each SDK, the procedure paths and
limits, the contract constants, and the wire messages with their decoders (and, where the language
needs them, encoders). Each SDK's hand-written JSON getters stay in the SDK; the generated code
calls them. `cmd/orito-mock` and `conformance/` are the conformance suite all four SDKs run.
Design documents live in `design/`.

## Layout

| Path | What it holds |
|---|---|
| `proto/orito/api/directory/v1/` | The public API: `DirectoryService` for identities of every kind, groups and attribute definitions |
| `proto/orito/api/type/v1/` | The public API: types every `orito.api` domain shares, such as paging |
| `proto/orito/sdk/v1/options.proto` | Custom options for SDK-only facts: each RPC's scope and batch limit |
| `contract/contract.yaml` | Constants that aren't tied to one RPC, validated by `contract/contract.schema.json` |
| `conformance/cases/` | Cases every SDK runs against `orito-mock`, which replays the server's side ([conformance/README.md](conformance/README.md)) |
| `conformance/live/` | Cases that run the SDKs against a real deployment, and the test tenant they expect ([conformance/live/README.md](conformance/live/README.md)) |
| `design/` | Design documents: why the API looks the way it does |

The `orito.api.*` packages are the public API the SDKs call (`design/public-api.md`). The
prefix is reserved for them: no other package, public or internal, may use it. `orito-sdkgen`
generates only their services.

We maintain the protos under `proto/orito/api/` and `proto/orito/sdk/` with the source code of
the Orito service at `https://app.orito-api.com`. After each release of the service, we push them to
`main` here. Before the push, `make accept-protos` regenerates the golden files in
`testdata/golden` from them and checks the result; the push includes those golden files. The push
comes before that release is deployed, so `main` can be ahead of the service for a while
([Development](#development) says when to tag a release). A pull request that changes them fails
CI; to propose a change to the schema, open an issue. Everything else here, such as
`contract/contract.yaml`, the conformance cases and the generator, is changed by pull request.

The protos carry two kinds of options that the service uses, from
[`buf.build/cybozu/protobuf`](https://buf.build/cybozu/protobuf): the input validation rules
(`cybozu.validate`) and the stability of each element (`cybozu.stability`).

## Using a release

Each release is a Go module tag. The generator and the mock embed the schema and the cases of
their release, so pinning one version pins all of them.

This repository has GitHub's immutable releases enabled: once a release is published, its tag
and assets can't be moved, changed or deleted, so a version always means the same schema. A fix
comes as a new version.

The schema is also published to the Buf Schema Registry as
[`buf.build/orito-ai/orito-api`](https://buf.build/orito-ai/orito-api), each release under the
label of its tag (`vX.Y.Z`). `buf.md` is the module's page there.

An SDK keeps the version it uses in a file and runs:

```sh
go run github.com/orito-ai/orito-api/cmd/orito-sdkgen@vX.Y.Z -lang go -out .   # regenerate the SDK's internal layer
go run github.com/orito-ai/orito-api/cmd/orito-sdkgen@vX.Y.Z -lang go -out . -check   # fail if it is out of date
go run github.com/orito-ai/orito-api/cmd/orito-mock@vX.Y.Z    # the conformance mock, for the SDK's runner
```

To check a deployment of the API with the SDKs' runners, run the live cases:

```sh
go run github.com/orito-ai/orito-api/cmd/orito-mock@vX.Y.Z -live profiles.json -vars vars.json
```

## Development

You need Go. [aqua](https://aquaproj.github.io/) manages the other tools: buf, govulncheck, ruff,
npm and Node.js. `aqua.yaml` pins their versions, and `aqua-checksums.json` holds the checksum of
every download. `make` installs aqua on first use with `scripts/setup-aqua.sh`, and aqua downloads
each tool the first time it runs, so you do not need to install any of them yourself. To change a
tool version, edit `aqua.yaml`, then run `./scripts/setup-aqua.sh --update-checksum` and commit both
files; CI fails when `aqua-checksums.json` is out of date.

```sh
make check      # build, lint, format check, tests (JSON Schemas, generator)
make breaking   # compare the schema with main (WIRE_JSON rules)
make vulncheck  # known vulnerabilities in the code and its dependencies
```

CI runs the same targets, and also checks every pull request for breaking changes against its
base branch. A release is a pushed `vX.Y.Z` tag, made only once the service serves the protos it
contains. `release.yml` compares it with the previous tag (`scripts/check-release.sh`), fails a
breaking change that isn't a breaking version bump, and then pushes the schema to the BSR.

The JSON Schema checks run ajv on Node.js, and the language checks need `tsc` and `ruff`, and
`javac`, `java` and a google-java-format jar. Node.js and ruff come from aqua, and `make test`
installs ajv and tsc with `npm ci` from `tools/package-lock.json`, which pins them with their
integrity hashes. Each of the others comes from `PATH` or an `ORITO_*` variable, and its check is
skipped locally without it. Set `ORITO_REQUIRE_TOOLS=1` to make a missing tool fail, as CI does.

### Changing the schema

The schema itself is published here, not edited here (see [Layout](#layout)). Its changes
follow these rules:

- The public API's names, numbers and comments are ours, not copied from anywhere. Comments
  become the API's reference docs, so write them for the people calling it.
- Every RPC needs `(orito.sdk.v1.method).scope`, and an RPC that takes a list of IDs needs
  `max_batch`.
- Types more than one `orito.api` domain uses go in `orito.api.type.v1`.
- Removing or renaming anything on the wire is a breaking change; `make breaking` reports it.

### Dependency updates

On the first day of every month, a workflow opens an issue with the checklist in
[.github/DEPENDENCY_PASS.md](.github/DEPENDENCY_PASS.md). Work through it: each item runs a
[Claude Code](https://claude.com/claude-code) skill that opens a pull request.

## License

[Apache License 2.0](LICENSE)
