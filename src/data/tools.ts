import type { ToolConfig } from "../types"

export const TOOLS: ToolConfig[] = [
  {
    name: "claude",
    configPath: "~/.claude/settings.json",
    format: "json",
  },
  {
    name: "opencode",
    configPath: "~/.opencode/skills/",
    format: "markdown",
  },
  {
    name: "cursor",
    configPath: "~/.cursor/mcp.json",
    format: "json",
  },
  {
    name: "gemini",
    configPath: "~/.gemini/skills/",
    format: "markdown",
  },
  {
    name: "codex",
    configPath: "~/.codex/skills/",
    format: "markdown",
  },
]

export function expandPath(path: string): string {
  if (path.startsWith("~")) {
    const home = process.env.HOME || process.env.USERPROFILE || ""
    return path.replace("~", home)
  }
  return path
}

export function getToolByName(name: string): ToolConfig | undefined {
  return TOOLS.find((t) => t.name === name)
}