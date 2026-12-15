---
name: update-tools
description: >
  Update the test tools that aqua cannot install: the JSON Schema validator (ajv,
  ajv-formats, yaml), which moves to the latest eligible versions, and the golden-output
  checkers (tsc, Java, google-java-format), which follow the SDK repositories. Applies a
  72-hour embargo and a review of the upstream changes, then opens a pull request. Pass
  tool names to update only those tools (e.g. `/update-tools tsc`). Use this skill
  whenever the user asks to update, upgrade, or bump ajv, yaml, tsc, TypeScript, Java,
  or google-java-format. Triggers on phrases like "update tools", "bump tsc", "update
  ajv", "update the golden checkers".
argument-hint: "[tool ...]"
---

# Update Tools

Arguments given: `$ARGUMENTS`. Empty means every tool below; otherwise only the
named ones. Names are the first column of the inventory.

The embargo is hard: never use a release published less than 72 hours ago, even if
the user asks.

The tools in `aqua.yaml` (buf, govulncheck, ruff, npm and Node.js) belong to the
`update-aqua-deps` skill. The tools here are the ones aqua cannot install: npm
packages, a JDK and a jar.

## The inventory

### The JSON Schema validator

`TestJSONSchemas` runs `tools/validate-schemas.mjs`, which validates the contract and
the conformance cases with these packages. Each moves to its latest version published
before the cutoff:

| Tool | Pinned in |
|------|-----------|
| `ajv` | `ajv` in `tools/package.json` and `tools/package-lock.json` |
| `ajv-formats` | `ajv-formats` in the same files |
| `yaml` | `yaml` in the same files |

Their dependencies (`fast-deep-equal`, `fast-uri`, `json-schema-traverse`,
`require-from-string`) come with them in `tools/package-lock.json`. `npm install
--before` (Step 5) resolves every package from versions published before the cutoff,
so they keep the embargo too.

### The golden-output checkers

These tools check the golden output in the `generator` job of `ci.yml`. Each one must
be the version the SDK repository uses, so that the golden files pass the same checks
as the generated code in the SDK. Never move one ahead of the SDK, and never move one
that the SDK has not moved:

| Tool | Pinned in | Follows |
|------|-----------|---------|
| `tsc` | `typescript` in `tools/package.json` and `tools/package-lock.json` | `typescript` in `package-lock.json` of `orito-ai/orito-sdk-typescript` |
| `google-java-format` | `GJF_VERSION` and `GJF_SHA256` in `ci.yml` | `VERSION` and `SHA256` in `scripts/format.sh` of `orito-ai/orito-sdk-java` |
| `java` | `java-version` and `distribution` of `actions/setup-java` in `ci.yml` | the `checks` job in that repository's `ci.yml`, which runs `scripts/format.sh`, not the test matrix |

`actions/setup-go` reads the Go version from go.mod (see the `update-go` skill), and
the actions themselves belong to the `update-actions-deps` skill.

## Step 1: Branch setup

```bash
git fetch origin main
BRANCH="tools-update-$(date +%Y-%m-%d)"
branch_exists() {
  git rev-parse --verify "$1" >/dev/null 2>&1 || \
  git ls-remote --exit-code --heads origin "$1" >/dev/null 2>&1
}
if branch_exists "$BRANCH"; then
  N=2
  while branch_exists "${BRANCH}-${N}"; do N=$((N+1)); done
  BRANCH="${BRANCH}-${N}"
fi
git checkout -b "$BRANCH" origin/main
```

## Step 2: Record the current pins

```bash
jq -r '.packages | to_entries[] | select(.key | test("^node_modules/[^/]+$")) | "\(.key) \(.value.version)"' tools/package-lock.json
grep -nE 'GJF_VERSION|GJF_SHA256|java-version|distribution' .github/workflows/ci.yml
```

## Step 3: Find the targets

The **cutoff** is 72 hours before now, in UTC:

```bash
CUTOFF=$(date -u -d '72 hours ago' +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -v-72H +%Y-%m-%dT%H:%M:%SZ)
```

For the validator, find the latest stable version of each package published before
the cutoff. The npm registry sets these times, so authors cannot backdate them:

```bash
for p in ajv ajv-formats yaml; do
  curl -fsS "https://registry.npmjs.org/$p" | jq -r --arg c "$CUTOFF" \
    '.time | to_entries[] | select(.key | test("^[0-9]+\\.[0-9]+\\.[0-9]+$")) | select(.value < $c) | .key' |
    sort -V | tail -1 | sed "s/^/$p /"
done
```

A new major version may change the API that `tools/validate-schemas.mjs` uses: read
its release notes, and adapt the script or keep the current major and report it.

For the golden-output checkers, read each pin from the SDK repository's default branch:

```bash
raw() { gh api -H "Accept: application/vnd.github.raw" "repos/orito-ai/$1/contents/$2"; }
raw orito-sdk-typescript package-lock.json | jq -r '.packages["node_modules/typescript"].version'
raw orito-sdk-java scripts/format.sh | grep -nE '^(VERSION|SHA256)='
raw orito-sdk-java .github/workflows/ci.yml | grep -nE 'checks:|distribution|java-version'
```

For each pin that differs from ours, check the publication time of the SDK's version.
The npm registry and GitHub set these times, so their authors cannot backdate them:

```bash
curl -fsS https://registry.npmjs.org/typescript | jq -r '.time["X.Y.Z"]'
gh api "repos/google/google-java-format/releases/tags/vX.Y.Z" --jq '{published_at, draft, prerelease}'
```

If it is inside the embargo, keep ours and report it: the SDK moved early. Java is a
major version that `actions/setup-java` resolves, and its releases are not reviewed
here; follow the SDK.

### Categorize

| Tool | Old | New | Released | Status |
|------|-----|-----|----------|--------|
| ajv | 8.20.0 | 8.21.0 | YYYY-MM-DD | Eligible (latest before the cutoff) |
| tsc | 7.0.2 | 7.0.3 | YYYY-MM-DD | Eligible (follows the TypeScript SDK) |
| ... | ... | ... | ... | Skipped (too new) |

If nothing changes, tell the user and stop: no empty pull request.

## Step 4: Security review

The most important step. Read `references/security-review-guide.md` first. Review
before Step 5, which downloads and runs the new versions.

For the validator, no other repository reviewed the version: review it here. First
list every package that would change, dependencies included. The dry run prints a
`change PACKAGE OLD => NEW` or `add PACKAGE VERSION` line for each, and writes
nothing:

```bash
scripts/setup-aqua.sh   # install the pinned aqua, npm and Node.js
export PATH="$(scripts/setup-aqua.sh --path):$PATH" AQUA_GLOBAL_CONFIG="$PWD/aqua.yaml"
CUTOFF=YYYY-MM-DDTHH:MM:SSZ   # the cutoff of Step 3
npm install --prefix tools --dry-run --save-dev --save-exact --ignore-scripts --no-audit --no-fund \
  --before="$CUTOFF" ajv@X.Y.Z ajv-formats@X.Y.Z yaml@X.Y.Z
```

Then diff the published packages, which are what runs, for each `change` line, and
read the whole package for each `add` line (a new dependency is Suspicious until
reviewed):

```bash
npm diff --diff=PACKAGE@OLD --diff=PACKAGE@NEW
```

For a golden-output checker, the SDK repository chose the version. Find the pull
request that moved the pin there
(`gh pr list -R orito-ai/<repo> --state merged --search "<tool>"`), and link it in
the report. If it records a review of the upstream change, rely on it. If not, review
the upstream diff here:

```
https://github.com/OWNER/REPO/compare/CURRENT_TAG...TARGET_TAG.diff
```

Use WebFetch, or `curl -fsSL` as a fallback. For a large diff, focus on build and
release scripts, new dependencies, unusual commit messages, and known CVEs or GHSAs.

For the golden-output checkers, the checksums are part of each pin and must equal
the SDK's: tsc's integrity hashes in `tools/package-lock.json`, and the SHA-256 of the
google-java-format jar (Step 5).

### Verdicts

Classify each item as **Safe**, **Suspicious** or **Critical**:

- **Critical**: secret exfiltration, obfuscated code, a tampered release. Do not use
  that version.
- **Suspicious**: new network calls, new dependencies, unexpected file writes.
  Investigate; if not benign, do not use it.
- **Safe**: docs, tests, refactoring, ordinary version bumps.

**Suspicious versions must never be used, even if the user asks.** Report each review:

```
### TOOL: CURRENT -> TARGET
- Released: YYYY-MM-DD
- Diff: URL (or the SDK pull request that reviewed it)
- Verdict: Safe / Suspicious (details) / Critical (blocked)
- Summary: one line
```

## Step 5: Apply and verify

Edit only the pins in the inventory. Move the validator with npm, resolving every
package from versions published before the cutoff, then check that the lockfile
changed only in the packages reviewed in Step 4:

```bash
scripts/setup-aqua.sh   # install the pinned aqua, npm and Node.js
export PATH="$(scripts/setup-aqua.sh --path):$PATH" AQUA_GLOBAL_CONFIG="$PWD/aqua.yaml"
CUTOFF=YYYY-MM-DDTHH:MM:SSZ   # the cutoff of Step 3
npm install --prefix tools --save-dev --save-exact --ignore-scripts --no-audit --no-fund \
  --before="$CUTOFF" ajv@X.Y.Z ajv-formats@X.Y.Z yaml@X.Y.Z
git diff tools/package-lock.json
```

Move tsc with npm, which rewrites
`tools/package.json` and `tools/package-lock.json`, then check that the lockfile
records the same integrity hashes as the TypeScript SDK's:

```bash
scripts/setup-aqua.sh   # install the pinned aqua, npm and Node.js
export PATH="$(scripts/setup-aqua.sh --path):$PATH" AQUA_GLOBAL_CONFIG="$PWD/aqua.yaml"
raw() { gh api -H "Accept: application/vnd.github.raw" "repos/orito-ai/$1/contents/$2"; }
npm install --prefix tools --save-exact --ignore-scripts --no-audit --no-fund typescript@X.Y.Z
ts() { jq -S '[.packages | to_entries[] | select(.key | test("^node_modules/(typescript|@typescript/typescript-[^/]*)$")) | {key, version: .value.version, integrity: .value.integrity}]' "$1"; }
diff <(raw orito-sdk-typescript package-lock.json | ts /dev/stdin) <(ts tools/package-lock.json)
```

The diff must be empty. Never edit the lockfile by hand. CI and `make test` install
from it with `npm ci`, which fails on a hash that does not match.

Then run the golden checks with every tool required, as the `generator` CI job does.
`make test` installs the validator and tsc from `tools/package-lock.json`, and runs
`TestJSONSchemas` and `TestJSONSchemasReject` with the validator; fetch the jar outside the
repository, and use the current pins for the tools that did not change:

```bash
tools=$(mktemp -d)
curl -fsSL -o "$tools/gjf.jar" "https://github.com/google/google-java-format/releases/download/vX.Y.Z/google-java-format-X.Y.Z-all-deps.jar"
echo "SHA256  $tools/gjf.jar" | sha256sum -c -
ORITO_REQUIRE_TOOLS=1 ORITO_GJF_JAR="$tools/gjf.jar" make test
```

Without a local JDK, drop `ORITO_REQUIRE_TOOLS` and say in the pull request that CI
runs the checks that were skipped. If a new checker rejects the golden output, the
generator must change: report it and keep that pin, unless the user asks for the
generator fix in this pull request.

If a tool's CLI changed (a renamed flag, a removed subcommand), either adapt the
tests or workflow, or revert that tool and report it as skipped.

## Step 6: Review the changes

```bash
git status
git --no-pager diff origin/main
```

Only the pins in the inventory changed, plus any adaptation to a changed CLI.

## Step 7: Commit

Match the style of `git log --oneline -5`. A scoped update uses the title
`Update <tool> to <version>`.

```bash
git add .github/workflows tools/package.json tools/package-lock.json
git commit -m "$(cat <<'EOF'
Update tools

Update N tools to the versions the SDK repositories use (72-hour embargo,
cutoff YYYY-MM-DDTHH:MM:SSZ).

| Tool | Old | New | Verdict |
|------|-----|-----|---------|
| tsc | 7.0.2 | 7.0.3 | Safe |

Security review: <summary>

Skipped: <tools with reasons, or "none">

Co-authored-by: Claude <noreply@anthropic.com>
EOF
)"
```

Use the `Co-authored-by` trailer that `git log` uses.

## Step 8: Create the pull request

**Ask the user before pushing and creating the pull request.** Open it as a draft
unless the user says otherwise.

```bash
git push -u origin HEAD
gh pr create --draft --base main --title "Update tools (YYYY-MM-DD)" --body "$(cat <<'EOF'
## Summary
Update the JSON Schema validator to the latest eligible versions, and the
golden-output checkers to the versions the SDK repositories use (72-hour embargo).

## Updates
| Tool | Old | New | Verdict |
|------|-----|-----|---------|

## Security review
<per-tool reports from Step 4>

## Skipped
- <tools not updated, with reasons>

## Verification
- [x] <the checks of Step 5 that ran, and those left to CI>

🤖 Generated with [Claude Code](https://claude.com/claude-code)
EOF
)"
```
