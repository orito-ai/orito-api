---
name: update-actions-deps
description: >
  Update the GitHub Actions used in this repository's workflows. Creates a branch,
  checks for newer versions with a 72-hour embargo, reviews source diffs for
  supply-chain safety, keeps every action pinned to a commit SHA, fixes version
  inconsistencies, then commits and opens a pull request. Use this skill whenever the
  user wants to update GitHub Actions, bump action versions, audit action pins, or pin
  actions to commit hashes. Triggers on phrases like "update actions", "bump actions",
  "update GitHub Actions dependencies", "pin actions to hashes".
---

# Update GitHub Actions Dependencies

Update every action used in `.github/workflows/` (and `.github/actions/*/`, if that
exists). Review the diffs, keep every action pinned to a commit SHA, and never choose
a release published less than 72 hours ago.

Every action is pinned to a SHA, GitHub's own (`actions/*`, `github/*`) included, so
the embargo and the review cover every update. The versions of the tools that the
setup actions install (`go-version-file`, `java-version`) belong to the `update-go`
and `update-tools` skills, and the buf that `buf-action` runs comes from `aqua.yaml`
(the `update-aqua-deps` skill). aqua installs the other tools, so do not add a setup
action for a tool in `aqua.yaml`.

## Step 1: Branch setup

```bash
git fetch origin main
BRANCH="actions-dep-update-$(date +%Y-%m-%d)"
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

## Step 2: Build the inventory

Find every `uses:` in `.github/workflows/*.y{a,}ml` and `.github/actions/*/action.y{a,}ml`.
Skip local actions (`./...`). Parse each into `owner/repo`, the pinned SHA and the
`# vX.Y.Z` comment:

```bash
grep -rhoE 'uses: *[^ ]+@[0-9a-f]{40} # v[^ ]+' .github/workflows/ .github/actions/ 2>/dev/null \
  | sort | uniq -c
```

| Category | Pattern | Referencing rule |
|----------|---------|------------------|
| Remote | any `owner/repo` | Commit SHA with the version in a comment: `@SHA # vX.Y.Z` |
| Local | `./.github/actions/*` | Skip |

The tag in the comment is the current version. Build a table of unique
(owner/repo, current version) pairs.

## Step 3: Look up the latest eligible versions

The **cutoff** is 72 hours before now, in UTC. A release published after it is not
eligible:

```bash
CUTOFF=$(date -u -d '72 hours ago' +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -v-72H +%Y-%m-%dT%H:%M:%SZ)
echo "$CUTOFF"
```

(The first form is GNU `date`, the second BSD and macOS.)

Run lookups in parallel where possible.

```bash
gh api "repos/OWNER/REPO/releases?per_page=30" \
  --jq '.[] | select(.prerelease == false and .draft == false) | "\(.tag_name)\t\(.published_at)"'
```

Pick the highest version published on or before the cutoff, including a new major
version. The list is in creation order, not version order: a maintainer can publish a
patch for an older major after a newer major (`actions/checkout` published v6.1.0 after
v7.0.1), so compare versions, not positions. GitHub sets `published_at` when a release is
published, so it is the evidence of the release's age. A tag alone is not: its tagger
and commit dates are set by its author, and a new tag can point to an old commit. If the
action has no GitHub release for a newer version, do not update it: report it as
skipped (no verifiable publication time).

Resolve the chosen tag to a commit:

```bash
gh api "repos/OWNER/REPO/git/ref/tags/TAG" --jq '.object.type + " " + .object.sha'
```

If the type is `tag` (an annotated tag), dereference it with
`gh api "repos/OWNER/REPO/git/tags/OBJECT_SHA" --jq '.object.sha'`. If it is `commit`,
use that SHA.

Also check that the **current** tag still resolves to the pinned SHA. If it does not,
the tag moved: stop and report it to the user.

## Step 4: Security review of the diffs

The most important step. Read `references/security-review-guide.md` first.

```
https://github.com/OWNER/REPO/compare/CURRENT_REF...TARGET_REF.diff
```

Use WebFetch, or `curl -fsSL` as a fallback. For a diff over 10,000 lines, tell the user
that a full review was not possible, and focus on:

1. `action.yml` / `action.yaml` (entry points, inputs, `pre`/`post` steps)
2. new files, especially `.js`, `.sh` and `.py`
3. the entry point files that `action.yml` names in `main`, `pre` and `post`
4. `package.json` (new dependencies)
5. `dist/`: ignore its regeneration when the source changes explain it; if it looks
   disproportionate, follow `references/bundle-analysis.md`

Review GitHub's own actions as closely as the others: their pins are SHAs too.
`bufbuild/buf-action` gets the BSR token in `release.yml`; review how it handles the
token in every update.

### Mandatory rules

- **Critical** (secret exfiltration, obfuscated code, entry point changes,
  environment variable manipulation): do not use that version. Keep the current one
  and report the finding prominently.
- **Suspicious** (new network calls, new dependencies, unexpected file writes):
  investigate. If not clearly benign, do not use that version.
- **Suspicious versions must never be used, even if the user asks.**

### Reporting

```
### ACTION: CURRENT_TAG -> TARGET_TAG
- Release date: YYYY-MM-DD
- Diff: URL
- Verdict: SAFE / SUSPICIOUS (details) / MALICIOUS (blocked)
- Summary: one line
```

Or `### ACTION: CURRENT_TAG (already latest eligible)`.

## Step 5: Fix version inconsistencies

The same action must use the same version everywhere. An action aligned to a newer
version needs its own diff review (Step 4).

## Step 6: Handle breaking changes

For a major version change, read the release notes of **every** major version in
between, and the `action.yml` inputs and outputs at both versions. Follow what this
repository uses:

- `actions/setup-go` reads `go-version-file: go.mod`, so the `toolchain` line selects
  Go. Never write a Go version in a workflow. The jobs that run buf need it too:
  `scripts/setup-aqua.sh` installs aqua with `go install`.
- `bufbuild/buf-action` runs only in `release.yml`: it pushes with `push: true` and
  `push_disable_create: true`, and runs the buf that aqua puts on PATH, without
  `version`. Keep the steps before it: without a buf on PATH, it downloads the latest
  release.
- `actions/setup-java` installs the JDK that checks the Java golden output in the
  `generator` job; its version comes from the inputs, not the action.
- `actions/checkout` with `fetch-depth: 0` is needed where the jobs diff against
  another ref (`breaking`, `published-protos`, `release.yml`).

Adapt renamed or removed inputs, changed outputs, new required inputs, and changed
defaults. If a breaking change cannot be resolved with confidence, keep the current
version and report it as skipped.

## Step 7: Apply the changes

Edit every reference to `owner/repo@COMMIT_SHA # vX.Y.Z`, with the full tag in the
comment. Then check:

```bash
# References not pinned to a SHA with a version comment: must print nothing.
grep -rn 'uses:' .github/workflows/ .github/actions/ 2>/dev/null \
  | grep -v 'uses: *\./' \
  | grep -v '@[0-9a-f]\{40\} # v[0-9]'
# Every reference, to check each action has one SHA everywhere.
grep -rhoE 'uses: *[^ ]+@[0-9a-f]{40} # v[^ ]+' .github/workflows/ .github/actions/ 2>/dev/null \
  | sort | uniq -c
```

## Step 8: Review the changes

Read `git diff` in full: every version string updated as intended, no partial edits,
no unrelated changes. If `actionlint` is installed, run it.

## Step 9: Commit

Match the style of `git log --oneline -5`.

```bash
git add .github/
git commit -m "$(cat <<'EOF'
Update GitHub Actions dependencies

Update N actions to the latest eligible versions (72-hour embargo, cutoff
YYYY-MM-DDTHH:MM:SSZ).

| Action | Old | New | Verdict |
|--------|-----|-----|---------|
| owner/repo | vOLD | vNEW @sha | Safe |

Security review: <summary>

Breaking changes: <workflow changes made, or "none">

Skipped: <actions not updated, with reasons>

Co-authored-by: Claude <noreply@anthropic.com>
EOF
)"
```

Use the `Co-authored-by` trailer that `git log` uses.

## Step 10: Create the pull request

**Ask the user before pushing and creating the pull request.** Open it as a draft
unless the user says otherwise.

```bash
git push -u origin HEAD
gh pr create --draft --base main --title "Update GitHub Actions dependencies (YYYY-MM-DD)" --body "$(cat <<'EOF'
## Summary
Update GitHub Actions to the latest eligible versions (72-hour embargo).

## Updates
| Action | Old | New | Verdict |
|--------|-----|-----|---------|

## Security review
<per-action reports from Step 4>

## Breaking changes
- <workflow changes, or "None">

## Skipped
- <actions not updated, with reasons>

🤖 Generated with [Claude Code](https://claude.com/claude-code)
EOF
)"
```

CI on the pull request runs only `ci.yml`. Say in the pull request which changed
workflows (`release.yml`, `monthly-dependency-pass.yml`) run only on their next
trigger; `monthly-dependency-pass.yml` can be run by hand from the Actions tab.

## Edge cases

- **Actions without GitHub releases**: keep the current version and report it; see
  Step 3.
- **Monorepo actions** such as `actions/cache/restore`: the version applies to the
  whole repository.
- **Pre-releases**: never use them.
- **Deleted or archived repositories**: keep the current version and report it.
- **A SHA with no version comment**: find the tag of that SHA before building the
  diff URL, and add the comment.
