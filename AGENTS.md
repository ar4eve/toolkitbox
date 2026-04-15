# Toolkitbox

TUI for managing AI skills and MCPs across multiple coding agents.

## Quick Start

```bash
bun run src/index.tsx    # Development (recommended)
./toolkitbox            # Binary - requires proper TTY
```

## Running the Binary

The binary works best when run with a proper TTY. If you see "killed", use:

```bash
# Option 1: Run via bun (recommended)
bun run src/index.tsx

# Option 2: In tmux/screen
tmux new -s toolkitbox -d './toolkitbox'
# Then attach: tmux attach -t toolkitbox

# Option 3: Force PTY
script -q /dev/null ./toolkitbox
```

## Key Commands

- `j/k` or `↑/↓` - Navigate list
- `t` - Tools tab (detected AI agents)
- `m` - MCPs tab (MCP servers)
- `s` - Skills tab
- `r` - Refresh detection
- `Space` - Toggle skill/MCP
- `q` - Quit

## Architecture

| Path | Purpose |
|------|---------|
| `src/index.tsx` | Entry point |
| `src/app.tsx` | Main TUI app |
| `src/components/` | TUI components (Header, ToolList, SkillList, etc.) |
| `src/services/` | scanner.ts (detect tools/MCPs), sync.ts (toggle), parser.ts |
| `src/hooks/` | useInventory.ts (state), useSearch.ts |
| `src/data/tools.ts` | Tool definitions (7 agents supported) |
| `src/types/` | TypeScript interfaces |

## Supported Tools

Detects: Claude Code, OpenCode, Cursor, Gemini CLI, Codex, Cline, Windsurf

Config paths (in `src/data/tools.ts`):
- Claude Code: `~/.claude/settings.json`, `~/.claude/mcp.json`
- OpenCode: `~/.config/opencode/`
- Cursor: `~/.cursor/mcp.json`
- Gemini CLI: `~/.gemini/`
- Codex: `~/.codex/`

## Development Notes

- Uses `@opentui/react` for TUI (same as OpenCode)
- React 19 with SolidJS-like signals
- Build produces ~68MB single binary
- No tests currently (add with `bun test`)

## Building

```bash
# Build for current platform
bun build src/index.tsx --compile --outfile toolkitbox

# Build for all platforms
bun run build:all

# Build specific platforms
bun run build:macos      # Apple Silicon
bun run build:macos:x64   # Intel
bun run build:linux       # Linux x64
```

## GitHub Actions CI

The repo includes `.github/workflows/` with:
- CI on push/PR
- Release builds on tag push
- Builds for macOS (arm64, x64), Linux (x64)