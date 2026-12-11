# Conformance cases

One set of language-neutral cases, played by one mock server, checked in every Orito SDK. A case
added here is enforced in all four.

- `cases/<area>/<name>.yaml`: the cases. Each is validated by `case.schema.json`; its `id` is its
  path without `.yaml`.
- `cmd/orito-mock`: the mock server. It embeds the cases, so a pinned version always serves the
  cases it was released with.
- Each SDK has a runner in its own tests that builds a client, makes the calls, and reports
  each outcome to the mock in the canonical form below. The mock compares it with the case, so
  the comparison is written once.

## Running the mock

```sh
go run github.com/orito-ai/orito-api/cmd/orito-mock@vX.Y.Z           # embedded cases
go run ./cmd/orito-mock -cases .                                              # this checkout's cases
```

It listens on a free loopback port and prints its base URL as the first line on stdout.
With `-results <file>`, it also appends one JSON line per session report to the file: the case,
the session and its failures. A harness that runs several SDKs against one mock collects every
outcome from it.

## Protocol

| Request | Response |
|---|---|
| `GET /_conformance/cases` | `{"cases": [ids]}` |
| `POST /_conformance/sessions {"case": id}` | `session`, the client settings (`baseUrl`, `tokenUrl`, `jwksUrl`, `issuer`, `clientId`, `clientSecret`, `tenantId`), and `case`: `clock`, `maxAttempts`, `scopes` and `steps` |
| `POST /_conformance/sessions/{id}/steps/{n}` with `{"result": …}` or `{"error": …}`, and `"sleepsMs": [...]` | `{"failures": [...]}` for that step |
| `GET /_conformance/sessions/{id}/report` | `{"failures": [...]}` for the whole session; a case passes when it is empty |

Each step is either `{"call", "args"}` or `{"advanceClockMs"}`. Signed userinfo tokens are already
filled into `args`.

A runner builds its client with:
- the session's URLs and credentials, and `maxAttempts` and `scopes` from the case;
- a clock that starts at `case.clock` and moves only on `advanceClockMs`;
- a sleep hook that records each delay in milliseconds and returns at once;
- retry jitter fixed at 1.0, so backoff delays are exact.

It reports every call step, including the delays recorded during that call, then reads the
report.

## Calls

| Call | Args | Procedures |
|---|---|---|
| `getIdentity` | `id`, or `username`, or `attribute` and `value` | `GetIdentity` for `id`; `LookupIdentity` otherwise |
| `getIdentities`, `listAllIdentities` | `ids`, `usernames`, `kinds`, `groupIds`, `keywords`, `page`, `pageSize` | `BatchGetIdentities` for `ids`; one `LookupIdentity` per username; `ListIdentities` for the filters |
| `getGroup` | `id` or `code` | `GetGroup` for `id`; `LookupGroup` for `code` |
| `getGroups`, `listAllGroups` | `ids`, `codes`, `keywords`, `parentId`, `page`, `pageSize` | One `GetGroup` per ID; one `LookupGroup` per code; `ListGroups` for the filters |
| `verifyUserInfo` | `meta` (the MCP request `_meta` object) | |
| `verifyUserInfoToken` | `token` | |

The procedures are `orito.api.directory.v1.DirectoryService`'s. `kinds` are written without their
`KIND_` prefix, as `kind` is reported. A `listAll…` call asks for pages of 200 and follows
`nextPage` until a response has none.

A call takes only the args listed for it; the mock rejects a case with any other arg when it loads.
This repository's tests also check that every `kinds` arg in its cases names an `Identity.Kind`
other than `UNSPECIFIED`, because no case pins how an SDK sends a kind it doesn't know.

## Canonical results

Field names are camelCase. Times are RFC 3339 in UTC. Empty strings, empty lists and maps, zero
times and absent values are left out; booleans and numbers are always present.

- **Identity**: `id`, `kind` (without its `KIND_` prefix), `username`, `displayName`, `created`,
  `lastModified`, and the details of its kind: for a user `status` (as sent), `emails`
  (`address`, `primary`, `type`), `photoUrl`, `familyName`, `givenName`, `title`, `department`,
  `division`, `organization`, `employeeNumber`, `managerId`, `managerDisplayName`, `timeZone`,
  `region`, `language`, `groups` (`id`, `displayName`), `customAttributes`, `lastLogin`; for an
  AI coworker `description`.
- **Identity IDs** are opaque. The SDK sends the IDs it is given as they are and reports the IDs
  the API returns as they are. `missingIds` is the API's.
- **Custom attributes**: an object keyed by attribute name; each value is `displayName`, `type`
  (the definition's data type without its `DATA_TYPE_` prefix), `multiValued`, `unique` and
  `values`, the text of each value: strings as they are, integers in decimal, booleans as
  `true` or `false`, timestamps in RFC 3339. A value of a type the SDK doesn't know is left out.
- **Group**: `id`, `displayName`, `code`, `description`, `parentId`.
- **Requesting user**: `kind`, `id`, `tenantId`, `subject`, `displayName`, `username`, `email`,
  `customAttributes`, `issuedAt`, `expiresAt`.
- **Pages**: `getIdentities` is `{identities, page, missingIds}`; `getGroups` is `{groups, page}`;
  `page` is `{page, pageSize, totalItems, hasMore}`. `listAll…` calls are `{items}`.
- **Errors**: `class` is the shared stem (`NotFound`, `PermissionDenied`, `Unauthenticated`,
  `RateLimited`, `Unavailable`, `InvalidArgument`, `Internal`, `Unknown`), plus `code`,
  `message` (the server's), `procedure`, `httpStatus`, `errorId`, `serverReasons`, `reason`,
  `retryable`, and for `RateLimited` a `rateLimit` of `limit`, `remaining`, `reset` and
  `retryAfter`. Requesting-user errors are `UserInfoMissing` (`key`), `UserInfoInvalid`
  (`detail`), `UserInfoUnavailable` (`detail`; the signing keys couldn't be fetched),
  `UserInfoExpired` (`expiresAt`, `now`) and `UserInfoAudience` (`expected`, `got`).
  A configuration error is `Config` (`field`, `problem`).

## Expectations

An expected result or error lists only the fields it checks; a `null` asserts a field is absent.
Arrays must have the same length. With `exact: true` the whole value must match. `sleeps` lists
the exact backoff delays of a call; an empty list asserts it wasn't retried.

An expected result or error never holds an empty string, list or map under a key, since a
canonical result leaves those out and the key would be missing; write `null` instead. The mock
rejects such a case when it loads.

## Exchanges

Each exchange answers one endpoint: `token`, `jwks`, or a `procedure` path. Exchanges for the
same endpoint are used in order, each `times` times (default 1). The mock also checks what every
request must carry (client authentication on token requests; the Connect protocol header, a
bearer token, a JSON body, an `orito-sdk-` user agent and no cookies on procedure calls) and
compares procedure bodies as proto-JSON, where an absent field and its zero value match.

A case that lists no token exchange gets a default one minting `tok-1` for an hour, and a case
that verifies tokens gets a default key set. A case need not use either.

Tokens are written as `{sign: {claims, header, key, tamper}}`. `iss` and `aud` default to the
session's issuer and client ID; `exp`, `iat` and `nbf` may be relative to the case clock
(`+5m`, `-1m`). The mock generates its keys at start: `test-1` is published, and `test-2` is
not, unless a JWKS response lists it in `keys`.

## Live mode

The same runners can run cases against a real Orito deployment. In live mode the mock serves no
SDK traffic and plays no exchanges: each session hands the runner a real deployment's endpoints
and credential, and the mock only compares the reported outcomes with the case.

```sh
go run ./cmd/orito-mock -live profiles.json -vars vars.json                # the embedded live cases
go run ./cmd/orito-mock -live profiles.json -cases <dir> [-vars vars.json]  # live cases from a directory
```

The live cases for the public API are in [live/](live/), with the test tenant they expect.

- `-live` names a JSON file of profiles: `{"profiles": {"default": {...}, "<name>": {...}}}`. Each
  profile has `baseUrl`, `tokenUrl`, `jwksUrl`, `issuer`, `clientId`, `clientSecret` and
  `tenantId`, the settings a session hands out. `default` is required.
- `-cases` names a directory that holds live cases (not a checkout), instead of the embedded
  `live/`. A case's ID is its path inside that directory, without `.yaml`.
- Live cases have no `exchanges` and no `clock`. A session's clock starts at the current time, so
  real tokens are valid, and `advanceClock` still moves it. `client.profile` picks a profile; it
  defaults to `default`. `client.scopes` is still the scopes the client asks for.
- Each live case file is a Go `text/template`, rendered once at start with the `-vars` JSON, so a
  case can name the deployment's data: `{{ .users.alice.id }}`. A missing key is an error.
  `{{ tamper .token }}` changes a real token's signature so that it no longer verifies, and
  `{{ json .x }}` writes a value as JSON (which YAML reads), to expand a list or object.
- `sign:` still works. Its `iss` and `aud` default to the profile's issuer and client ID, and it
  uses the mock's own keys, which the deployment doesn't publish.

The embedded cases are never run live: their expectations depend on the exchanges.
