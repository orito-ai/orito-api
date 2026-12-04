#!/usr/bin/env bash
# check-protobuf-version.sh fails unless buf.yaml and go.mod name the same
# release of cybozu/protobuf. buf.yaml pins the BSR module to the release
# label, and go.mod requires the Go module at the same tag: orito-sdkgen reads
# the options from the Go module, and buf builds the schema with the BSR one.
set -euo pipefail

cd "$(dirname "$0")/.."

buf_version=$(sed -n 's|^ *- buf\.build/cybozu/protobuf:\(v[^ ]*\)$|\1|p' buf.yaml)
go_version=$(awk '$1 == "github.com/cybozu/protobuf" { print $2 }' go.mod)

if [ -z "$buf_version" ] || [ "$(printf '%s\n' "$buf_version" | wc -l)" -ne 1 ]; then
  echo "buf.yaml must pin buf.build/cybozu/protobuf to one release label, such as :v0.20261124.0" >&2
  exit 1
fi
if [ "$buf_version" != "$go_version" ]; then
  echo "cybozu/protobuf differs: buf.yaml has $buf_version, go.mod has ${go_version:-none}" >&2
  exit 1
fi
