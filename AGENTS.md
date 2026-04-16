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
make lint     # Lint code  
make fmt      # Format code
make loc      # Count lines (~1.6k)
make build-all # Cross-platform builds
```

## Key Bindings

| Key | Action |
|-----|--------|
| `j/k` or `↑/↓` | Navigate list |
| `g` / `G` | Jump to top/bottom |
| `t/m/s` | Switch tabs (Tools/MCPs/Skills) |
| `Space` | Toggle (requires Y confirmation) |
| `a` | Toggle all MCPs |
| `r` | Refresh |
| `?` | Help |
| `q` | Quit |

## Architecture

```
main.go                    # Entry point + Bubble Tea model
internal/
├── config/types.go        # Tool definitions (12 AI tools)
├── scanner/scanner.go     # MCP/skills detection + parsing
└── ui/styles/styles.go    # Teal/mint color theme
```

## Supported Tools (12)

| Tool | Config Path |
|------|-------------|
| Claude Code | `~/.claude.json` |
| OpenCode | `~/.config/opencode/opencode.json` |
| Cursor | `~/.cursor/mcp.json` |
| Gemini CLI | `~/.gemini/settings.json` |
| Codex | `~/.codex/config.toml` |
| Cline | `~/.cline/data/settings/cline_mcp_settings.json` |
| Windsurf | `~/.codeium/windsurf/mcp_config.json` |
| Qwen Code | `~/.qwen/settings.json` |
| Continue.dev | `~/.continue/config.yaml` |
| Amazon Q | `~/.aws/amazonq/mcp.json` |
| Goose | `~/.config/goose/config.yaml` |
| Trae | `~/.trae/mcp.json` |

## Dependencies

- `github.com/charmbracelet/bubbletea` - TUI framework
- `github.com/charmbracelet/bubbles` - UI components
- `github.com/charmbracelet/lipgloss` - Styling
- `github.com/samber/lo` - Utility functions
- `gopkg.in/yaml.v3` - YAML parsing

## Known Quirks

- MCP toggle requires Y/N confirmation (not just Space)
- Binary needs proper TTY - use `script -q /dev/null ./toolkitbox` if it gets killed
- Uses older Bubble Tea v0.24/lipgloss v0.7 (not v2) due to dependency resolution issues