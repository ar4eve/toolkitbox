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
| `t/m/s` | Switch tabs (Tools/MCPs/Skills) |
| `/` | Search — type to filter live, backspace deletes, esc closes |
| `Space` | Toggle (requires Y confirmation) |
| | Tools tab: all MCPs of that tool |
| | MCPs tab: single server |
| | Skills tab: rename SKILL.md ↔ SKILL.md.disabled |
| `a` | Toggle ALL listed MCPs (MCPs tab) |
| `u` | Undo last change (restores backup from `~/.toolkitbox/backups/`) |
| `r` | Refresh |
| `?` | Help |
| `q` | Quit |

## Architecture

```
main.go                    # Entry point (alt-screen program)
internal/
├── config/types.go        # Tool definitions (12 AI tools), formats, path helpers
├── scanner/
│   ├── scanner.go         # Snapshot scanning, drift detection, toggles, undo stack
│   ├── parse.go           # JSON/JSONC/YAML/TOML decoding, safe coercion
│   └── write.go           # Backup + atomic writes, format-aware toggle writers
├── app/
│   ├── model.go           # Bubble Tea model, key handling, actions
│   ├── views.go           # Rendering: lists w/ virtual scrolling, dialogs, status bar
│   └── list.go            # Filtering refs + scroll windowing
└── ui/styles/styles.go    # Teal/mint color theme
```

## Supported Tools (12)

| Tool | Config Path | Format |
|------|-------------|--------|
| Claude Code | `~/.claude.json` | JSON |
| OpenCode | `~/.config/opencode/opencode.json` | JSON |
| Cursor | `~/.cursor/mcp.json` | JSON (`disabled:`) |
| Gemini CLI | `~/.gemini/settings.json` | JSON (`disabled:`) |
| Codex | `~/.codex/config.toml` | TOML |
| Cline | `~/.cline/data/settings/cline_mcp_settings.json` | JSON (`disabled:`) |
| Windsurf | `~/.codeium/windsurf/mcp_config.json` | JSON (`disabled:`) |
| Qwen Code | `~/.qwen/settings.json` | JSON (`disabled:`) |
| Continue.dev | `~/.continue/config.yaml` | YAML |
| Amazon Q | `~/.aws/amazonq/mcp.json` | JSON (`disabled:`) |
| Goose | `~/.config/goose/config.yaml` | YAML |
| Trae | `~/.trae/mcp.json` | JSON (`disabled:`) |

## Safety Model

- Every config write is backed up to `~/.toolkitbox/backups/` (last 10 kept per file)
- Writes are atomic (temp file + rename); file mode preserved
- Toggles respect each tool's convention (`enabled:` vs `disabled:`) and remove the opposing key
- Commented configs are never rewritten (comments would be destroyed) — the write is refused
- YAML toggles edit the node tree so comments survive; TOML round-trips via go-toml v2
- `⚠ drift` marks servers whose definition differs across tools
- Undo stack (`u`) reverses config writes (backup restore) and skill renames

## Dependencies

- `github.com/charmbracelet/bubbletea` v1 - TUI framework
- `github.com/charmbracelet/lipgloss` v1 - Styling
- `github.com/pelletier/go-toml/v2` - TOML support
- `github.com/samber/lo` - Utility functions
- `gopkg.in/yaml.v3` - YAML parsing (node-based editing preserves comments)

## Known Quirks

- Binary needs proper TTY - use `script -q /dev/null ./toolkitbox` if it gets killed
- Runs in alt-screen; terminal capability queries (OSC 11 / cursor report) are answered by real terminals

## Roadmap (not yet implemented)

- Project-scope configs (`.mcp.json`, `.cursor/mcp.json` per repo)
- Canonical sync engine (define once → push to N tools)
- Protocol health checks (JSON-RPC handshake + tools/list per server)
- skills.sh marketplace browsing inside the Skills tab
- `--json` output mode for scripting/agents
