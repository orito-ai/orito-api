# Security Review Guide for Aqua-Managed CLI Tools

When reviewing diffs between aqua-managed package versions (or the aqua binary itself,
or the aqua-registry ref), look for these categories of suspicious changes.

The threat model differs from GitHub Actions: aqua downloads prebuilt binaries from
upstream releases and verifies SHA-256 checksums, so the **direct attack surface is the
upstream project itself** — its build pipeline, its release artifacts, and the integrity
of the registry definition that tells aqua where to fetch from.

## Critical (block the update)

- **Tampered release artifacts**: A release tag that points to artifacts hosted on a
  domain other than the project's known release domain (GitHub Releases for buf). Any unexpected hosting change in the registry definition.
- **Removed signature / checksum verification**: A registry entry that drops or weakens
  cosign / SLSA / GitHub artifact attestation verification compared to the previous
  version. Aqua honors registry-level verification settings — a registry change that
  silently disables verification is a critical concern.
- **Unannounced maintainer change**: The release was published by an account that has
  not previously appeared as a maintainer on that project. Cross-check the release
  author against the project's commit history and CONTRIBUTORS / governance docs.
- **Repo path change in the registry**: The registry now points to a different
  `owner/repo` than before for the same package name. Could be a legitimate move (e.g.
  project ownership transfer) — verify by reading the project README and announcements
  before accepting.
- **Build script tampering**: For projects whose release artifacts are built from
  source, suspicious changes in `Makefile`, `Dockerfile`, `.goreleaser.yaml`, GitHub
  Actions workflows in `.github/workflows/release.*`, or `Justfile` — anything that
  injects extra files or commands into the released binary.

## Suspicious (investigate further)

- **New external network calls in the tool itself**: The diff shows the tool now phones
  home, sends telemetry, or contacts a domain it didn't before. Investigate whether
  this is opt-in / documented.
- **Large surge of new dependencies**: Many new modules / crates / npm packages added in
  one release with no clear feature reason in the changelog.
- **Disproportionate diff size**: A patch-level bump (e.g. v1.2.3 → v1.2.4) with tens
  of thousands of changed lines. Either a major refactor incorrectly versioned, or
  injected code.
- **Diff includes unrelated binary blobs**: New `.bin`, `.exe`, large `.png`, or other
  binary files committed alongside source. Aqua doesn't run source — only ships
  binaries — but this is a smell worth flagging.
- **Changed asset URL pattern in registry**: The registry definition changes how
  binaries are downloaded (e.g. asset filename template change, format change). Could
  be benign (project renamed assets) or a redirection to attacker-controlled storage.

## Benign (typically safe)

- Normal version bumps with proportional diff sizes.
- Documentation, CHANGELOG, README updates.
- Test additions, refactoring with same external behavior.
- Transitive dependency bumps in lock files (`go.sum`, `Cargo.lock`, `package-lock.json`)
  consistent with the package's own bumps.
- New CLI flags or subcommands added without removing existing ones.
- Performance improvements, new platform support (e.g. adding `linux/riscv64` builds).

## Tool-specific notes

### bufbuild/buf

buf builds, lints, formats and compares the schema in `make lint` and `make breaking`,
locally and in CI, and the release workflow pushes the schema to the Buf Schema
Registry with the BSR token (`buf-action` runs aqua's buf). Watch for:
- changes to `buf format` output or lint rules: the `.proto` files are published from
  the Orito service's source code and cannot be changed here, so such a change blocks
  the update until they are changed at their source;
- changes to `buf breaking` with `WIRE_JSON`, which guards the wire contract;
- any new network access beyond the Buf Schema Registry, and any change in how the
  BSR token is read or sent.

### golang/vuln (govulncheck)

govulncheck reads the code and its dependencies, and fetches the vulnerability
database from `vuln.go.dev`. Watch for any other network access, and for changes that
would report less: a vulnerability check that passes everything hides problems.

### astral-sh/ruff and nodejs/node

Both follow the SDK repositories, which reviewed them when they moved their pins.
ruff checks the Python golden output, and stands in for Python 3.10 in checking that
it compiles: watch for changes in how it reports invalid syntax and syntax newer than
its target version. Node.js runs tsc on the TypeScript golden output. Node.js is too large to review by diff: read the release notes and the
security releases instead. Watch for an SDK pin that moved without a review.

### npm/cli

npm installs ajv and tsc from `tools/package-lock.json` with `npm ci`, locally and in CI.
It is what checks the lockfile's integrity hashes and blocks install scripts, so watch
for changes that weaken either: integrity checks skipped or downgraded, scripts allowed
by default, new places it downloads from. Its diffs are large because it commits its
dependencies under `node_modules/`; review the release notes and the diff outside it.

### aqua itself (aquaproj/aqua)

This is the trust root for everything else. Be especially careful:
- Any change to `pkg/checksum/` — checksum verification logic
- Any change to `pkg/installpackage/` — install / extract code
- Any change to `pkg/cosign/` or `pkg/slsa/` or `pkg/attestation/` — verification
  weakening
- New supported package types or asset URL patterns — broader attack surface
- Changes to `pkg/policy/` — policy bypass risk

## Review process

1. Fetch the diff:
   ```
   https://github.com/OWNER/REPO/compare/CURRENT_TAG...TARGET_TAG.diff
   ```
2. **Check the diff size first.** If >10,000 lines, narrow the review scope to:
   - Build / release config (`.goreleaser.yaml`, `Dockerfile`, release workflows)
   - New top-level files
   - `main.go` / entry point
   - Imports / dependency manifest changes
   Report the diff size and that full review wasn't possible.
3. Scan for the critical patterns first — if any are found, STOP and report.
4. Check for suspicious patterns — investigate each one.
5. Cross-reference against published CVE / GHSA databases for the package.
6. Report findings: Safe / Suspicious (with details) / Critical (block).

## When in doubt

If you can't decisively classify a change as safe within the time budget, do not push
the update. Revert that one item and report the unresolved concern to the user. Skipping
an update is always cheaper than shipping a compromised one.
