# Toolkitbox

TUI for managing AI skills and MCPs across multiple coding agents.

## Quick Start

```bash
bun run src/index.tsx    # Development (recommended)
./toolkitbox            # Binary - requires proper TTY
```

## Running the Binary

The binary requires a proper TTY. If it gets "killed", use:

```bash
# Option 1: Run via bun (recommended)
bun run src/index.tsx

# Option 2: In tmux
tmux new -s toolkitbox -d './toolkitbox' && tmux attach -t toolkitbox

# Option 3: Force PTY
script -q /dev/null ./toolkitbox
```

## Key Commands

| Key | Action |
|-----|--------|
| `j/k` or `↑/↓` | Navigate list |
| `g` / `G` | Jump to top/bottom |
| `t` | Tools tab |
| `m` | MCPs tab |
| `s` | Skills tab |
| `a` | Bulk toggle all MCPs |
| `Space` | Toggle (requires Y/N confirmation) |
| `r` | Refresh |
| `q` | Quit |

## Architecture

```
src/
├── index.tsx         # Entry point
├── app.tsx          # Main TUI app + keyboard handling
├── components/      # TUI components (Header, ToolList, SkillList, MCPServerList, ConfirmDialog)
├── services/
│   ├── scanner.ts   # Tool detection, MCP/skills parsing, config drift detection
│   ├── sync.ts      # Toggle MCPs/skills (JSON/TOML/YAML)
│   └── parser.ts    # Config parsing per tool
├── hooks/
│   └── useInventory.ts  # State management
├── data/
│   └── tools.ts     # 12 supported tools + config paths
└── types/
    └── index.ts     # TypeScript interfaces
```

## Supported Tools (12)

| Tool | Config Path | Format |
|------|-------------|--------|
| Claude Code | `~/.claude.json` | JSON |
| OpenCode | `~/.config/opencode/opencode.json` | JSON |
| Cursor | `~/.cursor/mcp.json` | JSON |
| Gemini CLI | `~/.gemini/settings.json` | JSON |
| Codex | `~/.codex/config.toml` | TOML |
| Cline | `~/.cline/data/settings/cline_mcp_settings.json` | JSON |
| Windsurf | `~/.codeium/windsurf/mcp_config.json` | JSON |
| Qwen Code | `~/.qwen/settings.json` | JSON |
| Continue.dev | `~/.continue/config.yaml` | YAML |
| Amazon Q | `~/.aws/amazonq/mcp.json` | JSON |
| Goose | `~/.config/goose/config.yaml` | YAML |
| Trae | `~/.trae/mcp.json` | JSON |

## Development Commands

```bash
# Development
bun run src/index.tsx

# Testing
bun test              # Run all tests
bun test tests/parser.test.ts   # Run specific test file

# Build
bun build src/index.tsx --compile --outfile toolkitbox
bun run build:all    # macOS (arm64, x64) + Linux
```

## Dependencies

- `@opentui/react` + `@opentui/core` - TUI framework
- `smol-toml` - TOML parsing for Codex
- `js-yaml` - YAML parsing for Continue, Goose
- `react` + `react-dom` v19

## Testing

19 tests covering:
- Tool detection (`tests/main.test.ts`)
- Config parsing for all formats (`tests/parser.test.ts`)

## Known Quirks

- Config drift detection uses simple hash (djb2) - not cryptographic
- MCP toggle requires Y/N confirmation (not just Space)
- TOML/YAML configs read on every scan (no caching)
- Binary is ~68MB compiled