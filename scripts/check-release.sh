#!/usr/bin/env bash
set -euo pipefail

tag=${1:-}
if [[ ! "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+([+-][0-9A-Za-z.-]+)*$ ]]; then
    echo "Pass a release tag, such as v1.2.3." >&2
    exit 1
fi

version=${tag#v}
if ! jq -e --arg version "$version" '.version == $version' server.json > /dev/null; then
    echo "Set the server.json version to $version in the release commit." >&2
    exit 1
fi

if ! jq -e --arg tag "$tag" '
    (.repository.url + "/releases/download/" + $tag + "/") as $prefix
    | (.packages | length > 0) and all(.packages[];
        .identifier | startswith($prefix) and
        (ltrimstr($prefix) | test("^coverctl-mcp-[a-z]+-[a-z0-9]+\\.mcpb$")))
' server.json > /dev/null; then
    echo "Set the server.json bundle URLs to use $tag in the release commit." >&2
    exit 1
fi

if ! awk -v heading="## [$version]" '
    /^## / {
        in_release = ($0 == heading || index($0, heading " - ") == 1)
        next
    }
    in_release && /^[[:space:]]*[^[:space:]#<]/ && /[[:alnum:]]/ { found = 1 }
    END { exit !found }
' CHANGELOG.md; then
    echo "Add release notes under $version in CHANGELOG.md in the release commit." >&2
    exit 1
fi

echo "Release files match $tag."
