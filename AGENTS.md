# Toolkitbox

TUI for managing AI skills and MCPs across multiple coding agents. Built with Go + Bubble Tea.

## Quick Start

```bash
go run main.go     # Development
./toolkitbox       # Binary (requires TTY)
make run           # Via Makefile
```

## Dev Commands

```bash
make build    # Build binary
make test     # Run tests
make lint     # golangci-lint (if installed)
make fmt      # go fmt
```

## Key Bindings

| Key | Action |
|-----|--------|
| `j/k` or `↑/↓` | Navigate list |
| `g` / `G` | Jump to top/bottom |
| `1-5` or `t/m/s/A/E` | Switch tabs (Tools/MCPs/Skills/Agents/Errors); sidebar click also switches |
| `/` | Filter — always-visible bar, type to filter live, esc clears |
| `x` / `X` | Mark row / clear marks (MCPs bulk selection) |
| `Space` | Toggle (requires Y confirmation) |
| | Tools tab: all MCPs of that tool |
| | MCPs tab: single server (or marked set via `a`) |
| | Skills tab: rename SKILL.md ↔ SKILL.md.disabled |
| `i` | Inspect selected row (full command/env/URL/path; any key closes; live pane at ≥100×24) |
| `a` | Toggle marked MCPs, else ALL listed (MCPs tab) |
| `H` | Health check selected server (MCPs tab, Y confirms; runs its command) |
| `S` / `ctrl+s` | Canonical sync dry-run / apply (`~/.toolkitbox/canonical.json` → tools) |
| `B` | Search skills.sh marketplace (Enter runs query) |
| `e` | Open error path in `$EDITOR` (Errors tab) |
| `u` | Undo last change (restores backup from `~/.toolkitbox/backups/`) |
| `r` | Refresh |
| `?` | Help |
| `q` | Quit |

## Architecture

```
main.go                    # Entry point (alt-screen program + CLI flags/audit)
internal/
├── audit/audit.go         # Read-only findings report builder (drift/errors/health)
├── config/types.go        # Tool definitions (17 AI tools), formats, path helpers
├── secrets/secrets.go     # Plaintext-credential detection + masking helper
├── scanner/
│   ├── scanner.go         # Snapshot scanning, drift detection, toggles, undo stack
│   ├── parse.go           # JSON/JSONC/YAML/TOML decoding, safe coercion
│   └── write.go           # Backup + atomic writes, format-aware toggle writers
├── app/
│   ├── model.go           # Bubble Tea v2 model, Update, pending actions, exec
│   ├── command.go         # Named command registry + layered key dispatch (base/search/overlay)
│   ├── dialog.go          # Overlay stack: open/close, focus save/restore, modal gate
│   ├── route.go           # Typed Route union + navigate funnel (tab switches)
│   ├── focus.go           # Single focus owner + mode stack (list/search/dialog)
│   ├── toast.go           # Transient toast with TTL + generation-safe expiry
│   ├── palette.go         # Command palette over the registry (: filterable list)
│   ├── ux.go              # Bulk marks (x/X, marked-scope a) + sync diff overlay
│   ├── ux_test.go         # Marks/bulk, sync preview, sidebar+filter coverage
│   ├── views.go           # Rendering: sidebar/list/detail, filter bar, status, help
│   ├── table.go           # bubbles/table columns + cell builders per tab
│   ├── detail.go          # Inspect content, kv wrap, glamour previews
│   └── list.go            # Filtering refs + scroll windowing
└── ui/styles/
    ├── styles.go          # Style vars, dark/light via SetDark, buildStyles
    └── themes.go          # Named theme registry (storm/catppuccin-mocha/tokyonight/nord)
```

## Layout

Exact line accounting (no scroll drift): header (1) + nav (1) + filter (1,
always visible) + list panel (fills remaining height) + status line (1) +
key-hint footer (1), with hairline rules above/below the panel. Lists render
as real tables (bubbles/table): status + name + tool + detail columns with
headers; narrow terminals drop the detail column instead of switching row
modes. Every rendered line is kept within its panel's content budget, so
geometry holds at any size.
At ≥110 wide a persistent Sections sidebar docks left (1-5/click to jump,
drift/error badges, marks + sync wayfinding); at ≥100×24 a live Details
pane docks right of the list (selection follows; `i` overlay remains for
small screens; mouse clicks in the pane are ignored).
The status line is a dynamic bar: transient messages take priority, then
spinner states, then undo hint, otherwise persistent per-tab context left
(`12/15 on · 1 drift`) + undo depth right (`u undo (2)` / `↶ clean`).
Confirm dialogs are huh forms (`y` yes · `n` no · `esc` cancel); search is
a real text field; inspect/help overlays scroll with the mouse wheel.
The palette follows the terminal live (`BackgroundColorMsg` → `SetDark`).
Drifted servers show a per-tool definition breakdown in inspect; `H`
runs a real JSON-RPC handshake (stdio: initialize + tools/list with
early-kill, tool count, config env passthrough; remote: POST initialize
with stored headers, GET fallback) instead of a process-exists probe.
Skill/agent inspect renders a cached glamour preview of the markdown body.
Chrome styles are transparent (no background) so the terminal owns one
uniform surface — Warp / themed / blurred terminals never show black
boxes behind text; only selection rows, the logo badge, and the
floating dialog carry a solid background; all width math is cell-based (`lipgloss.Width`, never rune count) and
width-critical glyphs are ASCII (`!`/`x`/`+`), so lines never wrap and
scramble sections. `TOOLKITBOX_FOLLOW_BG=0` pins the startup palette
when the terminal's OSC 11 probe contradicts the theme.

## Supported Tools (17)

| Tool | Config Path | Format | Disable Convention |
|------|-------------|--------|--------------------|
| Claude Code | `~/.claude.json` | JSON | `disabledMcpServers` name list |
| OpenCode | `~/.config/opencode/opencode.json` (fallback: `opencode.jsonc`) | JSON | `enabled:` per entry |
| Cursor | `~/.cursor/mcp.json` | JSON | `disabled:` per entry (de-facto) |
| Gemini CLI | `~/.gemini/settings.json` | JSON | `mcp.excluded` name list |
| Codex | `~/.codex/config.toml` | TOML | `enabled = false` per server |
| Cline | `~/.cline/data/settings/cline_mcp_settings.json` (fallback: `~/.cline/mcp.json`) | JSON | `disabled:` per entry |
| Windsurf | `~/.codeium/windsurf/mcp_config.json` | JSON | `disabled:` per entry (de-facto) |
| Qwen Code | `~/.qwen/settings.json` | JSON | `mcp.excluded` name list |
| Continue.dev | `~/.continue/config.yaml` | YAML | `disabled:` per entry (best-effort; `mcpServers` is a list) |
| Amazon Q | `~/.aws/amazonq/mcp.json` | JSON | `disabled:` per entry (official schema) |
| Goose | `~/.config/goose/config.yaml` | YAML | `enabled:` per extension |
| Trae | `~/.trae/mcp.json` | JSON | `disabled:` per entry (de-facto) |
| Zed | `~/.config/zed/settings.json` | JSON | `enabled:` per `context_servers` entry |
| Crush | `~/.config/crush/crush.json` | JSON | `disabled:` per `mcp` entry |
| Kilo Code | `~/.config/kilo/kilo.json` (fallback: `kilo.jsonc`) | JSON | `enabled:` per `mcp` entry |
| Roo Code | `~/.config/Code/User/globalStorage/rooveterinaryinc.roo-cline/settings/mcp_settings.json` | JSON | `disabled:` per entry (archived upstream 2026-05-15; kept for existing configs) |
| Copilot CLI | `~/.copilot/mcp-config.json` | JSON | `tools:[]` gate (upstream IGNORES `disabled:` — open bug) |

Notes:
- Both stdio and remote MCP servers are detected. Field aliases handled per tool: `cmd`/`envs`/`uri` (Goose), `serverUrl` (Windsurf), `httpUrl` (Gemini/Qwen), array-style `command` + `environment` (OpenCode, Kilo)
- Remote `headers` (Bearer/API keys) are parsed; drift compares key presence only (rotated tokens don't count); values render masked (`••••`) in inspect
- OpenCode accepts both shapes: `mcp.<name>` (V1) and `mcp.servers.<name>` (V2)
- Root keys probed in order: `mcpServers`, `mcp_servers`, `mcp`, `extensions` (Goose), `context_servers` (Zed), `servers`; map- and list-shaped sections both parse (Continue.dev uses lists with `name` fields)
- A tool is "installed" when its config file exists OR one of its CLI binaries is on PATH (PATH is indexed once via directory listings for speed)
- Skills are scanned even when a tool's config file is missing; the global Skills list dedupes by path since shared dirs (`~/.agents/skills/`) are read by many tools
- Compat skill dirs never steal attribution: on path conflicts the native owner's entry wins in the global list (e.g. `~/.codex/skills/` → Codex, not Cursor)
- Skill disable is toolkitbox's own reversible convention: rename `SKILL.md` ↔ `SKILL.md.disabled` (no mainstream tool has a file-based disable; official mechanisms are per-tool settings lists)
- Official skill switches honored where they exist: Codex `[[skills.config]] enabled=false`, Crush `disabled_skills`
- Agents tab: custom agents/subagents (`*.md`, `*.agent.md`) for Claude (`~/.claude/agents/`), OpenCode, Gemini, Copilot, Kilo + project dirs; toggle = rename `*.md` ↔ `*.md.disabled`

## Safety Model

- Every config write is backed up to `~/.toolkitbox/backups/` (last 10 kept per file)
- Writes are atomic (temp file + rename); file mode preserved
- Toggles respect each tool's convention (`enabled:` vs `disabled:`) and remove the opposing key
- Commented configs are never rewritten (comments would be destroyed) — the write is refused
- YAML toggles edit the node tree so comments survive; TOML round-trips via go-toml v2
- `⚠ drift` marks servers whose definition differs across tools
- Undo stack (`u`) reverses config writes (backup restore) and skill renames

## Dependencies (Charm v2 generation, `charm.land` paths, Go 1.25)

- `charm.land/bubbletea/v2` - TUI framework (`tea.View`, `KeyPressMsg`, per-type mouse msgs)
- `charm.land/bubbles/v2` - Components (table, textinput, spinner, help, viewport)
- `charm.land/lipgloss/v2` - Styling (`NoColor`, `compat`, `LightDark`)
- `charm.land/huh/v2` - Confirm dialogs (multi-message completion needs pump)
- `charm.land/glamour/v2` - Markdown previews in inspect
- `github.com/pelletier/go-toml/v2` - TOML support
- `github.com/samber/lo` - Utility functions
- `gopkg.in/yaml.v3` - YAML parsing (node-based editing preserves comments)

## Known Quirks

- Binary needs proper TTY - use `script -q /dev/null ./toolkitbox` if it gets killed
- Runs in alt-screen; terminal capability queries (OSC 11 / cursor report) are answered by real terminals

## Roadmap

Shipped (see the corresponding source files):
- Project-scope configs (`.mcp.json`, `.cursor/mcp.json` per repo) — `internal/config/project.go`
- Canonical sync engine (define once → push to N tools) — `internal/scanner/canonical.go`
- Protocol health checks (JSON-RPC handshake + tools/list per server) — `internal/scanner/health.go`
- skills.sh marketplace browsing inside the Skills tab — `internal/scanner/marketplace.go`

Also shipped:
- `--json` snapshot dump in `main.go` (`dumpJSON()`), including automatic JSON
  fallback when stdout is not a TTY.
- `toolkitbox audit` (`--audit`, `--health`, `--strict`, `--json`): curated,
  read-only findings report built by `internal/audit` (errors, drift, secrets,
  tool budget, health, OAuth-required notices). `scanner.ProbeServerDetailed`
  returns tool counts from `tools/list`; `audit` aggregates them per agent and
  flags agents over 15 tools. A 401/403 with an RFC 9728 Bearer challenge
  becomes status `auth` / finding `auth_required` (info, not failure): those
  endpoints need a browser OAuth flow toolkitbox cannot perform.
  `internal/baseline` stores last-known-good tool counts in
  `~/.toolkitbox/health-baseline.json` (atomic write); `audit --health` emits
  `health_regression` warnings on tool-count drops or 2+ consecutive failures
  from a previously-good server. Health probing is opt-in because it executes
  commands from MCP configs.
