#!/usr/bin/env bash
set -euo pipefail

manifest=$(cat server.json)
assets=$(jq -er '.packages[].identifier | split("/") | last' <<< "$manifest")
while IFS= read -r asset; do
    digest=$(shasum -a 256 "dist/$asset")
    manifest=$(jq --arg asset "$asset" --arg digest "${digest%% *}" '
        (.packages[] | select(.identifier | endswith("/" + $asset))).fileSha256 = $digest
    ' <<< "$manifest")
done <<< "$assets"

printf '%s\n' "$manifest" > dist/server.json
