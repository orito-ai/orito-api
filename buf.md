# Orito API

The Protocol Buffers schema of the Orito public API, shared by the Orito SDKs
([Go](https://github.com/orito-ai/orito-sdk-go),
[TypeScript](https://github.com/orito-ai/orito-sdk-typescript),
[Python](https://github.com/orito-ai/orito-sdk-python),
[Java](https://github.com/orito-ai/orito-sdk-java)).

- `orito.api.directory.v1`: `DirectoryService`, for the users, bots, AI coworkers and groups of
  a tenant, and their attribute definitions.
- `orito.api.type.v1`: types every `orito.api` domain shares, such as paging.
- `orito.sdk.v1`: custom options that record what the SDKs need to know about an RPC, such as
  its OAuth scope and batch limit. The Orito service never reads them.

The messages also carry the input validation rules of the Orito service and the stability of each
element, as options from [`buf.build/cybozu/protobuf`](https://buf.build/cybozu/protobuf).

Only the JSON form of these messages is on the wire. Releases are checked for breaking changes
with buf's `WIRE_JSON` rules.

**Status:** pre-release. Until v1.0.0, a minor release may contain breaking changes.

Each release is published under the label of its Git tag, such as `vX.Y.Z`. Depend on a release
label rather than on the default label.

The source, the contract constants and the SDK conformance suite are on
[GitHub](https://github.com/orito-ai/orito-api).
