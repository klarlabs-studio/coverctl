#!/usr/bin/env bash
set -euo pipefail

scripts_dir=$(cd "$(dirname "$0")" && pwd)
work_dir=$(mktemp -d)
trap 'rm -rf "$work_dir"' EXIT

cp "$scripts_dir/../server.json" "$work_dir/server.json"
cd "$work_dir"
tag="v$(jq -er .version server.json)"
version=${tag#v}

check_fails() {
    local expected=$1
    local output
    if output=$(bash "$scripts_dir/check-release.sh" "$tag" 2>&1); then
        echo "Expected the release check to fail: $expected" >&2
        exit 1
    fi
    if [[ "$output" != *"$expected"* ]]; then
        echo "Expected '$expected', got '$output'" >&2
        exit 1
    fi
}

cat > CHANGELOG.md <<EOF
## [Unreleased]

## [$version] - 2026-01-01

### Fixed
- Example fix.
EOF

bash "$scripts_dir/check-release.sh" "$tag"

jq '.version = "0.0.0"' server.json > stale.json
mv server.json current.json
mv stale.json server.json
check_fails "server.json version"
mv current.json server.json

jq '.packages[0].identifier |= sub("/download/[^/]+/"; "/download/v0.0.0/")' server.json > stale.json
mv server.json current.json
mv stale.json server.json
check_fails "bundle URLs"
mv current.json server.json

cat > CHANGELOG.md <<EOF
## [Unreleased]

### Fixed
- A fix for a future release.

## [0.0.0] - 2026-01-01
- A fix from an earlier release.
EOF
check_fails "CHANGELOG.md"

cat > CHANGELOG.md <<EOF
## [$version] - 2026-01-01

### Fixed

---

## [0.0.0] - 2026-01-01
- A fix from an earlier release.
EOF
check_fails "CHANGELOG.md"

mkdir dist
assets=$(jq -er '.packages[].identifier | split("/") | last' server.json)
while IFS= read -r asset; do
    printf 'Test bundle %s\n' "$asset" > "dist/$asset"
done <<< "$assets"
cp server.json original.json
bash "$scripts_dir/prepare-mcp-manifest.sh"
cmp original.json server.json
while IFS= read -r asset; do
    digest=$(shasum -a 256 "dist/$asset" | cut -d' ' -f1)
    jq -e --arg asset "$asset" --arg digest "$digest" \
        '.packages[] | select(.identifier | endswith("/" + $asset)) | .fileSha256 == $digest' \
        dist/server.json > /dev/null
done <<< "$assets"
rm "dist/${assets%%$'\n'*}"
if bash "$scripts_dir/prepare-mcp-manifest.sh" > /dev/null 2>&1; then
    echo "Expected the manifest step to fail for a missing bundle" >&2
    exit 1
fi

echo "Release checks passed."
