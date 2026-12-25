# Toolkitbox - Design Document

**Project:** MCP Skills Manager  
**Date:** 2026-04-15  
**Status:** Approved

---

## 1. Project Overview

**Project Name:** Toolkitbox

**Core Problem:** Developers use multiple AI coding tools (Claude Code, OpenCode, Cursor, Gemini CLI, Codex) and must separately manage skills and MCP servers for each. No unified solution exists for solo developers to manage, discover, and sync these across tools.

**Proposed Solution:** An interactive TUI application that provides a single source of truth for managing AI skills and MCPs across all AI tool providers—discover once, use everywhere.

---

## 2. Target Audience

- **Primary:** Solo developers managing multiple AI coding assistants
- **Tools Used:** Claude Code, OpenCode, Cursor, Gemini CLI, Codex, Cline, Windsurf, Qwen Code, Continue.dev, Amazon Q, Goose, Trae, Zed, Crush, Kilo Code, Roo Code, Copilot CLI (17 tools)

---

## 3. Core Features

### 3.1 Inventory Management
- Scan and discover all installed skills and MCPs across AI tools
- Build unified inventory view showing:
  - Skill/MCP name
  - Source registry
  - Enabled/disabled status per tool
  - Version information
  - Last updated timestamp

### 3.2 Enable/Disable Controls
- Toggle individual skills/MCPs for specific AI tools
- Bulk enable/disable operations
- Visual toggle indicators

### 3.3 One-Click Sync
- Push configuration to multiple AI tools simultaneously
- Project presets (dev vs prod MCP configs)

### 3.4 Discovery & Search
- Fuzzy search across all skills/MCPs
- Filter by tool, registry, enabled status

### 3.5 Version Management
- Pin specific versions
- Drift detection - alert when configs change

---

## 4. Supported Tools (17)

| Priority | Tool | Config Location | Format |
|----------|------|-----------------|--------|
| 1 | Claude Code | `~/.claude.json` (fallback `~/.claude/settings.json`) | JSON |
| 1 | OpenCode | `~/.config/opencode/opencode.json` (fallback `opencode.jsonc`) | JSON |
| 1 | Cursor | `~/.cursor/mcp.json` | JSON |
| 1 | Gemini CLI | `~/.gemini/settings.json` | JSON |
| 1 | Codex | `~/.codex/config.toml` | TOML |
| 2 | Cline | `~/.cline/data/settings/cline_mcp_settings.json` | JSON |
| 2 | Windsurf | `~/.codeium/windsurf/mcp_config.json` | JSON |
| 2 | Qwen Code | `~/.qwen/settings.json` | JSON |
| 2 | Continue.dev | `~/.continue/config.yaml` | YAML |
| 2 | Amazon Q | `~/.aws/amazonq/mcp.json` | JSON |
| 2 | Goose | `~/.config/goose/config.yaml` | YAML |
| 2 | Trae | `~/.trae/mcp.json` | JSON |
| 2 | Zed | `~/.config/zed/settings.json` | JSON |
| 2 | Crush | `~/.config/crush/crush.json` | JSON |
| 2 | Kilo Code | `~/.config/kilo/kilo.json` | JSON |
| 2 | Roo Code | `~/.config/Code/.../mcp_settings.json` | JSON |
| 2 | Copilot CLI | `~/.copilot/mcp-config.json` | JSON |

> Historical note (2026-04-15): original spec listed 5 tools on Bun/TypeScript/@opentui/react (see §5). Migrated to Go/Bubble Tea in `4e2815c`; expanded to 17 by `c37794f`.

---

## 5. Technology Stack

| Component | Technology |
|-----------|------------|
| Runtime | Go 1.26 (see `go.mod`) |
| TUI Framework | Bubble Tea v2 + Lip Gloss v2 (charm.land) |
| Language | Go |
| Build | Single binary (`go build`) |
| Config Formats | JSON/JSONC + YAML (gopkg.in/yaml.v3, node editing) + TOML (pelletier/go-toml/v2) |

---

## 6. UI Layout (current, Go/Bubble Tea)

```
┌─────────────────────────────────────────────────────────┐
│ ◆ toolkitbox                         3/17 tools · 5 mcp │
├─────────────────────────────────────────────────────────┤
│  Tools 12   MCPs 9   Skills 87                          │
├─────────────────────────────────────────────────────────┤
│ ┌─ AI Coding Tools ──────────────── 2-9 of 17 ─────────┐│
│ │ ● Claude Code              2/2 mcp · 1 skills · …    ││
│ │ ○ Amazon Q                 not installed              ││
│ └───────────────────────────────────────────────────────┘│
│ ✔ Enabled mcp-server-github (claude)                    │
│  ↑↓ move · space toggle · / find · a all · u undo · …  │
└─────────────────────────────────────────────────────────┘
```
Exact line accounting: header(1)+tabs(1)+search?(1)+panel(fill)+status(1)+footer(1); `views.go:29` `panelRows()=height-chrome-2`; selected row full-width `SelRow`.

### Keybindings (current)
- `j/k` or `↑/↓` — Navigate; `g/G` top/bottom; `t/m/s` Tabs
- `Space` — Toggle (Y confirm); `a` — Toggle ALL listed MCPs (MCPs tab); `u` — Undo
- `/` — Search (live, backspace/esc); `r` — Refresh; `?` — Help; `q` — Quit

---

## 7. Name

**toolkitbox** — a central place for your AI tools