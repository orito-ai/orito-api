# Design: the public Orito API

This repository publishes the public Orito API, under the package `orito.api`. The Orito service
at `https://app.orito-api.com` implements it, and the four SDKs call it.

## Decisions

| Decision | Choice |
|---|---|
| Where the API is defined | With the source code of the Orito service. We publish the protos of every `orito.api` package here after each release of the service. This repository is where SDKs and readers get them, and its releases wait until the service serves their protos |
| Package prefix | `orito.api.<domain>.v1`, e.g. `orito.api.directory.v1` |
| Directory model | One `DirectoryService`. `Identity` is the main resource, with a `oneof` per kind |
| SDK code generation | `orito-sdkgen` generates each SDK's internal layer; the SDKs avoid a protobuf runtime dependency |
| Paging | Page numbers: `page` and `page_size` in; `next_page`, `total_pages` and `total_items` out. `unbounded` marks totals the server stopped counting, which are then lower bounds; clients follow `next_page`, never `total_pages` |
| List order | Lists are ordered by display name, then ID, so page-number paging is stable |
| Error reasons | A designed list, `errors.server_reasons` in the contract, sent in `X-Error-Reason`. Clients accept reasons they don't know |
| Deleted users | Not returned: not found by ID, and left out of lists. `STATUS_DELETED` is kept for a later version |
| Scopes | Named `<domain>.<access>`, e.g. `directory.read` |
| Shared types | A common package, `orito.api.type.v1`, for types more than one domain uses, such as paging |
| Group membership | On `UserDetails` only. Groups have no `ListMembers` |
| Publishing | A module on the Buf Schema Registry and generated reference docs |
| Design documents | Live in this repository, under `design/` |
| Language and region | Strings, not enums: a BCP 47 language tag (e.g. `ja-JP`) and an ISO 3166-1 alpha-2 region code (e.g. `JP`). A new language or region needs no schema or SDK release. The service rejects values it does not support, and the reference docs list the supported ones |

### Package naming

On Connect, the package is part of the wire path (`/<package>.<Service>/<Method>`), so it is
public API surface. The `orito.api` prefix is reserved for the packages published here. The
SDK-only options use `orito.sdk.v1`, because they are code generation metadata, not API.

### Why `Identity` is the main resource

A token's subject can be any kind of identity, so "who is this?" should be one call. With one
resource:

- One batch lookup resolves a mixed list of IDs, without routing between services.
- Shared fields (`id`, `display_name`, `username`) are defined once.
- A new kind is a new `oneof` arm, not a new service.

Trade-offs we accept:

- Callers who only want users have to unwrap `identity.user`. The SDKs can offer typed helpers
  (e.g. `client.Users().Get(id)`) in their hand-written layer.
- Older clients see an unknown kind as empty details. `compat/unknown-identity-kind.yaml`
  covers this.
- Scope is per RPC. If permissions for users and bots ever diverge, we will need to revisit this.

## API outline

The protos under `proto/orito/api/` are authoritative; this is a summary.

```proto
package orito.api.directory.v1;

service DirectoryService {
  rpc GetIdentity(GetIdentityRequest) returns (GetIdentityResponse);
  rpc BatchGetIdentities(BatchGetIdentitiesRequest) returns (BatchGetIdentitiesResponse); // max 100
  rpc ListIdentities(ListIdentitiesRequest) returns (ListIdentitiesResponse);  // kind filter, query
  rpc LookupIdentity(LookupIdentityRequest) returns (LookupIdentityResponse);  // by username or unique attribute

  rpc GetGroup(GetGroupRequest) returns (GetGroupResponse);
  rpc LookupGroup(LookupGroupRequest) returns (LookupGroupResponse);           // by code
  rpc ListGroups(ListGroupsRequest) returns (ListGroupsResponse);

  rpc ListAttributeDefinitions(ListAttributeDefinitionsRequest)
      returns (ListAttributeDefinitionsResponse);
}
```

- `GetIdentity` and `GetGroup` take an ID; `LookupIdentity` and `LookupGroup` take another unique
  key (a username, a unique attribute, or a group code).
- A user's custom attributes are one `repeated AttributeValue`, each holding typed values
  (strings, integers, booleans or timestamps). Uniqueness is a property of the attribute's
  definition, not of the value.
- `BatchGetIdentitiesResponse` reports `missing_ids` instead of failing the whole batch.
