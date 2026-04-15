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
- **Tools Used:** Claude Code, OpenCode, Cursor, Gemini CLI, Codex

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

## 4. Supported Tools

| Priority | Tool | Config Location | Format |
|----------|------|-----------------|--------|
| 1 | Claude Code | `~/.claude/settings.json` | JSON |
| 1 | OpenCode | `~/.opencode/skills/` | SKILL.md |
| 1 | Cursor | `~/.cursor/mcp.json` | JSON |
| 2 | Gemini CLI | skill files | SKILL.md |
| 2 | Codex | `~/.codex/` | SKILL.md |

---

## 5. Technology Stack

| Component | Technology |
|-----------|------------|
| Runtime | Bun |
| TUI Framework | @opentui/react |
| Language | TypeScript |
| Build | Single binary |

---

## 6. UI Layout

```
┌─────────────────────────────────────────────────────────┐
│ Toolkitbox ─────────────────────────────── [?]Help    │
├─────────────────────────────────────────────────────────┤
│ [All] [Installed] [Updates]                             │
├─────────────────────────────────────────────────────────┤
│ ○ mcp-server-github    │ Claude ✓ │ Cursor ○ │          │
│ ✓ mcp-filesystem      │ Claude ✓ │ OpenCode ✓│          │
├─────────────────────────────────────────────────────────┤
│ / Search ──── [Space]Toggle [A]All [Enter]Details       │
└─────────────────────────────────────────────────────────┘
```

### Keybindings
- `j`/`k` - Move up/down
- `Space` - Toggle enable/disable
- `/` - Search
- `r` - Refresh
- `q` - Quit

---

## 7. Name

**toolkitbox** — a central place for your AI tools