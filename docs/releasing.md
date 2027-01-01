# Releasing coverctl

1. Open a release preparation PR. Move the notes for the release from
   `[Unreleased]` into a dated section for the new version in `CHANGELOG.md`.
   Set the version and bundle download URLs in `server.json` to match.
   The changelog and manifest must both be in the commit that will be tagged.
2. Before merging, run `bash scripts/check-release.sh "$tag"`, where `tag`
   is the planned release tag, including the leading `v`.
3. After the PR merges, use the normal release process to tag that commit.
   The tag starts the Release workflow, which checks the tagged files before
   publishing and adds the bundle hashes to `dist/server.json` for the MCP
   Registry.

## Resume after the GitHub release is public

Work from a clean checkout of the released commit. Set `tag` to its
release tag, then list the existing assets.

```bash
gh release view "$tag" --json isDraft,assets --jq '{isDraft, assets: [.assets[].name]}'
```

Resume at the failed step. GoReleaser rebuilds and signs files on each run.
Use the existing assets for recovery. If a signed asset is missing, recover
it from the original build and verify it against the published signed
checksums before uploading it. If the original files cannot be recovered,
prepare a new version.

- If the Homebrew update failed and this tag is still the latest release,
  download its archives with
  `gh release download "$tag" --pattern '*.tar.gz' --dir dist` and rerun
  `./scripts/update-homebrew-tap.sh "${tag#v}"` with `HOMEBREW_TAP_TOKEN` set.
  Skip this step if the formula already uses those archives.
- If any MCP bundles are missing, build from the tagged commit in a clean
  checkout with `./scripts/build-mcpb.sh "${tag#v}"`. Upload only missing files
  with `gh release upload "$tag" dist/<missing-bundle>`. Keep existing files
  and omit `--clobber` when uploading.
- If the version is missing from the MCP Registry, download all the published
  bundles with `gh release download "$tag" --pattern '*.mcpb' --dir dist --clobber`.
  This replaces local copies. Run `bash scripts/prepare-mcp-manifest.sh`.
  From `dist/`, run `mcp-publisher login github` with an account that can
  publish this server, then run `mcp-publisher publish`.
