# Toolkitbox

TUI for managing AI skills and MCPs across multiple coding agents.

## Supported Tools

- Claude Code
- OpenCode
- Cursor
- Gemini CLI
- Codex
- Cline
- Windsurf

## Installation

### Quick Install (macOS/Linux)

```bash
# Via bun (recommended)
bun install -g toolkitbox

# Or run directly
bun run src/index.tsx
```

### From Source

```bash
# Clone the repository
git clone https://github.com/ambaragrawal/toolkitbox.git
cd toolkitbox

# Install dependencies
bun install

# Build the binary
bun build src/index.tsx --compile --outfile toolkitbox

# Run
./toolkitbox
```

### Pre-built Binaries

Download the latest release from [GitHub Releases](https://github.com/ambaragrawal/toolkitbox/releases):

```bash
# macOS (Apple Silicon)
curl -L https://github.com/ambaragrawal/toolkitbox/releases/latest/download/toolkitbox-darwin-arm64 -o toolkitbox
chmod +x toolkitbox
./toolkitbox

# macOS (Intel)
curl -L https://github.com/ambaragrawal/toolkitbox/releases/latest/download/toolkitbox-darwin-x64 -o toolkitbox
chmod +x toolkitbox
./toolkitbox

# Linux
curl -L https://github.com/ambaragrawal/toolkitbox/releases/latest/download/toolkitbox-linux-x64 -o toolkitbox
chmod +x toolkitbox
./toolkitbox
```

## Usage

### Running the App

```bash
# Via bun (recommended for development)
bun run src/index.tsx

# Or use the pre-built binary
./toolkitbox
```

### Keyboard Shortcuts

| Key | Action |
|-----|--------|
| `j` / `k` | Navigate up/down |
| `t` | Tools tab |
| `m` | MCPs tab |
| `s` | Skills tab |
| `r` | Refresh detection |
| `Space` | Toggle enable/disable |
| `q` | Quit |

## Building from Source

```bash
# Install dependencies
bun install

# Build for current platform
bun build src/index.tsx --compile --outfile toolkitbox

# Build for all platforms
bun run build:all
```

## Features

- **Tool Detection**: Auto-detects installed AI coding tools
- **MCP Server Management**: View and manage MCP servers across tools
- **Skills Discovery**: Find skills from config directories
- **Visual Status**: See which tools and MCPs are enabled

## Requirements

- Bun runtime (for development)
- Terminal with TTY support (for binary)

### Running Without TTY

If the binary shows "killed", try:

```bash
# Via bun
bun run src/index.tsx

# Force PTY
script -q /dev/null ./toolkitbox

# In tmux
tmux new -s toolkitbox -d './toolkitbox'
tmux attach -t toolkitbox
```

## License

MIT
