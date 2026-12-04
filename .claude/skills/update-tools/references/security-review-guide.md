# Security Review Guide for Tools

When reviewing the changes between two versions of a tool, look for these categories
of suspicious changes. buf and aqua have their own guide in the `update-aqua-deps`
skill.

The direct attack surface is the upstream project: its build pipeline, its release
artifacts, and the code that runs on a developer's machine or in CI.

## Where each tool runs, and what it can reach

| Tool | Runs | Can reach |
|------|------|-----------|
| ajv, ajv-formats, yaml and their dependencies | locally, and in the `generator` CI job (`make test`) | the repository, read-only token |
| tsc, google-java-format, Java | locally, and in the `generator` CI job | the repository, read-only token |

None of them gets a secret, but they run on developers' machines.

## Critical (block the update)

- **Tampered release artifacts**: assets hosted somewhere other than the project's
  known release location (GitHub Releases, the npm registry), or a checksum that
  differs from the one published with the release.
- **Secret exfiltration**: code that reads tokens or credentials (`GITHUB_TOKEN`,
  netrc, npm tokens, cloud credentials) and sends them anywhere new.
- **Obfuscated code**: base64 or hex payloads that are decoded and executed, `eval`
  on dynamic strings, code that does not trace back to the source.
- **Unannounced maintainer change**: the release was published by an account that has
  not previously appeared as a maintainer of the project. Cross-check the release
  author against the project's commit history and governance documents.
- **Build script tampering**: suspicious changes in `Makefile`, `Dockerfile`,
  `.goreleaser.yaml`, release workflows, or packaging configuration (`package.json`
  scripts such as `postinstall`, Gradle or Maven build files): anything that
  injects extra files or commands into the released artifact.

## Suspicious (investigate further)

- **New external network calls**: the tool now phones home, sends telemetry, or
  contacts a domain it did not before. Find out whether it is opt-in and documented.
- **A surge of new dependencies**: many new modules or packages in one release with
  no feature in the changelog that explains them.
- **Disproportionate diff size**: a patch release with tens of thousands of changed
  lines.
- **New binary blobs**: `.bin`, `.exe`, `.so`, `.jar` or large encoded files committed
  alongside source.
- **New install-time hooks**: npm `preinstall`/`install`/`postinstall` scripts.

## Benign (typically safe)

- Version bumps with proportional diff sizes.
- Documentation, CHANGELOG and README updates.
- Test additions, and refactoring with the same external behavior.
- Dependency bumps in lock files (`package-lock.json`) consistent with the project's
  own changes.
- New flags or subcommands that do not remove existing ones.
- Performance improvements and new platform builds.

## Tool-specific notes

### SDK tools

tsc and google-java-format check the golden output the same way the SDK
repositories check the generated code. The SDK repository reviewed the version when it
moved its pin; check that its pull request recorded a review. The checksums are part
of the pin and must equal the SDK's: the integrity hashes of `typescript` and its
`@typescript/typescript-*` platform packages in `tools/package-lock.json` must equal
those in the TypeScript SDK's `package-lock.json`, and the SHA-256 of the
google-java-format jar that CI downloads must equal the Java SDK's.

### The JSON Schema validator

No other repository reviews these packages, so review the diff of each package that
changes, dependencies included, with `npm diff`: it compares the published tarballs,
which are what runs. ajv compiles each schema into JavaScript and runs it with
`new Function`; that is its design, not a finding. Watch instead for:
- any network or file access: validating needs neither, and the script reads the files
  itself;
- changes that would make the checks weaker: patterns compiled without the `u` flag
  (`unicodeRegExp`), formats that stop asserting, metaschema validation turned off;
- for yaml, a change of the default YAML version (1.2) or schema (core), which decides
  whether a bare date stays a string.

## Review process

1. Fetch the diff:
   ```
   https://github.com/OWNER/REPO/compare/CURRENT_TAG...TARGET_TAG.diff
   ```
2. **Check the diff size first.** If over 10,000 lines, narrow the review scope to:
   - build and release configuration (release workflows, packaging, `Dockerfile`),
   - new top-level files,
   - the entry points (`bin` scripts, `main` functions),
   - dependency manifest changes.
   Report the diff size and that a full review was not possible.
3. Scan for the critical patterns first: if any are found, STOP and report.
4. Check for suspicious patterns, and investigate each one.
5. Cross-reference the CVE and GHSA databases for the tool.
6. Report findings: Safe / Suspicious (with details) / Critical (block).

## When in doubt

If you cannot classify a change as safe, do not push the update. Revert that one item
and report the unresolved concern to the user. Skipping an update is always cheaper
than shipping a compromised one.
