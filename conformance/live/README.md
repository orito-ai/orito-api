# Live conformance cases

These cases run the four SDKs' conformance runners against a real deployment of the public API,
so they check the server as well as the SDKs. They are the release gate for the service that
implements `orito.api.directory.v1`: every case must pass against it before a release.

They are embedded in `orito-mock`, so a pinned version always runs the cases it was released
with:

```sh
go run github.com/orito-ai/orito-api/cmd/orito-mock@vX.Y.Z -live profiles.json -vars vars.json
```

Then run each SDK's conformance runner against the base URL the mock prints, as for the embedded
cases. See [../README.md](../README.md), "Live mode", for how sessions work.

## The test tenant

The cases expect a dedicated tenant that holds exactly the data below. Names, codes and values are
fixed here and must be set up exactly as written; the IDs the server assigns go in `vars.json`.
Nothing else in the tenant may match the keyword `Conformance`, in any case.

**Users**

| Key | Username | Display name | Family / given name | Primary email | Status | Direct group | badge | office | seat |
|---|---|---|---|---|---|---|---|---|---|
| `alice` | `conformance.alice` | Conformance Alice | Conformance / Alice | `conformance.alice@example.com` | active | Engineering | `B-100` | `Tokyo` | `101` |
| `bob` | `conformance.bob` | Conformance Bob | Conformance / Bob | | active | Engineering | `B-200` | `Tokyo` | `102` |
| `carol` | `conformance.carol` | Conformance Carol | Conformance / Carol | | active | Platform | `B-300` | `Osaka` | `103` |
| `deleted` | `conformance.deleted` | Conformance Deleted | | | deleted | | | | |

**Bot**: the bot of the `default` profile's client. A bot's display name is its client's name, so
install that client as `conformance-bot`. Client names are lowercase, and lists compare display
names byte by byte, so the bot comes after the capitalized names in the cases' expected orders.

**AI coworker**: username `conformance.reviewer`, display name `Conformance Reviewer`,
description `Reviews conformance runs`.

**Groups**

| Key | Display name | Code | Description | Parent |
|---|---|---|---|---|
| `parent` | Conformance Engineering | `conformance-eng` | | none |
| `child` | Conformance Platform | `conformance-platform` | The platform team | `parent` |

**Attribute definitions**

| Key | Name | Display name | Data type | Multi-valued | Unique |
|---|---|---|---|---|---|
| `badge` | `badge` | Badge | string | no | yes |
| `office` | `office` | Office | string | no | no |
| `seat` | `seat` | Seat | integer | no | yes |

**Clients**, one per profile:

- `default`: a client installed in the tenant with the `directory.read` scope.
- `noscope`: another client installed in the same tenant without `directory.read`. Its name,
  which is its bot's display name, must not contain `conformance`: keywords match regardless of
  case.

**Another tenant**, with one user whose ID goes in `otherTenant.userId`.

## vars.json

[vars.example.json](vars.example.json) shows the shape. It holds the IDs the server assigned:

- `users.<key>.id`: the full ID, `u-…@<tenant>`; `users.alice.localId`: Alice's ID without
  `@<tenant>`.
- `bot.id`, `aiCoworker.id`, `groups.<key>.id`, `attributes.<key>.id`.
- `otherTenant.userId`: a user of the other tenant.
- `unknown.userId` and `unknown.groupId`: IDs in valid form that name nothing in the tenant.

A case that names a key missing from `vars.json` fails at start.

## profiles.json

[profiles.example.json](profiles.example.json) shows the shape: a `default` and a `noscope`
profile, each with the deployment's endpoints and one client's credentials. Keep the real file out
of version control.

## What the cases check

- **Identities**: by ID with and without `@tenant`, for every kind; a user's full profile and typed
  attributes; batches of mixed kinds with missing IDs and duplicates; lookups by username (users
  and AI coworkers) and by unique attribute (string and integer).
- **Lists**: the order (display name, then ID, across kinds), the kind and group filters (direct
  members only), sub-groups by parent, page info and following `nextPage`.
- **Errors**: each with its code, HTTP status and reason from `errors.server_reasons`. That means
  unknown IDs, codes, usernames and attribute values; another tenant's IDs; deleted users; malformed
  IDs; non-unique attributes; values that don't parse; and a token without the scope.

Some reasons aren't covered here, because an SDK doesn't reliably send the request that would
cause them. `BATCH_SIZE` can't be reached, since the SDKs split a batch over `max_batch`.
`INVALID_PAGING` and `MISSING_ARGUMENT` may be caught by an SDK's own argument checks before any
request is sent. `INVALID_KIND` needs a kind the SDK doesn't know, and no case pins how an SDK
sends one. Cover those four in the service's own API tests, which call the procedures directly.
