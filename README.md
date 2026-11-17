# Toolkitbox

TUI for managing AI skills and MCPs across multiple coding agents. Built with Go + Bubble Tea.

## Supported Tools (17)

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
differently across tools), `secret` (a plaintext credential in `env` or
`headers`, reported by key name only), `health` (failed probe),
`auth_required` (server needs an OAuth browser sign-in that toolkitbox cannot
perform, reported as informational rather than a failure), and `tool_budget`
(an agent loading more than 15 tool definitions, only with `--health`). Secret
values are never printed; environment variable references like
`${GITHUB_TOKEN}` are the correct pattern and are not flagged.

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

### Keyboard Shortcuts

| Key | Action |
|-----|--------|
| `j` / `k` or `↑` / `↓` | Navigate up/down |
| `g` / `G` | Jump to top/bottom |
| `1`-`5` or `t` | Tools tab |
| `2` or `m` | MCPs tab |
| `3` or `s` | Skills tab |
| `4` or `A` | Agents tab |
| `5` or `E` | Errors tab |
| `/` | Filter (always-visible bar) |
| `x` / `X` | Mark row / clear marks (MCP bulk) |
| `Space` | Toggle (requires Y confirmation) |
| `i` | Inspect selected row (full details; live pane at ≥100×24) |
| `a` | Toggle marked MCPs, else all listed |
| `H` | Health check selected server (MCPs tab, Y confirms) |
| `S` / `ctrl+s` | Canonical sync preview / apply |
| `B` | Search skills.sh marketplace |
| `e` | Open error path in `$EDITOR` (Errors tab) |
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
- **MCP Server Management**: View and toggle MCP servers across tools
- **Skills Discovery**: Find skills from config directories
- **Visual Status**: See which tools and MCPs are enabled
- **Config Drift Detection**: Track config file changes

## Requirements

- Go 1.25+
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

`H` runs a real MCP handshake per server, not a process-exists probe:

- **stdio**: JSON-RPC `initialize` + `tools/list` over pipes with early-kill,
  tool count in the result (`3 tools · fake 9.9`), config env passed through
- **remote**: `POST initialize` with the stored headers, `GET` fallback

## License

MIT