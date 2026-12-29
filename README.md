# Toolkitbox

**One safe place to manage your AI coding tools.**

[![CI](https://github.com/ar4eve/toolkitbox/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/ar4eve/toolkitbox/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/ar4eve/toolkitbox?sort=semver&display_name=tag)](https://github.com/ar4eve/toolkitbox/releases)
[![Release downloads](https://img.shields.io/github/downloads/ar4eve/toolkitbox/total?label=release%20downloads&color=0F766E)](https://github.com/ar4eve/toolkitbox/releases)
[![License: Apache 2.0](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](LICENSE)
[![Go version](https://img.shields.io/github/go-mod/go-version/ar4eve/toolkitbox)](go.mod)
[![Docs](https://img.shields.io/badge/docs-GitHub%20Pages-0f766e)](https://ar4eve.github.io/toolkitbox/)
[![Sponsor](https://img.shields.io/badge/sponsor-GitHub-ea4aaa?logo=githubsponsors)](https://github.com/sponsors/ar4eve)

![Toolkitbox terminal demo](assets/demo.gif)

*Real terminal demo recorded with VHS. Try it yourself with `toolkitbox --demo`. Light theme recording: [assets/demo-light.gif](assets/demo-light.gif).*

Static preview: [assets/toolkitbox-preview-v2.svg](assets/toolkitbox-preview-v2.svg).

Toolkitbox is a free, open-source app for people who use several AI coding
assistants. It reads the settings each tool already uses, shows what is set up
in one clear view, points out what is broken or out of sync, and helps you fix
it safely. Every change is backed up and reversible.

It covers MCP connections, skills, custom agents, and audit findings across 26
AI coding tools, with a keyboard-driven terminal interface and CLI commands for
power users. It is local-first: no account, no telemetry, no background
service, and no proxy. Your AI tools keep doing the work; Toolkitbox looks
after their settings.

New here? Start with the [Quickstart](https://ar4eve.github.io/toolkitbox/quickstart.html) or run the guided demo with `toolkitbox --demo`.

## Use with your coding agent

Toolkitbox ships a first-party agent skill with read-only checks, safe mutation
patterns, and rules that keep secret values out of logs. Print the prompt with
`toolkitbox agent prompt`, or install the skill directly with
`toolkitbox agent setup --agent claude` (use `--dry-run` to preview conflicts,
`--force` to back up and replace existing paths). Paste this into Claude Code,
Codex, Cursor, or another coding agent:

```text
Set up Toolkitbox from https://github.com/ar4eve/toolkitbox and read its skill at
https://raw.githubusercontent.com/ar4eve/toolkitbox/main/skills/toolkitbox/SKILL.md
before making any changes.
```

The skill tells agents to start with `toolkitbox --json` or `toolkitbox audit
--json`, prefer `--dry-run`, ask before health probes, and never hand-edit
client configs when canonical sync can do it safely.

## Highlights

- **Try it safely**: `toolkitbox --demo` opens the full TUI against disposable
  sample configs without touching your real home directory.
- **Dark, light, and auto themes**: press `,` for Settings to switch Storm,
  Catppuccin Mocha, TokyoNight, or Nord, pin Dark/Light, or follow the
  terminal background. All chrome and dialogs are transparent, so both dark
  and light terminals keep one uniform background with no mismatched boxes.
- **26 coding agents and CLIs** detected from config files and installed
  binaries, including Claude Code, Codex, Cursor, Gemini CLI, OpenCode,
  Antigravity, Kiro, Junie, Amp, Warp, OpenHands, Hermes Agent, Vibe, and
  OpenClaw.
- **MCP servers**: view, inspect, toggle, add, edit, import, and remove across
  global and project scopes; health-check servers with the MCP 2026-07-28
  stateless probe and automatic legacy fallback.
- **Canonical sync**: define a server once, preview every target, and push it
  in one undoable batch using each client's real config shape.
- **Skills and agents**: discover local skills and agents, browse skills.sh
  with security audit status, install/remove/update through the skills CLI,
  and link shared canonical skills into client directories.
- **Skills over MCP with trust review**: see remote skills advertised by MCP
  servers during a health check, read-only and origin-scoped. Pressing `T` and
  selecting a skill fetches it for review first: SHA-256 digest, tool
  permissions, and local scans for prompt injection, dangerous commands,
  scripts/hooks, and network access. Nothing is written until you explicitly
  trust it; CLI imports require `--trust`, and origin sidecars record the
  trust level and signals.
- **Catalog search**: press `K` or run `toolkitbox catalog search` to search
  the Official MCP Registry, Docker MCP Catalog, GitHub MCP Registry, and
  skills.sh concurrently behind one provider layer with per-provider timeouts,
  attribution, TTL caching, a recent-searches tab (`catalog recent`), and a
  richer `--offline` cached mode (`ctrl+o` in the TUI) that can browse cached
  items from previous searches. CLI controls include `--page`, `--sort
  relevance|name|source`, `--kind mcp|skill`, and `--installable`; the TUI uses
  `ctrl+s`, `ctrl+f`, and `ctrl+i`. Docker Catalog artifacts are cached on disk
  with a stale fallback, and GitHub MCP results follow source page metadata. Remote Docker entries can be installed;
  Docker local images require Docker MCP Toolkit and GitHub registry results
  link to their repositories. Browser-only links cover directories without
  open APIs (Agensi, Glama, mcp.so, PulseMCP, MCP Market, ClawHub).
- **Agent setup command**: `toolkitbox agent prompt` prints the first-party
  setup prompt, and `toolkitbox agent setup --agent claude` (or another tool)
  installs the bundled skill into canonical skills, previews and resolves
  conflicts, syncs it with backups, and records undoable history.
- **Gateway and companion aware**: detects shared gateway endpoints in audit
  (`gateway_endpoint` info finding), ships a remote Agensi preset with OAuth
  and single-agent guidance, and reports installed companion CLIs
  (`mcporter`, `mcpm`, `mcpjungle`, `docker`) in `doctor` without invoking
  them.
- **Optional AI explainer**: press `!` or run `toolkitbox explain` to ask a
  local Ollama model or an OpenAI-compatible endpoint to explain audit findings.
  It sends only a redacted audit report on demand, never env/header values,
  and keeps API keys in environment variables. See
  [docs/ai-assistant.md](docs/ai-assistant.md).
- **Windows-safe skill sync**: canonical skill sync uses symlinks where
  allowed and automatically falls back to managed directory copies when
  symlink creation is denied (common on Windows). Copies are tracked in
  `~/.toolkitbox/skill-copies.json`, refreshed when the canonical skill changes,
  and pruned safely.
- **Release verification**: binaries and Linux packages carry GitHub build
  provenance attestations, and the Release workflow verifies the nfpm tarball
  checksum before use. See [Verifying releases](#verifying-releases).
- **Redacted support bundle**: `toolkitbox support-bundle [--out PATH]` writes a
  local 0600 JSON report with tool/server counts, redacted server metadata
  (env/header keys only), errors, and audit findings. Secret values are masked
  and no network or health probes run.
- **Capability cards**: every MCP definition gets a plain-language capability
  summary in inspect and audit JSON: local process (unsandboxed), remote host,
  environment/header key names, referenced paths, tool allow/deny scope, and
  review notes for plaintext credentials, plain HTTP, unpinned packages, or
  broad tool exposure. Secret values never enter the summary.
- **Audit and safety**: drift, plaintext secret references, OAuth-required
  servers, tool-budget and context-budget warnings, plugin conflicts, remote
  skill collisions, skill and agent validation, backups, snapshots, and
  persistent history. Health probes show the exact command or URL and use
  trust-on-first-use with changed-target warnings.
- **Incremental scanning**: unchanged config files reuse their parsed result by
  content digest; changed files reparse immediately. Undo/redo backups are
  protected from retention pruning so older in-session steps stay reversible.

## Install

### One-line installer (macOS and Linux)

Detects your OS and architecture, downloads the matching release binary,
verifies `checksums.txt`, and installs to `~/.local/bin`:

```bash
curl -fsSL https://github.com/ar4eve/toolkitbox/releases/latest/download/install.sh | sh
```

Choose a version or install directory:

```bash
curl -fsSL https://github.com/ar4eve/toolkitbox/releases/latest/download/install.sh | sh -s -- --version v0.10.1 --dir /usr/local/bin
```

### npm

```bash
npm install -g toolkitbox
# or run without installing
npx toolkitbox
```

The npm launcher installs the matching platform package for macOS, Linux, or Windows.

### Prebuilt binaries

Every release publishes macOS, Linux, and Windows builds for arm64 and amd64,
plus `checksums.txt` and `toolkitbox.spdx.json`.

| Platform | Asset |
|----------|-------|
| macOS Apple Silicon | `toolkitbox-darwin-arm64` |
| macOS Intel | `toolkitbox-darwin-amd64` |
| Linux arm64 | `toolkitbox-linux-arm64` |
| Linux amd64 | `toolkitbox-linux-amd64` |
| Windows arm64 | `toolkitbox-windows-arm64.exe` |
| Windows amd64 | `toolkitbox-windows-amd64.exe` |

macOS or Linux manual download:

```bash
# Change the asset name for your platform
curl -fL https://github.com/ar4eve/toolkitbox/releases/latest/download/toolkitbox-darwin-arm64 -o toolkitbox
curl -fL https://github.com/ar4eve/toolkitbox/releases/latest/download/checksums.txt -o checksums.txt
shasum -a 256 toolkitbox
chmod +x toolkitbox
sudo mv toolkitbox /usr/local/bin/   # or move into ~/.local/bin
```

Windows PowerShell:

```powershell
Invoke-WebRequest https://github.com/ar4eve/toolkitbox/releases/latest/download/toolkitbox-windows-amd64.exe -OutFile toolkitbox.exe
Invoke-WebRequest https://github.com/ar4eve/toolkitbox/releases/latest/download/checksums.txt -OutFile checksums.txt
Get-FileHash toolkitbox.exe -Algorithm SHA256
.\toolkitbox.exe --version
```

The installer is also available at
[`scripts/install.sh`](scripts/install.sh).

### Homebrew (macOS and Linux)

```bash
brew install ar4eve/toolkitbox/toolkitbox
```

### Scoop (Windows)

```powershell
scoop bucket add toolkitbox https://github.com/ar4eve/scoop-toolkitbox
scoop install toolkitbox
```

### Linux packages (.deb and .rpm)

Debian/Ubuntu (amd64; use `arm64` on arm64 systems):

```bash
curl -fLO https://github.com/ar4eve/toolkitbox/releases/download/v0.10.1/toolkitbox_0.10.0_amd64.deb
sudo dpkg -i toolkitbox_0.10.0_amd64.deb
```

Fedora/RHEL (x86_64; use `aarch64` on arm64 systems):

```bash
curl -fLO https://github.com/ar4eve/toolkitbox/releases/download/v0.10.1/toolkitbox-0.10.0-1.x86_64.rpm
sudo rpm -i toolkitbox-0.10.0-1.x86_64.rpm
```

### Go install

Requires Go 1.26.12 or newer (latest 1.26 patch):

```bash
go install github.com/ar4eve/toolkitbox@latest
```

Package docs: [pkg.go.dev/github.com/ar4eve/toolkitbox](https://pkg.go.dev/github.com/ar4eve/toolkitbox).

### Nix flake

```bash
nix profile install github:ar4eve/toolkitbox
nix run github:ar4eve/toolkitbox -- --demo
```

### From source

```bash
git clone https://github.com/ar4eve/toolkitbox.git
cd toolkitbox
go mod download
make build
./toolkitbox
```

### Requirements

- A real TTY for the interactive TUI. Piped or CI usage should use the CLI
  flags such as `toolkitbox audit --json`.
- Go 1.26.12+ only when installing with `go install` or building from source.
- Homebrew, Scoop, and Linux `.deb`/`.rpm` packages are covered above.
  Prebuilt binaries cover macOS, Linux, and Windows directly.

## Quick start

```bash
toolkitbox                      # open the TUI
toolkitbox audit                # read-only findings report
toolkitbox audit --health       # probe configured servers + tool budgets
toolkitbox doctor               # effective settings, scope, config resolution
toolkitbox --json               # full snapshot (masks secrets by default)
toolkitbox --sync-canonical --dry-run
toolkitbox --sync-skills --dry-run
toolkitbox --demo               # explore with temporary sample configs
toolkitbox support-bundle       # redacted diagnostic JSON for bug reports
toolkitbox agent prompt         # print the first-party agent setup prompt
toolkitbox agent setup --agent claude --dry-run  # preview skill install/conflicts
toolkitbox agent setup --agent claude            # install bundled skill with backups/undo
toolkitbox catalog search fs --source docker-mcp --json
toolkitbox catalog search filesystem --source github-mcp --json
toolkitbox catalog search fs --offline  # cached results only (empty query browses recent cache)
toolkitbox catalog search fs --sort name --kind mcp --installable --page 2
toolkitbox catalog recent --json        # recent cached queries
toolkitbox skills check-remote          # check imported remote skills against their servers
toolkitbox skills update-remote deploy --dry-run  # review diff and trust report
toolkitbox skills update-remote deploy --trust    # snapshot, update, refresh provenance
toolkitbox --completions zsh    # bash | zsh | fish
```

On a machine with no agent configs yet, the TUI opens a welcome card with the
demo, doctor, add, import, and marketplace next steps.

Inside the TUI press `?` for help, `6` for the Audit tab, `S` for canonical
sync preview, `B` for the skills.sh marketplace, and `q` to quit.

## Updating

Toolkitbox has no built-in self-updater or background update check. Update it with the same source you installed from, then confirm with `toolkitbox --version`. Run `toolkitbox doctor` to see the detected install source and the matching update command.

| Installed with | Update command |
|---|---|
| Homebrew | `brew update && brew upgrade ar4eve/toolkitbox/toolkitbox` |
| Scoop | `scoop update` then `scoop update toolkitbox` |
| Install script | Re-run the latest install script |
| Go install | `go install github.com/ar4eve/toolkitbox@latest` |
| npm | `npm install -g toolkitbox` |
| Nix flake | `nix profile install github:ar4eve/toolkitbox` |
| Direct binary | Download the latest binary and `checksums.txt` from Releases, verify, and replace `toolkitbox` |
| Linux `.deb` / `.rpm` | Download the new package and reinstall (`sudo dpkg -i ...` or `sudo rpm -U ...`) |

There is no apt or dnf repository, so `apt upgrade` and `dnf upgrade` will not update toolkitbox automatically. The install script replaces the binary in place after checksum verification; there is no automatic rollback to the previous binary.

```bash
# macOS / Linux install script (checksum-verified replacement)
curl -fsSL https://github.com/ar4eve/toolkitbox/releases/latest/download/install.sh | sh

# Pin a specific release
curl -fsSL https://github.com/ar4eve/toolkitbox/releases/latest/download/install.sh \
  | sh -s -- --version v0.10.1

# Go install (Go 1.26.12+)
go install github.com/ar4eve/toolkitbox@latest

toolkitbox --version
```

Homebrew and Scoop upgrades become available after the tap and bucket manifests are updated for a release. Users who installed from source can run `git pull --ff-only && make build`.

### Verifying releases

Release binaries, Linux packages, and the SPDX 2.3 JSON SBOM (`toolkitbox.spdx.json`) include GitHub build provenance attestations. After downloading an asset, the SBOM, and `checksums.txt`, verify both:

```bash
sha256sum -c checksums.txt --ignore-missing
gh attestation verify toolkitbox-darwin-arm64 --repo ar4eve/toolkitbox
```

The release workflow generates the SBOM with pinned Syft, validates its SPDX metadata, checksums it, and attaches it to the release. Inspect it with `python3 -c 'import json; d=json.load(open("toolkitbox.spdx.json")); print(d["spdxVersion"], len(d["packages"]), "packages")'`.

Attestations are created by the tag-triggered Release workflow with short-lived GitHub OIDC credentials. If `gh` reports that attestations are unavailable, fall back to the checksum file and report the release tag in an issue.

## Supported agents

| Kind | Agents |
|------|--------|
| Terminal and CLI agents | Claude Code, Codex, Gemini CLI, OpenCode, Qwen Code, Goose, Crush, Copilot CLI, Amazon Q, Warp, OpenHands, Hermes Agent, Mistral Vibe, OpenClaw |
| Editor and IDE agents | Cursor, Windsurf, Cline, Continue.dev, Trae, Zed, Kilo Code, Roo Code, Antigravity, Kiro, Junie, Amp |

Format notes:

- Claude Code reads user/local/project scopes from `~/.claude.json` and
  `.mcp.json`.
- OpenCode supports both V1 flat `mcp` and V2 nested `mcp.servers` layouts.
- Amp settings use `amp.mcpServers`; Hermes stores servers under
  `mcp_servers` in `~/.hermes/config.yaml`.
- Mistral Vibe uses `[[mcp_servers]]` array-of-tables in TOML; OpenClaw uses
  `mcp.servers` under its JSON5 config.
- The rest use `mcpServers` JSON or their documented YAML/TOML layout.
- Skills and agents are discovered from native dirs plus shared
  `~/.agents/skills` / `.agents/skills` conventions where supported.

## Documentation

- [Roadmap](ROADMAP.md)
- [Changelog](CHANGELOG.md) · [site changelog](https://ar4eve.github.io/toolkitbox/changelog.html)
- [Contributing guide](CONTRIBUTING.md)
- [Security policy](SECURITY.md)
- [Code of Conduct](CODE_OF_CONDUCT.md)
- [Agent contract skill](skills/toolkitbox/SKILL.md)
- [GitHub Pages documentation](https://ar4eve.github.io/toolkitbox/)
- [Privacy policy](docs/privacy.html)
- [Demo recording script](docs/demo.tape)
- [Docs hub](https://ar4eve.github.io/toolkitbox/guides.html) on the project site
- [Quickstart](https://ar4eve.github.io/toolkitbox/quickstart.html)
- [Safety and privacy model](https://ar4eve.github.io/toolkitbox/security.html)
- [Catalog, Agensi, gateway, and companion recipes](https://ar4eve.github.io/toolkitbox/catalog.html)
- [FAQ](https://ar4eve.github.io/toolkitbox/faq.html)
- [Catalog search, Agensi, gateways, and companion tools](docs/catalog-integrations.md)

## Contents

- [Usage](#usage)
- [Audit (piped / CI)](#audit-piped--ci)
- [Shared canonical skills](#shared-canonical-skills)
- [Profiles and tool filters](#profiles-and-tool-filters)
- [Keyboard shortcuts](#keyboard-shortcuts)
- [Features](#features)
- [Health checks](#health-checks)
- [Protocol and discovery support](#protocol-and-discovery-support)
- [Safety model](#safety-model)
- [Building from source](#building-from-source)
- [Troubleshooting](#troubleshooting)
- [Tech stack](#tech-stack-charm-v2-generation)
- [Support](#support)
- [Contributing](#contributing)
- [License](#license)

## Usage

```bash
# Run with Go
go run main.go

# Or use the pre-built binary
./toolkitbox
```

### Audit (piped / CI)

One read-only command that scans every tool and reports what is wrong:

```bash
toolkitbox audit                 # human-readable summary
toolkitbox audit --json          # machine-readable report (schema_version: 1)
toolkitbox audit --health        # probe servers + report tool budget (runs commands / HTTP)
toolkitbox audit --strict        # exit 1 when non-info findings exist (CI)
toolkitbox audit --fail-on warning  # explicit threshold: error | warning | info
toolkitbox audit --sarif         # SARIF 2.1.0 output for code scanning
```

Findings are `scan_error` (unreadable config), `drift` (a server defined
differently across tools), `secret` (a plaintext credential in `env`,
`headers`, `args`, or a URL query, reported by key name only), `health`
(failed probe), `auth_required` (server needs an OAuth browser sign-in that
toolkitbox cannot perform, reported as informational rather than a failure),
`tool_budget` (an agent loading more than 15 tool definitions, only with
`--health`), `skill_duplicate`/`agent_duplicate` (the same name at multiple
paths), `skill_invalid`/`agent_invalid` (missing or malformed YAML
frontmatter), `skill_trust` (high-signal local content trust warnings deduped
by digest), `skill_origin_changed`/`skill_origin_missing` for imported remote
skills, and `skill_update_available` from the last explicit
`skills check-remote` result. `canonical.json` is scanned for literal secrets too, since a
credential there would sync to every client. Secret values are never printed;
environment variable references like `${GITHUB_TOKEN}` (including
`Bearer ${GITHUB_TOKEN}`) are the correct pattern and are not flagged.
`--strict` ignores info-level findings such as `auth_required`; `--fail-on
error|warning|info` sets an explicit CI threshold. `audit --sarif` emits SARIF
2.1.0 for code scanning (pair it with a separate `--fail-on` invocation if you
also want the job to fail):

```bash
toolkitbox audit --sarif > toolkitbox.sarif
toolkitbox audit --fail-on warning
```

The tool-budget finding names the worst-offending servers. Fewer tools in
context means better tool selection and more room for actual work; use the
existing MCP toggles to trim the ones you do not need everywhere.

Health probing is opt-in because it executes the commands stored in your MCP
configs. Without `--health`, audit never runs configured commands or makes
network requests.

`--health` also records a small last-known-good baseline in
`~/.toolkitbox/health-baseline.json`. On later runs it reports
`health_regression` warnings when a server exposes fewer tools than before, or
fails two checks in a row after previously being healthy. The first run only
seeds the baseline. OAuth-required servers are excluded from this comparison.

`--json` on its own still dumps the full snapshot; `audit --json` emits the
curated findings report instead. In the full snapshot, detected plaintext
credentials in `env` and `headers` are masked by default. Pass `--show-secrets`
to include raw values; only do this when you control where the output goes.

### Budget, trust, diagnosis, history, stacks, and registry

- **Context budget**: health probes store serialized tool-definition bytes, estimated
  upfront tokens (~4 bytes/token), and latency. `audit --health` adds
  `context_budget` findings when an agent is estimated over ~40k tokens
  (`DefaultTokenBudget`) and includes `~Nk upfront tokens` in `tool_budget`.
  TUI inspect shows `N definitions · ~tokens · ms`. Trim with the existing `f`
  per-server filter picker.
- **Tool trust**: the baseline stores per-tool definition fingerprints and an
  approved set. `audit --health` reports `tool_changed` when tools are added,
  removed, or changed since approval; `toolkitbox trust approve <server>`
  accepts the current set, `trust status` shows pending changes.
- **Local risks and collisions**: audit reports unpinned npx packages, `@latest`,
  `curl | sh` patterns, plain HTTP remotes, and duplicate tool names across
  probed servers for the same client.
- **Doctor**: `toolkitbox doctor --tool <name>` checks config resolution and parse
  errors, disabled servers, unset `${VAR}` references, missing commands, HTTP
  remotes, and cached health, with concrete fixes (`--json` supported).
- **Persistent history**: every scanner mutation is appended to
  `~/.toolkitbox/history.jsonl`. `toolkitbox history [--json]`,
  `toolkitbox history show <id>`, and `toolkitbox restore <id>` roll back MCP
  sync batches, canonical edits, profile changes, skill links/snapshots, and
  agent toggles. Restore refuses files changed since the action unless `--force`.
- **Stacks**: profiles can also carry `skills` and `agents`
  (`--profile-set work --servers ... --profile-skills alpha --profile-agents reviewer`).
  `toolkitbox --stack-apply work --dry-run` previews MCP canonical sync + skill
  links + enabling listed agents as one command, then apply without `--dry-run`.
- **Registry presets**: `toolkitbox --registry-search query [--json]` searches the
  official MCP Registry (`registry.modelcontextprotocol.io`). `--registry-install name`
  converts a pinned npm/PyPI package or remote URL into canonical.json only,
  with required env vars as `${VAR}`; no client config is written until the
  normal sync preview/apply.
- **Skill provenance**: successful `--sync-skills` writes
  `~/.toolkitbox/skills-lock.json` with content hashes; `toolkitbox skills outdated`
  or `--skills-outdated` reports changed/new/missing canonical skills.
- **Agent contract**: `skills/toolkitbox/SKILL.md` documents read-only JSON
  commands, exit codes, preview-first mutations, and rules for coding agents.

### Shared canonical skills

Keep one writable copy of each skill in `~/.toolkitbox/skills/<name>/SKILL.md`
(or `<repo>/.toolkitbox/skills/` for project scope) and link it into installed
clients' skill directories:

```bash
toolkitbox --sync-skills --dry-run          # preview links into installed clients
toolkitbox --sync-skills                    # create symlinks; snapshot skill roots first
toolkitbox --sync-skills --tools claude,cursor --dry-run
toolkitbox --sync-skills --project --dry-run  # <repo>/.toolkitbox/skills → project skill dirs
toolkitbox --sync-skills --json             # structured changes/counts
toolkitbox skills sync                      # alias
```

Sync creates symlinks into each selected client's first skill directory and
dedupes shared targets such as `~/.agents/skills`. When symlink creation is
denied (for example on Windows without Developer Mode), it falls back to a
managed copy of the skill directory, recorded in
`~/.toolkitbox/skill-copies.json`; later syncs refresh or prune those copies
like symlinks and undo still restores the previous state. A canonical skill directory
without `SKILL.md` is reported as `invalid` (exit 1). Existing symlinks pointing
elsewhere are conflicts; `--force` relinks them. Existing real directories are
conflicts; `--force` moves them to `~/.toolkitbox/skill-backups/<timestamp>/`
before linking. Stale symlinks pointing into the canonical source are removed.
The pass snapshots skill roots first; `--dry-run` previews every link, relink,
backup-link, unlink, conflict, and invalid row without touching disk. Audit
does not flag links that resolve to the same canonical skill as duplicates.

### Profiles and tool filters

Canonical sync can be scoped to profile namespaces for tool budgets, and each
server can carry a per-tool allow/deny filter:

```bash
toolkitbox --export-canonical
toolkitbox --export-canonical --project   # <repo>/.toolkitbox/canonical.json
toolkitbox --profile-set work --servers github,filesystem --profile-tools claude,cursor --profile-desc "day job"
toolkitbox --profile-list
toolkitbox --profile-use work
toolkitbox --sync-canonical --dry-run     # honors active profile
toolkitbox --sync-canonical --dry-run --diff  # per-server add/update/remove lines
toolkitbox --sync-canonical --profile all # ignore active profile
toolkitbox --tool-filter github --allow search_code,get_file --deny delete_repo
```

Profiles live in `~/.toolkitbox/canonical.json` (or
`<repo>/.toolkitbox/canonical.json` when a project canonical exists). Syncing
with an active profile writes only that profile's servers and removes other
canonical servers from the targeted tools (every write is backed up and
undoable). A sync across several tools is one history entry: `u` reverses all
of its files together, and every target is validated before the first write.
A project canonical syncs to project-scope configs such as `.mcp.json` and
`.cursor/mcp.json` instead of global paths. `--profile-tools` restricts a
profile to a subset of clients; in the TUI `P` then `e` edits name,
description, servers, and target tools (renames follow `active_profile`).
`--tools a,b` on sync overrides auto targets, and `--project-dir path` runs
audit, sync, check, profile, and export commands against another repo.
`C` in the TUI initializes a project canonical from project-scope servers.
Custom servers that are not in canonical.json are untouched.

Tool filters are stored on the canonical server; sync writes
`includeTools`/`excludeTools` for Gemini/Qwen,
`enabled_tools`/`disabled_tools` for Codex/Crush, and `tools` for Copilot CLI
(allow only); other clients keep the server definition unchanged and the sync
preview prints a capability note. After `H`/`ctrl+h`, `f` shows a checkbox
picker of the discovered `tools/list` names, flags unknown names live, and
MCP search matches tool names (also inspect shows them and Tools detail shows
the per-server budget breakdown). The baseline persists discovered tool names,
so `toolkitbox --find-tool create_issue` searches them later without probing.

In the TUI use `n`/`e`/`d` to add/edit/remove canonical servers (with
duplicate warnings and `ctrl+t` test connection), `I` to import a pasted
`mcpServers` JSON block, `N` to browse pinned server presets, and `c` to adopt
an observed definition as canonical. The secret action `v` on the Audit tab
replaces an env/header literal with `${VAR}`: it targets canonical.json when
that copy is literal, otherwise it rewrites the selected client's config
through the format-aware writer. Both paths show a preview, back up, and are
undoable. `toolkitbox --validate-canonical` (or `canonical validate`) checks
canonical.json and profiles without writing; canonical files carry
`schema_version`.

`check --project` exits non-zero when repo configs drift from the project
canonical, with optional `--project-dir`, so CI can enforce the checked-in
plan.

Optional settings live in `~/.toolkitbox/config.json` (environment variables
still override; an invalid file warns and falls back to defaults):

```json
{"theme":"nord","follow_bg":false,"probe_workers":4,"backup_retention":10,"default_profile":"work"}
```

`toolkitbox doctor` prints effective settings (with source), project root,
canonical scope and path, active profile, validation summary, health baseline,
and tool counts. Backup retention is read per home from settings, not a
shared process global.

### Keyboard Shortcuts

| Key | Action |
|-----|--------|
| `j` / `k` or `↑` / `↓` | Navigate up/down |
| `g` / `G` | Jump to top/bottom |
| `1`-`6` or `t` | Tools tab |
| `2` or `m` | MCPs tab |
| `3` or `s` | Skills tab |
| `4` or `A` | Agents tab |
| `5` or `E` | Errors tab |
| `6` | Audit tab (drift, secrets, scan errors; read-only) |
| `/` | Filter (always-visible bar; matches MCP tool names after health probes) |
| `x` / `X` | Mark row / clear marks (MCP bulk) |
| `Space` | Toggle (requires Y confirmation) |
| `Enter` | Open tool's MCPs / jump to audit finding (Tools, Audit); otherwise toggle |
| `i` | Inspect selected row (full details; live pane at ≥100×24) |
| `a` | Toggle marked MCPs, else all listed |
| `H` | Health check selected server (MCPs tab, Y confirms) |
| `ctrl+h` | Health check all listed/marked servers concurrently (MCPs/Audit, Y confirms; updates baseline) |
| `n` | Add a server definition to canonical.json (MCPs tab) |
| `e` | Edit selected canonical server (MCPs tab) or open error path in `$EDITOR` (Errors tab) |
| `d` | Remove selected server from canonical.json (MCPs tab) |
| `c` | Adopt selected observed definition into canonical.json (MCPs tab) |
| `I` | Import server JSON into the editor (MCPs tab) |
| `N` | Browse pinned server presets into the editor (MCPs tab) |
| `C` | Initialize project canonical from project-scope servers |
| `f` | Edit per-server tool allow/deny filter (MCPs tab, saved to canonical.json; picker after health probe) |
| `v` | Replace env/header secret literal in canonical.json or the selected client config with `${VAR}` (Audit tab) |
| `R` / `U` | Remove selected skill / update installed skills via skills CLI (Skills tab; snapshotted, rollback + undo) |
| `P` | Profiles manager: activate, create from marked/listed MCPs, `e` edits name/description/servers/target tools, delete |
| `,` | Settings: theme, appearance (auto/dark/light), AI provider, probe workers, backup retention (also shown in the footer, help, and welcome card) |
| `!` | Explain audit with AI (optional; configured provider, redacted findings only) |
| `T` | Import a remote Skills-over-MCP skill from the selected probed server (MCPs tab) |
| `O` | Claude Code plugin inventory (read-only; bundled MCP servers, skills, agents) |
| `l` | Command log (apply / undo / redo history, scrollable) |
| `u` / `ctrl+r` | Undo / redo last change (one sync or skill operation is one step) |
| `S` / `ctrl+s` | Canonical sync preview / apply (`ctrl+s` previews first; `d` toggles full diff; apply is one undoable batch) |
| `B` | Search skills.sh marketplace (install picker: project/global + agent dirs) |
| `r` | Refresh |
| `?` | Help |
| `q` | Quit |

## Building from Source

```bash
# Install dependencies
go mod download

# Build for current platform
make build

# Build for all platforms
make build-all
```

## Features

- **Tool Detection**: Auto-detects installed AI coding tools
- **MCP Server Management**: View and toggle MCP servers across tools, including Claude Code user/local/project scopes and OpenCode V1/V2 layouts
- **Skills & Agents Discovery**: Find skills and custom agents from config directories; toggle with reversible renames or native config switches
- **Config Drift Detection**: Track config definitions that differ across tools
- **Canonical Sync**: Push one canonical definition to installed tools using each client's real config shape, with per-server add/update/remove changes, field-level diffs in inspect, profiles that act as tool-budget namespaces with target-tool subsets, project-scope canonicals, transactional preflight + single-step undo for multi-tool writes, and TUI add/edit/remove/adopt/import/preset flows with test connection
- **Tool Filters**: Per-server allow/deny tool lists stored in canonical.json and synced to Gemini/Qwen (`includeTools`/`excludeTools`), Codex/Crush (`enabled_tools`/`disabled_tools`), and Copilot (`tools`), with probed tool-name checkboxes, typo warnings, search by tool name, budget breakdown, and persistence in the health baseline (`--find-tool`)
- **Audit & Hygiene**: Read-only findings for scan errors, drift, plaintext secrets (env, headers, args, URL query, and canonical.json), health failures/regressions, OAuth requirements, tool budget, and skill/agent duplicates or invalid frontmatter; the Audit tab (`6`) surfaces findings with remediation, `v` replaces env/header literals in canonical.json or the selected client config, regressions persist across restarts, and secret servers are flagged in the MCP list
- **Health Checks**: MCP 2026-07-28 stateless `server/discover` and `tools/list` probes with automatic legacy `initialize` fallback over stdio and HTTP; captures capabilities, extensions, instructions, tool names/schemas, and Skills over MCP metadata; `ctrl+h` probes listed/marked servers concurrently and updates the last-known-good regression baseline
- **Marketplace & Skills**: Search skills.sh, install with a scope (project/global) and agent-directory picker (`npx skills add ...`), remove a selected skill (`R`), and update installed skills (`U`); install/remove/update snapshot skill directories, roll back on failure, and undo/redo as one history entry
- **Settings & Diagnostics**: Press `,` for the Settings overlay with live theme preview (storm, catppuccin-mocha, tokyonight, nord), appearance (auto/dark/light), optional AI provider, probe workers, and backup retention. Settings persist to `~/.toolkitbox/config.json` (0600); invalid settings warn instead of silently defaulting. `doctor` shows effective settings, scope, profiles, validation, baseline, and counts; `canonical validate` and `check --project` support CI
- **Themes and Backgrounds**: All chrome, tables, and dialogs are transparent so the terminal owns the surface in both dark and light themes. Only selection rows, the logo badge, and active buttons carry the accent background. `TOOLKITBOX_APPEARANCE=auto|dark|light` overrides the saved appearance, and `TOOLKITBOX_THEME` picks the palette family
- **Optional AI Explainer**: `!` in the TUI or `toolkitbox explain [question] [--json]` sends the static, redacted audit report to a configured provider (Ollama locally by default, OpenAI, OpenRouter, or a custom OpenAI-compatible endpoint) and prints an ordered fix plan. It never runs health probes, never changes files, and never sends env/header secret values
- **Safety**: Atomic writes, 0600 backups with rotation, comment-aware refusals, transactional sync undo, skill-operation snapshots, schema-versioned canonical files, undo/redo across rescans, and a scrollable command log (`l`)

## Troubleshooting

### Running without a TTY

If the binary gets killed, try:

```bash
# Force PTY
script -q /dev/null ./toolkitbox

# In tmux
tmux new -s toolkitbox -d './toolkitbox'
tmux attach -t toolkitbox
```

## Tech Stack (Charm v2 generation)

- [Bubble Tea v2](https://charm.land/bubbletea) - TUI framework (declarative views, Kitty keyboard)
- [Bubbles v2](https://charm.land/bubbles) - Table, text input, spinner, help, viewport components
- [Lip Gloss v2](https://charm.land/lipgloss) - Styling with live dark/light follow
- [Huh v2](https://charm.land/huh) - Confirmation dialogs
- [Glamour v2](https://charm.land/glamour) - Markdown previews in inspect

## Health Checks

`H` runs a real MCP probe per server, and `ctrl+h` probes all listed or
marked servers concurrently with one confirmation using the configured worker
count (default 4). Results feed the Audit tab, capture tool names for search
and filter pickers, and update the persisted last-known-good regression
baseline.

- **Modern flow (MCP 2026-07-28)**: `server/discover` plus stateless
  `tools/list`, protocol metadata in `_meta`, and `Mcp-Method` /
  `MCP-Protocol-Version` headers for Streamable HTTP. Captures protocol
  version, capabilities, extensions, instructions, and `skills/list` metadata
  when the Skills over MCP extension is present.
- **Legacy fallback**: older stdio and HTTP servers that do not understand
  `server/discover` automatically use `initialize` ->
  `notifications/initialized` -> `tools/list`, including stored auth headers
  and the legacy GET liveness fallback for SSE endpoints.
- **Honest outcomes**: JSON-RPC errors, non-MCP output, and timeouts report
  `fail`; OAuth-protected endpoints report `auth` and are informational in
  strict audits.
- Health probing is opt-in in CLI audit because it executes commands and makes
  network requests from your own configuration.
- Probe consent is remembered per target in `~/.toolkitbox/probe-consent.json`.
  Changing a command, args, URL, or env/header key set marks the server
  `probe_changed` in audit until you review and re-approve it. Rotating a
  secret value does not invalidate consent.

### Protocol and discovery support

- **Skills over MCP**: servers declaring `io.modelcontextprotocol/skills` are
  queried with `skills/list`; remote skills appear read-only in MCP inspect
  with origin context and capability badges (`remote`, `apps`, `tasks`) in the
  MCP table. Press `T` on a probed server to fetch and review a skill: the
  trust screen shows digest, URI, tool permissions, findings, and a preview;
  press `y` to trust and import, `esc` to cancel. CLI imports use
  `toolkitbox skills import-remote <server> <skill> --dry-run` to review, then
  `--trust` to write. Imports write `.toolkitbox-origin.json` provenance
  (including trust level/signals) and refuse overwrite by default.
  `toolkitbox skills check-remote` compares imported canonical skills with
  their servers and shows a diff/trust report; `skills update-remote <skill>`
  requires `--trust`, previews the diff, snapshots skill roots for undo, and
  refreshes the origin sidecar. It refuses to overwrite locally edited skills
  without `--force`. Check results are cached locally for audit
  `skill_update_available` warnings, and no background check runs.
- **Skills marketplace and local trust scan**: skills.sh v1 API when
  `SKILLS_SH_TOKEN` or `VERCEL_OIDC_TOKEN` is set, with legacy endpoint
  fallback; automatic audit lookup in the install picker when a token is
  available. Skills inspect shows local trust level, declared tool
  permissions, trust signals, and remote-origin metadata; audit emits
  high-signal `skill_trust` warnings deduped by content digest. The bundled
  toolkitbox skill is explicitly trusted, and the marketplace install picker
  notes the post-install local scan.
- **Claude Code plugins**: press `O` for a read-only inventory of installed
  plugins and bundled MCP servers, skills, and agents. Audit emits
  `plugin_shadow` when a plugin MCP server is also defined directly.
- **OpenClaw JSON5**: comments, single-quoted strings, unquoted keys, and
  trailing commas are parsed for scanning; writes are refused when JSON5
  normalization was needed so original formatting is preserved.
- **Official MCP Registry** search and canonical installs, plus pinned server
  presets, JSON import, tool filters, and remote skill import.

## Safety model

- Every config write is backed up under `~/.toolkitbox/backups/` (last 10 kept
  per file by default) and written atomically with the original file mode.
- Multi-tool sync validates every target before the first write and records a
  single undo/redo step. Skill operations snapshot skill roots first and roll
  back on failure.
- Comment-bearing configs are never rewritten. OpenClaw JSON5 files are read
  but writes are refused when normalization was required.
- Secret values are never printed. Audit reports key names only, and JSON
  exports mask plaintext credentials unless `--show-secrets` is passed.
- Audit is read-only. Health probes and explicit remote-skill check/import
  commands are the only paths that run configured MCP server commands or make
  network requests, and only when explicitly requested.
- Remote skills are untrusted metadata until you explicitly import and review
  them. Nothing is auto-enabled or auto-run.

## Support

Toolkitbox is built and maintained in the open. If it saves you time, you can
support ongoing maintenance and new agent adapters through
[GitHub Sponsors](https://github.com/sponsors/ar4eve).

Sponsorship is optional. Bug reports, documentation fixes, and well-tested
pull requests are equally valuable.

## Themes and Appearance

Toolkitbox follows the terminal background on startup and on live OSC 11
probes by default. Open Settings with `,` to change:

- **Theme**: `storm` (default), `catppuccin-mocha`, `tokyonight`, `nord`
- **Appearance**: `Auto` (follow terminal), `Dark` (pinned), `Light` (pinned)
- **AI assistant**: Off, Ollama (local), OpenAI, OpenRouter (custom via config)
- **Probe workers**: 1-16
- **Backup retention**: 1-100 per config file

Changes apply live and save to `~/.toolkitbox/config.json` with mode `0600`.
Environment overrides remain available: `TOOLKITBOX_THEME`,
`TOOLKITBOX_APPEARANCE=auto|dark|light`, and `TOOLKITBOX_FOLLOW_BG=0`.

All chrome, table cells, and modal dialogs render with the terminal
background, so dark and light terminals do not show mismatched rectangles
behind text or inside dialogs.

## Optional AI Assistant

The AI helper is off by default. It exists for one bounded task: explaining
the local audit report and turning it into an ordered fix plan.

```bash
toolkitbox explain "What should I fix first?"
toolkitbox explain --json
```

Configure it with `,` then **AI assistant**, or in
`~/.toolkitbox/config.json`:

```json
{
  "ai_provider": "ollama",
  "ai_base_url": "http://127.0.0.1:11434/v1",
  "ai_model": "llama3.2"
}
```

Providers: `ollama` (local, no key), `openai` (`OPENAI_API_KEY`),
`openrouter` (`OPENROUTER_API_KEY`), and `custom` (set `ai_base_url` and
`ai_model`; key from `TOOLKITBOX_AI_API_KEY`). API keys are read from the
environment and never written to `config.json`. Remote endpoints must use
HTTPS; plaintext HTTP is only allowed for loopback hosts. Only finding
metadata and messages are sent, never config values or secret values, and
the model cannot modify files. See
[docs/ai-assistant.md](docs/ai-assistant.md) for the AI privacy and safety
design.

## Contributing

Issues and pull requests are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md)
for local setup, tests, architecture map, and the tool-adapter checklist.

```bash
go test ./...
go vet ./...
golangci-lint run ./...
```

Please report security issues privately through
[GitHub Security Advisories](https://github.com/ar4eve/toolkitbox/security/advisories/new)
instead of public issues. See [SECURITY.md](SECURITY.md).

## Privacy

Toolkitbox runs locally with no telemetry or accounts. The documentation site
has no analytics, cookies, or trackers. See the
[privacy policy](https://ar4eve.github.io/toolkitbox/privacy.html) for details
on the website and the application's explicit network actions, including the
opt-in AI explainer which sends a redacted audit report only when you invoke
it.

## License

Toolkitbox is open source under the [Apache License 2.0](LICENSE).

Copyright (c) 2026 Ambar Agrawal.
