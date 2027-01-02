# Changelog

All notable changes to `coverctl` will be documented here. Relicta manages this file automatically.

## [Unreleased]

### Added
- `check --ratchet` compares each domain with its own recorded coverage, so a
  gain in one cannot hide a drop in another. When a recorded domain was renamed
  or removed, the overall coverage must not drop either. `--ratchet-branch`
  picks the baseline, `--ratchet-tolerance` allows a drop of that many
  percentage points (#174).
- `coverctl version` and `coverctl mcp doctor` say when a newer release is out
  ([#175](https://github.com/klarlabs-studio/coverctl/issues/175)), and when a
  release in between fixes a security problem. At most once a day, only for a
  person at a terminal, never in CI, a git hook, a coverage check or
  `mcp serve`; only public release data is asked, and nothing about you is sent.
  `COVERCTL_UPDATE_CHECK=off` or `update_check: false` in your own config
  switches it off. `coverctl version --json` is new.

### Fixed
- A zero or negative test timeout is no longer passed on to `dart test` and
  `flutter test`; like the other runners, they now get no timeout flag.
- LCOV coverage now uses the reported lines hit and lines found together
  when both counts are present. It counts individual lines if either
  count is missing or the file has inline Rust tests to exclude.
  If the two sources disagree, a file's coverage can change by a few
  percentage points (#173).
- Check release metadata and changelog notes before publishing, and label the
  coverage that counts toward policy in the terminal.

## [1.22.0] - 2026-12-29

Rust coverage can now leave out the test modules that sit inside source files.
Nothing changes unless you switch it on.

### Added
- `rust.exclude_inline_tests`, off by default: the lines of `#[cfg(test)] mod`
  blocks are not counted. It needs an LCOV report and the sources it was made
  from, and `compare` refuses while it is set. A config that `extends:` one with
  the setting on cannot switch it off.

### Changed
- Dependency updates: two pinned workflow actions and a dependency of the docs
  site. The program's own dependencies are unchanged.

## [1.21.0] - 2026-12-26

An agent can no longer get a passing check by measuring less, and it can tell
a coverage drop it caused from debt that was there before.

**Before you upgrade:** in agent mode, the default of `coverctl mcp serve`,
`check` now refuses `testArgs`, `configPath`, `domains`, `coverageScope`,
`fromProfile` and `incremental`. Each refusal says what to do instead. The CLI
and `--mode=ci` still take them.

### Added
- Canonical **system intent** (`docs/strategy/system-intent.md`) for the
  agent-native coverage-governance loop, capability-based execution,
  policy authority, and bidirectional MCP trust boundary.
- Typed `packages` capability on MCP `check`; agent mode rejects arbitrary
  `testArgs` (`INPUT_REJECTED_ARBITRARY_ARGS`) and alternate policy files
  (`INPUT_REJECTED_POLICY_OVERRIDE`).
- Agent mode rejects a `domains` filter (`INPUT_REJECTED_PARTIAL_POLICY`),
  `coverageScope` (same code — shrinking measurement can hide untested
  domains), `fromProfile` (`INPUT_REJECTED_SKIP_VERIFICATION`), and
  `incremental` (`INPUT_REJECTED_INCREMENTAL`) so check cannot hide
  failing policy slices, skip the test run, or auto-pass on an empty
  diff. CI/human mode still forwards `coverageScope` (pytest `--cov`,
  coverage.py `--source`, c8/nyc `--include`, jest
  `--collectCoverageFrom`). Go `coverpkg` stays policy-domain-derived.
- Typed `short` and `tags` are mapped on remaining runners: pytest `-m`,
  mix `--exclude/--include`, dart/flutter `--exclude-tags/--tags`,
  PHPUnit `--exclude-group/--group`, rspec `--tag`, Maven
  `-Dskip.slow.tests`/`-Dgroups`, Gradle `-Pskip.slow.tests`/`-Pgroups`.
- Eval harness `Scenario.Steps` measures the fail → debt → pass verify
  loop without a live LLM (`happy_verify_loop_fail_debt_pass`). Live
  `HTTPLLMJudge` / tool-selection still run when
  `COVERCTL_EVAL_LLM_JUDGE=1`.
- `check` classifies failures as `new_regression`, `existing_debt`, or
  `policy_fail` (per domain and top-level `failureKind`) so agents can
  distinguish a coverage drop from prior debt without an LLM. MCP check
  loads history whenever a history path is configured, not only when
  ratchet is on.
- Empty `coverageScope` stays the runner default (`--cov=.`) rather than
  being derived from domain Match globs. coverage.py/`--cov=src` strips
  the source-dir prefix so `src/**` no longer matches profile paths
  (python smoke). Go `coverpkg` remains policy-domain-derived.
- Typed `packages` capability is forwarded by every language runner:
  positional paths (pytest, mix, dart, phpunit, rspec, minitest, bats,
  meson, make, jest, npm), flagged modules (cargo `-p`, maven `-pl`,
  swift `--filter`), Gradle `:module:test`, sbt `module/test`, mill
  `module.test`, ctest `--tests-regex`, and c8/nyc `npm test --`.
  Integration runs copy `Packages` through instead of dropping them.
- macOS/Windows **platform smoke** workflow (CLI + process + path tests).
- Eval scenarios for covered vs uncovered edits (pass on already-covered
  files, fail on uncovered files, judges, and tool-selection that still
  calls `check`).
- Typed `timeout` is converted from Go duration (`2m`) into each runner's
  native unit (seconds, milliseconds, or dart `2m`) instead of being
  forwarded as a raw string.

### Fixed
- Windows path scope: POSIX/DOS rooted paths (`/etc/passwd`, `\Windows\…`)
  were joined into the project tree because `filepath.IsAbs` is false
  without a volume. Leading `/` and `\` are treated as rooted so MCP and
  path checks reject them.
- Git diff paths are slash-normalized after `Clean`, so Windows `\` output
  matches coverage keys.
- Nox VULN-001: `google.golang.org/grpc` 1.83.2, OpenTelemetry SDK 1.45.0,
  and docs npm upgrades (astro, sharp, svgo, js-yaml, devalue).

### Changed
- **The licence is now Apache-2.0 instead of MIT.** You may still use, change and
  sell it freely; new are an explicit patent grant and that changed files must
  say so. Releases published under MIT keep that licence.
- MCP output identifiers use reversible percent-encoding instead of `?`
  replacement, so distinct names (`src/über.go` vs `src/uber.go`) stay
  distinct.
- Reusable CI workflows and third-party actions pinned to immutable
  revisions; `secrets: inherit` removed from the Go CI caller (the
  reusable workflow declares no secrets). Nox version on the reusable
  caller is pinned to 1.30.1 to match `.nox/` fingerprints.

### Security
- Built with Go 1.26.12 and `golang.org/x/net` 0.64.0, which fix GO-2026-7052,
  -7051, -7049, -7039, -7037 and -6859 (#160).

## [1.20.0] - 2026-08-15

Agent-loop coverage governance: polyglot smoke, MCP telemetry, blog/RSS,
tool-selection evals, and gate/reporting correctness.

### Added
- **Polyglot smoke CI** for Python (pytest-cov), Node (c8), and Rust
  (cargo-llvm-cov) fixtures under `testdata/smoke/`. (#133)
- **MCP success telemetry** (`coverctl mcp serve --mcp-telemetry`) with
  check/suggest/debt emission, policy-fail / regression-caught signals, and
  `scripts/analyze-mcp-telemetry.py`. (#133)
- **Docs blog + RSS** via starlight-blog (posts under
  `docs/src/content/docs/blog/`, feed at `/coverctl/blog/rss.xml`). (#133)
- **Tool-selection eval harness** (`tool_selection` scenarios + live
  `HTTPLLMToolSelector` when `COVERCTL_EVAL_LLM_JUDGE=1`). (#133)
- GTM funnel scaffolding and usability recruitment/session templates under
  `docs/gtm/` and `docs/research/`. (#133)
- Codebase health improvements (assessment-driven hardening). (#130)

### Fixed
- **The unmatched-package warning could not see the packages that matter most.**
  It was derived from the coverage profile, but a package with no test files
  contributes no profile lines under a plain `go test ./...` — so a package that
  was *both* unmatched and untested, the exact case the warning exists for, was
  invisible to it. Package enumeration (`go list ./...`) now runs alongside the
  profile pass. (#127, #128)
- **The capability was lost at the wrapper.** The CLI wires a `MultiResolver`
  around the Go resolver; the warning type-asserts for the enumeration
  capability, and the assertion failed against the wrapper even though the
  resolver underneath implemented it. `MultiResolver` now forwards enumeration
  to the selected resolver. (#127, #128)
- Accept in-root absolute paths and stamp CLI version consistently. (#127)
- Python runner prefers `python3` and detects pytest-cov via import. (#133)
- Docs-only PRs now run required CI checks so branch protection can report.
  (#121)
- Security: bump `golang.org/x/text` and remediate known CVEs in Go + JS deps.
  (#120, #122)

### Changed
- Domain thresholds inherited from `policy.default.min` are now marked
  `80.0% (default)` in the table. (#127, #128)
- MCP domain policy minimum adjusted to 55 with a note on coverpkg merge
  inflation. (#133)

## [1.19.0] - 2026-07-10

### Added
- MCP tools advertise output schemas for data tools. (#116)

### Changed
- Bump `go.klarlabs.de/mcp` (v1.21.0 → v1.22.0). (#111, #115)
- Refresh nox baseline to fingerprint v2 (nox 1.7.0). (#113)
- Nox remediation for deps + actions. (#112)

## [1.18.0] - 2026-07-06

Security & correctness hardening from a full deep review. The headline theme is
**closing fail-open paths** — cases where the coverage gate reported PASS when it
should have FAILED.

### Fixed
- **Gate fail-open: MCP `check` ignored `failUnder`/`ratchet`.** The overall-floor
  and no-regression gates were enforced only on the CLI path, so an agent calling
  the `check` tool with `ratchet: true` or `failUnder: N` got `passed: true` even
  on a regression. Enforcement is now shared between the CLI and the MCP surface. (#103)
- **Gate fail-open: negative statement counts inflated coverage.** A crafted/corrupt
  coverage profile with a negative statement count underflowed a domain's denominator
  (coverage > 100%), passing the gate. The parser now rejects negative counts. (#103)
- **Gate fail-open: diff-coverage skipped specially-named files.** `git diff` under
  the default `core.quotePath` C-quoted non-ASCII filenames, which dropped them from
  the changed-file set. Now uses `git diff -z` with verbatim, NUL-framed paths. (#104)
- **Gate fail-open: broken `**` glob left domains unenforced.** A pattern like
  `src/**/*.py` matched zero directories, silently unenforcing that domain. Rewrote
  `**` matching (doublestar semantics) and now fail closed on a zero-match domain. (#106)
- Threshold comparison used the display-rounded percentage; 79.95% rounded up and
  passed an 80% gate. The raw percentage is now compared; rounding is display-only. (#103)
- `--ratchet` silently passed when the coverage history could not be read; it now
  fails closed on a baseline-load error. (#103)
- Bitbucket PR comments could duplicate because only the first page of existing
  comments was scanned; pagination is now followed. (#107)
- Windows path matching: exclude and directory attribution now normalize separators,
  fixing fail-open mis-attribution on `\`-separated paths. (#109)

### Security
- Path containment enforced on the annotation scanner and config `extends` resolution,
  preventing reads of files outside the module root via a crafted coverage report or
  `.coverctl.yaml` (the legitimate monorepo `extends`/upward search still works). (#105)
- MCP server: panic-recovery middleware (one bad tool call no longer kills the stdio
  session); `suggest{writeConfig:true}` is read-only in agent mode (config writes
  require `--mode=ci`) so an agent cannot silently relax the gate; config-write targets
  are scope-validated; `check` has a default runtime cap. (#108)
- VCS clients: reject cross-host redirects (GitLab `PRIVATE-TOKEN` can no longer leak
  to an attacker host); path-escape `owner`/`repo` segments; bound response bodies. (#107)
- Parsers/runners: input-size caps on all coverage parsers, JaCoCo integer-overflow
  guard, timeouts on tool-detection subprocesses, and bounded child-process output. (#109)

## [1.13.0] - 2026-03-01

### Added
- **15-Language Coverage Support**: Expand from 5 to 15 supported languages
  - Add C#/.NET (Cobertura via coverlet)
  - Add C/C++ (LCOV via gcov/lcov)
  - Add PHP (Cobertura via PHPUnit)
  - Add Ruby (LCOV via SimpleCov)
  - Add Swift (LCOV via llvm-cov)
  - Add Dart (LCOV via dart test)
  - Add Scala (Cobertura via scoverage)
  - Add Elixir (LCOV via mix test)
  - Add Shell (Cobertura via kcov)
- **Language-Agnostic Parser Registry**: Multi-format parser registry for automatic format detection
- **Security Baseline**: Nox security scanner baseline with 570 triaged entries

### Changed
- **Security Scanning**: Replace VerdictSec with nox for security scanning in CI and docs

### Fixed
- Resolve SEC-085 vulnerability: remove URL-embedded credentials in Homebrew tap script
- Use credential store for Homebrew tap clone in CI
- Resolve gofmt formatting issues in cli and annotations
- Handle Go workspace in ModulePath resolution

## [1.12.0] - 2026-02-01

## [1.11.0] - 2026-01-09

### Added
- **DDD Domain Layer**: Extract domain value objects (`Threshold`, `DomainName`, `FilePath`, `Percentage`)
- **Domain Aggregates**: Add `PolicyAggregate` and `CoverageAggregator` for business logic encapsulation
- **Domain Services**: Add `TrendService` and domain events for event-driven architecture
- **Application Handlers**: Extract `Check`, `Report`, `Watch`, `History`, `Analytics`, `PRComment` handlers

### Changed
- **Documentation**: Update for multi-language support (Go, Python, JavaScript, Rust, Java)
- **Test Coverage**: Improve coverage across domain (85.5%), autodetect (86.3%), gotool (81.1%)

### Security
- Fix command injection vulnerability in nodejs runner
- Fix path traversal vulnerability in history store
- Improve input validation in API clients (GitHub, GitLab, Bitbucket)

## [1.10.0] - 2026-01-07

### Added
- **Multi-Language Support**: Add coverage runners for Python, JavaScript, Rust, and Java
- **Auto-Detection**: Automatically detect project language from config files
- **Multi-Provider PR Comments**: Support for GitHub, GitLab, and Bitbucket PR annotations

## [1.7.1] - 2025-12-25

### Changed
- Lower Go version requirement from 1.25.5 to 1.24.0
- Update mcp-go to v1.1.0

## [1.7.0] - 2025-12-25

### Changed
- **MCP Server**: Migrate from `modelcontextprotocol/go-sdk` to `mcp-go` library
  - Fluent builder API for cleaner tool/resource registration
  - Simplified handler signatures (removed unused parameters)
  - Automatic EOF/graceful shutdown handling
  - Go version updated to 1.25.5

## [1.6.0] - 2025-12-25

### Added
- **MCP Server**: Add Model Context Protocol server via `coverctl mcp serve` for AI agent integration
  - Tools: `check`, `report`, `record` for programmatic coverage operations
  - Resources: `coverctl://debt`, `coverctl://trend`, `coverctl://suggest`, `coverctl://config`
  - STDIO transport for Claude Desktop and other MCP-compatible clients

### Fixed
- Correct jsonschema tag format for MCP SDK compatibility

## [1.5.0] - 2025-12-24

### Added
- **Brief output format**: `--output brief` for single-line LLM/agent-optimized output

## [1.4.0] - 2025-12-23

### Added
- **HTML coverage reports**: Generate styled HTML reports with `-o html` flag
- **Severity levels**: Add `warn` threshold for domains (WARN status between min and warn)
- **Badge generation**: `coverctl badge` command generates SVG coverage badges
- **Coverage trend tracking**: `coverctl trend` and `coverctl record` for historical analysis
- **Threshold suggestions**: `coverctl suggest` recommends optimal thresholds
- **Coverage delta**: `--show-delta` flag displays coverage changes from history
- **Domain-specific excludes**: Per-domain `exclude` patterns for fine-grained control
- **Watch mode**: `coverctl watch` for continuous coverage on file changes
- **Coverage debt report**: `coverctl debt` shows coverage shortfall and remediation effort
- **Integration coverage**: Support for Go 1.20+ binary coverage with `GOCOVERDIR`
- **Profile merging**: Combine multiple coverage profiles for unified analysis
- **Diff-based checks**: Enforce coverage only on changed files with `diff.enabled`
- **File-level rules**: Per-file minimum thresholds with `files` config
- **Annotations**: `// coverctl:ignore` and `// coverctl:domain=NAME` pragmas

## [0.1.0] - 2024-01-01
- initial scaffolding of the CLI, DDD layers, report tooling, and documentation
- strict DDD/TDD guidance with coverage enforcement and Relicta release configuration
