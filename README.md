# Toolkitbox

TUI for managing AI skills and MCPs across multiple coding agents. Built with Go + Bubble Tea.

## Supported Tools (26)

- Claude Code
- OpenCode
- Cursor
- Gemini CLI
- Codex
- Cline
- Windsurf
- Qwen Code
- Continue.dev
- Amazon Q
- Goose
- Trae
- Zed
- Crush
- Kilo Code
- Roo Code
- Copilot CLI
- Antigravity
- Kiro
- Junie
- Warp
- OpenHands
- Amp
- Hermes Agent
- Mistral Vibe
- OpenClaw

Amp settings use the `amp.mcpServers` key; Hermes uses `mcp_servers` in
`~/.hermes/config.yaml`; Mistral Vibe uses `[[mcp_servers]]` array-of-tables
in TOML; OpenClaw uses `mcp.servers` under its JSON5 config; the rest use
standard `mcpServers` JSON.

## Installation

### Quick Install (macOS/Linux)

```bash
# Via Go (recommended)
go install github.com/ar4eve/toolkitbox@latest

# Or run directly
go run main.go
```

### From Source

```bash
# Clone the repository
git clone https://github.com/ar4eve/toolkitbox.git
cd toolkitbox

# Build the binary
make build

# Run
./toolkitbox
```

### Pre-built Binaries

Download the latest release from [GitHub Releases](https://github.com/ar4eve/toolkitbox/releases):

```bash
# macOS (Apple Silicon)
curl -L https://github.com/ar4eve/toolkitbox/releases/latest/download/toolkitbox-darwin-arm64 -o toolkitbox
chmod +x toolkitbox
./toolkitbox

# macOS (Intel)
curl -L https://github.com/ar4eve/toolkitbox/releases/latest/download/toolkitbox-darwin-amd64 -o toolkitbox
chmod +x toolkitbox
./toolkitbox

# Linux
curl -L https://github.com/ar4eve/toolkitbox/releases/latest/download/toolkitbox-linux-amd64 -o toolkitbox
chmod +x toolkitbox
./toolkitbox
```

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
toolkitbox audit --strict        # exit 1 when findings exist (CI)
```

Findings are `scan_error` (unreadable config), `drift` (a server defined
differently across tools), `secret` (a plaintext credential in `env`,
`headers`, `args`, or a URL query, reported by key name only), `health`
(failed probe), `auth_required` (server needs an OAuth browser sign-in that
toolkitbox cannot perform, reported as informational rather than a failure),
`tool_budget` (an agent loading more than 15 tool definitions, only with
`--health`), `skill_duplicate`/`agent_duplicate` (the same name at multiple
paths), and `skill_invalid`/`agent_invalid` (missing or malformed YAML
frontmatter). `canonical.json` is scanned for literal secrets too, since a
credential there would sync to every client. Secret values are never printed;
environment variable references like `${GITHUB_TOKEN}` (including
`Bearer ${GITHUB_TOKEN}`) are the correct pattern and are not flagged.
`--strict` ignores info-level findings such as `auth_required`.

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
dedupes shared targets such as `~/.agents/skills`. A canonical skill directory
without `SKILL.md` is reported as `invalid` (exit 1). Existing symlinks pointing
elsewhere are conflicts; `--force` relinks them. Existing real directories are
conflicts; `--force` moves them to `~/.toolkitbox/skill-backups/<timestamp>/`
before linking. Stale symlinks pointing into the canonical source are removed.
The pass snapshots skill roots first; `--dry-run` previews every link, relink,
backup-link, unlink, conflict, and invalid row without touching disk. Audit
does not flag links that resolve to the same canonical skill as duplicates.
See `docs/shared-skills-design.md`.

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
- **Health Checks**: Real MCP `initialize` → `notifications/initialized` → `tools/list` handshakes over stdio and HTTP; `ctrl+h` probes listed/marked servers concurrently with one confirmation, captures tool names and counts, and updates the last-known-good baseline and persisted regressions
- **Marketplace & Skills**: Search skills.sh, install with a scope (project/global) and agent-directory picker (`npx skills add ...`), remove a selected skill (`R`), and update installed skills (`U`); install/remove/update snapshot skill directories, roll back on failure, and undo/redo as one history entry
- **Settings & Diagnostics**: Optional `~/.toolkitbox/config.json` for theme, background following, probe workers, backup retention (per home), and a default canonical profile; invalid settings warn instead of silently defaulting. `doctor` shows effective settings, scope, profiles, validation, baseline, and counts; `canonical validate` and `check --project` support CI
- **Safety**: Atomic writes, 0600 backups with rotation, comment-aware refusals, transactional sync undo, skill-operation snapshots, schema-versioned canonical files, undo/redo across rescans, and a scrollable command log (`l`)

## Requirements

- Go 1.26+
- Terminal with TTY support

### Running Without TTY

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

`H` runs a real MCP handshake per server, not a process-exists probe (or
`ctrl+h` probes all listed/marked servers with one confirmation using the
configured worker count, default 4; results feed the Audit tab's health and
tool-budget findings, capture `tools/list` names for filter pickers/search/
`--find-tool`, and update the regression baseline, which persists active
regressions across restarts):

- **stdio**: JSON-RPC `initialize` → wait for response →
  `notifications/initialized` → `tools/list` over pipes with early-kill,
  tool count in the result (`3 tools · fake 9.9`), config env passed through
- **remote**: `POST initialize` (session header respected), then
  `notifications/initialized` and `tools/list` with stored headers, `GET`
  fallback with headers for legacy SSE endpoints
- Protocol version is the current MCP revision (`2026-07-28`); JSON-RPC
  errors and non-MCP output report `fail`, never `ok`

## License

MIT
## Protocol and discovery support

- Health probes use the MCP **2026-07-28 stateless flow**: `server/discover`
  plus `_meta` protocol metadata and Streamable HTTP `Mcp-Method` headers,
  with automatic fallback to the legacy `initialize` handshake for older
  servers.
- Probe results capture protocol version, capabilities, extensions,
  instructions, and **Skills over MCP** metadata (`skills/list`, extension
  `io.modelcontextprotocol/skills`). Remote skills show in MCP inspect as
  read-only, origin-scoped entries; they are never auto-imported or run.
  Import one explicitly with `toolkitbox skills import-remote <server> <skill>`
  (flags: `--tool`, `--project`, `--force`, `--json`). The import writes
  `SKILL.md` plus `.toolkitbox-origin.json` and refuses to overwrite an
  existing canonical skill by default.
- Claude Code plugins under `~/.claude/plugins/` are inventoried read-only
  (name, version, bundled MCP servers, skills, agents). Audit warns with a
  `plugin_shadow` finding when a plugin MCP server is also defined directly.
- The Skills marketplace uses the skills.sh v1 API when `SKILLS_SH_TOKEN` or
  `VERCEL_OIDC_TOKEN` is set, falls back to the legacy public endpoint, and
  fetches `/api/v1/skills/audit/...` asynchronously when opening the install
  picker. The picker shows the audit status/summary (or explains how to enable
  it) alongside curated badges.
- Canonical skill sync prefers the shared `~/.agents/skills/` (or project
  `.agents/skills/`) directory when a client documents reading it, so one
  shared symlink covers multiple agents instead of duplicating per-tool links.
- OpenClaw JSON5 configs support comments, single-quoted strings, unquoted
  keys, and trailing commas for scanning; writes are refused when JSON5
  normalization was required so original formatting is never destroyed.
- The skills CLI agent mapping now includes Amp, Antigravity CLI, Junie, Kiro
  CLI, Mistral Vibe, OpenClaw, OpenHands, Warp, and Hermes Agent.
