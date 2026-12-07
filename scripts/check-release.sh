#!/usr/bin/env bash
# check-release.sh compares the schema at a release tag with the previous
# release tag and fails if it breaks the wire contract without a breaking
# version bump: a new major, or, while the module is v0, a new minor.
#
#   scripts/check-release.sh v0.2.0
set -euo pipefail

tag=${1:?usage: check-release.sh <tag>}
cd "$(dirname "$0")/.."

# buf comes from aqua.yaml.
scripts/setup-aqua.sh
PATH="$(scripts/setup-aqua.sh --path):$PATH"

if ! prev=$(git describe --tags --abbrev=0 --match 'v[0-9]*' "$tag^" 2>/dev/null); then
  echo "$tag is the first release; nothing to compare with"
  exit 0
fi

# major and minor of vMAJOR.MINOR.PATCH[-pre]
parse() { local v=${1#v}; v=${v%%-*}; IFS=. read -r major minor _ <<<"$v"; echo "$major $minor"; }
read -r major minor <<<"$(parse "$tag")"
read -r prev_major prev_minor <<<"$(parse "$prev")"

echo "comparing $tag with $prev (WIRE_JSON)"
if buf breaking --against ".git#tag=$prev"; then
  echo "no breaking changes"
  exit 0
fi

if (( major > prev_major )) || { (( major == 0 && prev_major == 0 )) && (( minor > prev_minor )); }; then
  echo "breaking changes are allowed: $prev -> $tag is a breaking version bump"
  exit 0
fi
echo "breaking changes need a new major version (or, in v0, a new minor): $prev -> $tag" >&2
exit 1
