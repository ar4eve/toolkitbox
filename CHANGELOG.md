# Changelog

All notable changes to Toolkitbox are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and releases use
[Semantic Versioning](https://semver.org/). Sections used here are Added,
Changed, Fixed, Security, Documentation, and Internal; `Internal` covers CI,
release tooling, and test fixtures that do not change user-facing behavior.

## [Unreleased]

### Changed

- Removed experimental packaging scaffolding and documentation for system
  package registries that are not currently published. Supported install
  channels remain install.sh, npm, Homebrew, Scoop, Nix, Go install, direct
  binaries, and Linux packages.

## [0.10.1] - 2026-12-29

### Fixed

- npm Windows platform packages use `toolkitbox-windows-arm64` and
  `toolkitbox-windows-x64` names, avoiding npm registry spam detection on the
  `win32` package names. The launcher mapping, release tooling, and publish
  workflow were updated. Earlier unpublishable `win32` names are not referenced.

## [0.10.0] - 2026-12-29

### Added

- npm distribution: release builds a root `toolkitbox` launcher package plus six
  platform packages (`toolkitbox-darwin-arm64`, `toolkitbox-darwin-x64`,
  `toolkitbox-linux-arm64`, `toolkitbox-linux-x64`, `toolkitbox-windows-arm64`,
  `toolkitbox-windows-x64`) using `optionalDependencies`, with `npm publish
  --provenance --access public` when `NPM_TOKEN` is configured.
- Nix flake for direct installation with `nix profile install
  github:ar4eve/toolkitbox`, updated from release checksums with SRI hashes.
- Documentation and release tooling cover npm, Nix, and pkg.go.dev links;
  new packaging generator tests run in CI and release checks.

## [0.9.1] - 2026-12-28

### Added

- SPDX 2.3 JSON SBOM (`toolkitbox.spdx.json`) generated with pinned Syft
  v1.58.0 during releases, validated by `scripts/validate_sbom.py`, included in
  `checksums.txt` and build provenance attestations, attached to GitHub
  Releases, and linked from release notes.

### Changed

- Release notes include an SBOM download link; security docs and README explain
  the SBOM asset and how to inspect it.

### Internal

- Added SPDX validation tests to release tooling checks and CI.

## [0.9.0] - 2026-12-28

### Added

- Remote skill lifecycle commands: `toolkitbox skills check-remote` reports
  upstream changes and diffs, and `toolkitbox skills update-remote` requires
  explicit `--trust`, previews the diff and trust report, snapshots skill roots,
  records undo history, and refreshes provenance. `--force` is required to
  replace locally edited skills, and `--dry-run` previews without writing.
- Audit findings for remote skill provenance: local `skill_origin_changed` and
  `skill_origin_missing` warnings, plus cached `skill_update_available`
  warnings from the last explicit `check-remote` run.
- Local skill trust review in Skills inspect: digest/trust level, declared tool
  permissions, trust signals, and remote origin details. Audit emits
  high-signal `skill_trust` warnings deduped by content digest; the bundled
  toolkitbox skill is explicitly trusted, and the marketplace install picker
  notes the post-install local scan.
- Catalog search controls: `--page`, `--sort relevance|name|source`,
  `--kind mcp|skill`, and `--installable` on the CLI, plus `ctrl+s`, `ctrl+f`,
  and `ctrl+i` in the TUI catalog overlay with current-view status.
- Audit CI output: `--sarif` emits SARIF 2.1.0 for code scanning, and
  `--fail-on error|warning|info` sets an explicit failure threshold.
- Recorded Docker and GitHub catalog provider fixtures and tests, and a
  persistent disk cache for the Docker MCP Catalog artifact with stale fallback.
- GitHub MCP Registry results now follow the source `page` metadata so larger
  limits can span multiple result pages; recorded provider fixtures test the
  live `q` parameter and pagination.

### Fixed

- CLI dispatch now routes `skills import-remote`, `skills check-remote`, and
  `skills update-remote` before the global `--trust` flag handler, so their
  explicit `--trust` confirmation works from the command line.

### Internal

- Remote skill update tests cover check, diff, trust, apply, provenance refresh,
  local-edit protection, snapshot/undo history, and missing-server findings.
- Catalog hardening tests cover disk cache survival across memory resets,
  GitHub query and pagination behavior, filtering/sorting/view pagination, and
  invalid option validation.

## [0.8.2] - 2026-12-28

### Added

- Generated `changelog.html` page on the documentation site, plus a
  latest-release card on the homepage, generated from this changelog.

### Changed

- Release notes now use a consistent `Toolkitbox vX.Y.Z` title, include a
  `Full Changelog` compare link, and link to updating and release-verification
  docs. CI and release-tooling changes are grouped under `Internal`.
- Backfilled GitHub Release notes for earlier versions from `CHANGELOG.md` and
  removed the unused `.github/release.yml` auto-category configuration.

## [0.8.1] - 2026-12-28

### Internal

- Fixed the Windows CI version smoke check to invoke the built `toolkitbox`
  executable using its actual output path.
- Hardened the Windows Scoop release smoke step to resolve the installed shim
  explicitly, capture output, and enforce a timeout so a stuck command fails
  quickly with diagnostics instead of hanging the release workflow.

## [0.8.0] - 2026-12-28

### Added

- `toolkitbox agent prompt` and `toolkitbox agent setup [--agent name]`
  commands for agent onboarding. Setup installs the embedded first-party skill
  through the skill scanner with conflict preview, canonical snapshots,
  backups, client sync, and undo/restore history.
- Remote skill trust review before writing: SHA-256 digest, declared tool
  permissions, and local scans for prompt injection, dangerous commands,
  scripts/hooks, and network access. The TUI requires an explicit `y` after
  review; CLI imports require `--trust` (use `--dry-run` to inspect). Origin
  sidecars record trust level and signals.
- Docker MCP Catalog and GitHub MCP Registry catalog providers alongside the
  Official MCP Registry and skills.sh. Docker uses the public OCI catalog
  artifact (remote entries installable; local images require Docker MCP
  Toolkit); GitHub reads public github.com/mcp metadata and links to repos.
- Recent catalog searches (`toolkitbox catalog recent` and the TUI Recent tab)
  and richer offline browsing: `ctrl+o` toggles offline mode in the TUI, and an
  empty-query offline search browses cached items from recent searches.
- First-run polish: `doctor` reports bundled skill status and more actionable
  next steps; welcome and empty states surface agent setup and catalog
  providers.

### Fixed

- Legacy Zed `context_servers` command-map env values are preserved instead of
  being overwritten by the top-level env merge.

### Internal

- Release automation: release notes come from the matching CHANGELOG section,
  Homebrew and Scoop updates use per-repo deploy keys, and a post-release smoke
  job tests install.sh, Homebrew, Scoop, and manifest checksum validation.
- Sanitized adapter fixtures for JSONC comments and Windows paths, Goose YAML
  comments/mixed shapes, OpenCode V2 array/env configs, Zed mixed local/remote
  servers, and commented Codex TOML.

## [0.7.0] - 2026-12-28

### Added

- Capability summaries for MCP definitions in the TUI inspect overlay, Audit
  detail, `toolkitbox audit --json`, and human audit output. Summaries report
  local process, remote hosts, environment/header key names, path arguments,
  tool allow/deny scope, and review notes without exposing secret values.
- Incremental config parsing: unchanged files reuse their decoded snapshot by
  SHA-256 content digest; edits and malformed files update the cache, with
  hit/miss stats exposed for tests.
- Agent-first onboarding prompt for `skills/toolkitbox/SKILL.md` in README,
  Quickstart, the website, and `llms.txt`.

### Fixed

- Backups referenced by active undo/redo stacks are protected from retention
  pruning. Previously, more than ten edits to one config could let retention
  delete a backup still needed by an in-session undo.

### Internal

- Host service seams (`internal/system`) for filesystem, clock, HTTP, process
  execution, environment, and home resolution, with in-memory fakes and
  deterministic probe tests.
- Model-based safety tests driven by randomized sync, toggle, undo, and redo
  sequences, checking unknown-field preservation, backups, valid JSON, and
  exact byte restoration.

## [0.6.0] - 2026-12-27

### Added

- Release binaries, Linux packages, checksums, and install script now receive
  GitHub build provenance attestations; the nfpm download is verified against a
  pinned SHA-256 checksum before execution.
- `toolkitbox doctor` reports the detected install source and matching update
  command.

### Documentation

- Added release verification instructions to README and the docs security page,
  updating guidance in README/Quickstart/FAQ, and maintainer release setup notes
  in CONTRIBUTING. Refreshed ROADMAP.

### Internal

- Windows CI now runs the cross-platform config/settings/secrets/styles/audit
  packages plus scanner adapter, catalog, and managed-copy fallback tests.
- New adapter round-trip test toggles each adapter that has a disable
  convention off and on, preserving an unknown top-level config field and using
  a spaced Unicode home path.
- Parser and secret helper fuzz tests (`FuzzDecodeConfig`, `FuzzJSONHelpers`,
  `FuzzSecretsHelpers`) with a short fuzz smoke step in CI.
- CI dependency-license check via `go-licenses` with an explicit permissive
  allowlist.

## [0.5.0] - 2026-12-27

### Changed

- Relicensed toolkitbox from MIT to the Apache License, Version 2.0. Added the
  full Apache `LICENSE` and a `NOTICE` file, and updated README and site
  license badges, documentation footers, `llms.txt`, CONTRIBUTING, the pull
  request template, the demo fixture, and package metadata (nfpm, Homebrew,
  Scoop). Releases published through `v0.4.0` remain under MIT; `v0.5.0` and
  later releases are Apache-2.0.

## [0.4.0] - 2026-12-27

### Added

- Windows-safe canonical skill sync: when creating a symlink fails (common on
  Windows without Developer Mode), sync writes a managed directory copy,
  records it in `~/.toolkitbox/skill-copies.json`, updates it when the
  canonical skill changes, prunes stale managed copies, and keeps snapshots and
  undo working. Dry runs report `recopy`, `copy`, and `unlink` actions.
- `toolkitbox support-bundle [--out PATH]` writes a redacted JSON diagnostic
  report (mode 0600) with tool/server counts, server metadata with env and
  header values omitted (keys only), masked command args and URLs, scan errors,
  audit findings, and companion CLI names. It performs no network requests or
  health probes.
- Catalog search now queries providers concurrently with per-provider timeouts
  and adds `--offline` mode, which returns cached results only and reports a
  per-source error when no cache exists.

### Documentation

- Refreshed `ROADMAP.md` and docs pages for catalog offline mode, Windows
  managed-copy skill sync, and support bundles.

### Internal

- Expanded adapter tests: every supported adapter is checked with a spaced and
  Unicode home path while preserving an unknown top-level config field through
  canonical sync and undo.

## [0.3.1] - 2026-12-27

### Added

- Website documentation pages on the same domain and shared stylesheet:
  searchable docs hub (`guides.html`), quickstart, safety and privacy model,
  catalog and gateway recipes, FAQ, rewritten privacy policy, and `llms.txt`
  for coding agents.
- Homepage "How it works" section, copyable quick install and demo commands,
  FAQ with structured data, honest scope note, and SoftwareApplication JSON-LD.

### Changed

- Mobile website navigation is a single-row header with a Menu toggle instead
  of wrapping links; hero copy, spacing, CTAs, and terminal preview scrolling
  are tuned for small screens; no horizontal overflow at 390px.
- Footer, docs pages, and privacy policy share one stylesheet and consistent
  navigation. The site still sets no cookies or local storage; its menu, tabs,
  demo theme, copy buttons, and docs filter keep state only in the page view.
- Discovery in the TUI: sidebar hints surface `K` catalog on Tools and Skills,
  empty states point to catalog search, and the palette gains an External
  directories command for Agensi, Glama, mcp.so, PulseMCP, MCP Market,
  ClawHub, Docker MCP Catalog, and GitHub MCP Registry links.
- Updated `skills/toolkitbox/SKILL.md` with catalog search, gateway endpoint
  awareness, and companion CLI notes.
- No product code was added for Agensi beyond the existing link and optional
  remote preset. Payments, OAuth, balances, and Agensi tool execution remain
  out of scope.

## [0.3.0] - 2026-12-27

### Added

- Unified catalog search: TUI `K` and
  `toolkitbox catalog search [query] [--source all|mcp-registry|skills.sh|links] [--json] [--refresh]`
  plus `toolkitbox catalog sources`. Searches the Official MCP Registry and
  skills.sh behind a provider interface, with per-source errors, source
  attribution, a 15-minute on-disk TTL cache (`~/.toolkitbox/catalog-cache.json`),
  cached fallback when a provider fails, and explicit refresh.
- Catalog results are actionable: MCP results open the prefilled server editor
  for canonical review; skill results open the existing install picker and
  audit flow. External directories (Agensi, Glama, mcp.so, PulseMCP, MCP
  Market, ClawHub, Docker MCP Catalog, GitHub MCP Registry) are selectable
  browser links, never scraped.
- Agensi remote preset (`https://mcp.agensi.io/mcp/auth`) with OAuth-only and
  one-active-agent-per-account guidance.
- Gateway endpoint audit detection: a remote URL reused by multiple tools on
  loopback or with gateway-like hosts/names/paths emits an info finding
  `gateway_endpoint` and a `gateway_endpoints` summary count. Toolkitbox
  manages client configs only.
- `doctor` reports installed companion CLIs (`mcporter`, `mcpm`, `mcpjungle`,
  `docker`) without invoking them.
- Added `docs/catalog-integrations.md` with catalog source policy, Agensi
  recipe, gateway recipes, and companion handoff examples.

## [0.2.5] - 2026-12-27

### Fixed

- Skill and agent inspect overlays now render the full `SKILL.md` body instead
  of silently cutting the markdown preview to 30 lines; preview caching keys
  include the line limit.
- Non-secret env values are no longer truncated at 60 characters in details;
  long values wrap and the inspect overlay scrolls.
- Claude plugin inventory windows around the selected plugin with above and
  below indicators instead of clipping silently.


## [0.2.4] - 2026-12-27

### Fixed

- Tool inspect now shows every server instead of stopping at 8 with
  `… +20 more`; the overlay size is tracked for keyboard and wheel scrolling,
  and long lists scroll through to the final entry.
- Side-panel details reserve a row for the `… +N more (i or click)` hint so
  overflow is visible instead of silently trimmed.
- Clicking the details pane opens the full inspect overlay (`i` also works).
- Keyboard scrolling (`↑↓ j/k pgup/pgdn g/G`) works in inspect and help
  overlays without dismissing them; scroll position is shown in the hint.
- Mouse wheel is gated by the whole overlay stack (settings/AI/plugins no
  longer leak scrolling to the list) and scrolls the AI overlay, marketplace,
  remote skills, and plugin pickers.
- Command palette and marketplace list window around the selected row instead
  of hiding entries behind a dead `+N more` line.

### Changed

- Settings discoverability: `, settings` appears in every footer layout, the
  help registry, the welcome card, and `--help`; `!` AI explainer, `T` remote
  skill import, and `O` plugin inventory are listed in help too.
- Upgraded indirect dependencies to current releases
  (`bitset v1.30.3`, `regexp2/v2 v2.18.0`, `terminfo v1.3.2`); all direct
  Charm v2 modules were already at the latest releases.

## [0.2.3] - 2026-12-27

### Added

- Settings overlay (`,`): live theme picker (storm, catppuccin-mocha,
  tokyonight, nord), appearance auto/dark/light, optional AI provider, probe
  workers, and backup retention, persisted to `~/.toolkitbox/config.json`
  (0600).
- Transparent modal dialogs: removed the solid dialog surface so dark and
  light terminals have one uniform background with no mismatched boxes behind
  text or dialogs.
- Optional AI audit explainer (`!` in the TUI, `toolkitbox explain [question]
  [--json]`) with local Ollama, OpenAI, OpenRouter, and custom
  OpenAI-compatible providers. Sends only redacted audit metadata, never
  secret values, keeps keys in environment variables, rejects plaintext
  remote endpoints, and never edits configs.
- Light and dark VHS demo recordings (`assets/demo.gif`,
  `assets/demo-light.gif`) and `docs/ai-assistant.md` design notes covering
  the optional AI explainer and privacy model.

### Documentation

- Added a real terminal demo recording (`assets/demo.gif`) generated with VHS
  from `toolkitbox --demo`, with the reproducible tape at `docs/demo.tape`.
- Refreshed the GitHub Pages site for v0.2.2 with the animated demo, install
  tabs, feature sections, 26 supported agents, documentation and community
  links, sponsor section, and current release assets.
- Added a privacy policy covering the static GitHub Pages site and the
  local-first application, plus a custom 404 page, favicon, `robots.txt`,
  `sitemap.xml`, canonical URLs, and social metadata.

## [0.2.2] - 2026-12-26

### Added

- GitHub Sponsors metadata (`.github/FUNDING.yml`), README support section,
  and sponsor link on the docs site.
- `toolkitbox --demo` sandbox with sample configs and welcome onboarding when
  no agent configs are detected; actionable empty states and a `doctor` next
  step recommendation.
- Trust-on-first-use for health probes: exact target confirmation, changed
  target warnings, persisted probe consent, and `probe_changed` /
  `probe_untrusted` audit findings.
- TUI remote skill import (`T`) with local/remote capability badges, remote
  skill collision audit findings, and a read-only Claude plugin inventory (`O`).
- Shell completions via `toolkitbox --completions bash|zsh|fish`.
- Adapter canonical round-trip matrix test across all 26 tools.
- Cross-platform CI matrix (Ubuntu, macOS, Windows), latest Go 1.26.12 patch, govulncheck workflow,
  OpenSSF Scorecard workflow, CodeQL default setup, release-note categories,
  and automated Homebrew/Scoop updates when `PACKAGING_TOKEN` is configured.

## [0.2.1] - 2026-12-26

### Added

- Homebrew tap, Scoop bucket, and Linux `.deb`/`.rpm` package builds.
- Checksum-verifying install script in release assets.
- Production repository files: license metadata, security policy,
  contributing guide, code of conduct, changelog, issue and PR templates,
  Dependabot configuration, GitHub Pages site.
- New preview image generated from the current TUI with padded selected rows.

### Fixed

- Selected-row highlights now include one-cell horizontal padding.
- Preview SVG reset handling and cache-busting asset names for README and Pages.
- CI uses golangci-lint-action v9 and current checkout/setup-go actions.
- Modern MCP discover detection requires a modern marker before falling back
  to legacy initialize, avoiding slow false-modern detection.

### Changed

- Shared `.agents/skills` preference during canonical skill sync.
- Explicit `toolkitbox skills import-remote <server> <skill>` flow with
  provenance metadata and overwrite protection.
- OpenClaw JSON5 scanning for comments, single quotes, unquoted keys, and
  trailing commas, with write refusal when normalization was required.
- Asynchronous skills.sh audit fetch in the install picker.

## [0.2.0] - 2026-12-26

### Added

- TUI for managing MCP servers, skills, and agents across 26 coding tools:
  Claude Code, OpenCode, Cursor, Gemini CLI, Codex, Cline, Windsurf, Qwen
  Code, Continue.dev, Amazon Q, Goose, Trae, Zed, Crush, Kilo Code, Roo Code,
  Copilot CLI, Antigravity, Kiro, Junie, Warp, OpenHands, Amp, Hermes Agent,
  Mistral Vibe, and OpenClaw.
- MCP 2026-07-28 stateless health probe using `server/discover` and `_meta`
  metadata, with automatic fallback to the legacy `initialize` handshake.
- Capability, extension, instruction, and Skills-over-MCP (`skills/list`)
  discovery surfaced read-only in MCP inspect.
- Canonical sync with profiles, per-tool allow/deny filters, project scope,
  transactional multi-tool writes, preview/diff, and one-step undo/redo.
- Shared canonical skills sync with snapshots, backups, conflict detection,
  and lockfile provenance.
- Read-only audit with drift, secret, health, tool budget, duplicate and
  invalid skill/agent findings, plus `doctor`, `check`, and baseline
  regression tracking.
- Claude Code plugin inventory and `plugin_shadow` conflict audit findings.
- skills.sh marketplace with optional v1 token flow, curated/audit display,
  and install/remove/update operations with rollback.
- Official MCP Registry search and canonical install, pinned server presets,
  server editor, JSON import, and `--find-tool`.
- Public release assets for macOS, Linux, and Windows on arm64 and amd64 with `checksums.txt` and a checksum-verifying `scripts/install.sh`.
- Apache-2.0 License, security policy, contributing guide, code of conduct, issue
  templates, changelog, and GitHub Pages documentation site.

### Fixed

- Dialog spacing, panel header rhythm, and exact-height geometry across all
  tabs and overlay sizes.
- Empty-state overflow, sidebar hint truncation, and bounded sync previews
  on short terminals.
- Plaintext credential masking in JSON exports and secret remediation
  previews.
- Comment-preserving writes and refusal behavior for comment-bearing or
  JSON5-normalized configs.

[Unreleased]: https://github.com/ar4eve/toolkitbox/compare/v0.10.1...HEAD
[0.10.1]: https://github.com/ar4eve/toolkitbox/releases/tag/v0.10.1
[0.10.0]: https://github.com/ar4eve/toolkitbox/releases/tag/v0.10.0
[0.9.1]: https://github.com/ar4eve/toolkitbox/releases/tag/v0.9.1
[0.9.0]: https://github.com/ar4eve/toolkitbox/releases/tag/v0.9.0
[0.8.2]: https://github.com/ar4eve/toolkitbox/releases/tag/v0.8.2
[0.8.1]: https://github.com/ar4eve/toolkitbox/releases/tag/v0.8.1
[0.8.0]: https://github.com/ar4eve/toolkitbox/releases/tag/v0.8.0
[0.7.0]: https://github.com/ar4eve/toolkitbox/releases/tag/v0.7.0
[0.6.0]: https://github.com/ar4eve/toolkitbox/releases/tag/v0.6.0
[0.5.0]: https://github.com/ar4eve/toolkitbox/releases/tag/v0.5.0
[0.4.0]: https://github.com/ar4eve/toolkitbox/releases/tag/v0.4.0
[0.3.1]: https://github.com/ar4eve/toolkitbox/releases/tag/v0.3.1
[0.3.0]: https://github.com/ar4eve/toolkitbox/releases/tag/v0.3.0
[0.2.5]: https://github.com/ar4eve/toolkitbox/releases/tag/v0.2.5
[0.2.4]: https://github.com/ar4eve/toolkitbox/releases/tag/v0.2.4
[0.2.3]: https://github.com/ar4eve/toolkitbox/releases/tag/v0.2.3
[0.2.2]: https://github.com/ar4eve/toolkitbox/releases/tag/v0.2.2
[0.2.1]: https://github.com/ar4eve/toolkitbox/releases/tag/v0.2.1
[0.2.0]: https://github.com/ar4eve/toolkitbox/releases/tag/v0.2.0
