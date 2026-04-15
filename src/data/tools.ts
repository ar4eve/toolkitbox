import type { Tool, ToolConfig } from "../types"

export const SUPPORTED_TOOLS: Tool[] = [
  {
    id: "claude",
    name: "Claude Code",
    executable: "claude",
    configPath: "~/.claude/settings.json",
    configFormat: "json",
    skillsPath: "~/.claude/skills/",
    mcpPath: "~/.claude/mcp.json",
    detected: false,
  },
  {
    id: "opencode",
    name: "OpenCode",
    executable: "opencode",
    configPath: "~/.config/opencode/opencode.json",
    configFormat: "json",
    skillsPath: "~/.config/opencode/skills/",
    mcpPath: "~/.config/opencode/mcp.json",
    detected: false,
  },
  {
    id: "cursor",
    name: "Cursor",
    executable: "cursor",
    configPath: "~/.cursor/mcp.json",
    configFormat: "json",
    skillsPath: undefined,
    mcpPath: "~/.cursor/mcp.json",
    detected: false,
  },
  {
    id: "gemini",
    name: "Gemini CLI",
    executable: "gemini",
    configPath: "~/.gemini/settings.json",
    configFormat: "json",
    skillsPath: "~/.gemini/skills/",
    mcpPath: "~/.gemini/mcp.json",
    detected: false,
  },
  {
    id: "codex",
    name: "Codex",
    executable: "codex",
    configPath: "~/.codex/config.toml",
    configFormat: "toml",
    skillsPath: "~/.codex/skills/",
    mcpPath: "~/.codex/mcp.json",
    detected: false,
  },
  {
    id: "cline",
    name: "Cline",
    executable: "cline",
    configPath: "~/.cline/settings.json",
    configFormat: "json",
    skillsPath: undefined,
    mcpPath: "~/.cline/mcp.json",
    detected: false,
  },
  {
    id: "windsurf",
    name: "Windsurf",
    executable: "windsurf",
    configPath: "~/.windsurf/config.json",
    configFormat: "json",
    skillsPath: undefined,
    mcpPath: "~/.windsurf/mcp.json",
    detected: false,
  },
]

export const LEGACY_TOOLS: ToolConfig[] = [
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

export const TOOLS = LEGACY_TOOLS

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

export async function detectTools(): Promise<Tool[]> {
  const detected = [...SUPPORTED_TOOLS]
  
  for (const tool of detected) {
    try {
      const result = Bun.spawnSync({
        cmd: ["which", tool.executable],
        stdout: "pipe",
        stderr: "pipe",
      })
      tool.detected = result.exitCode === 0
    } catch {
      tool.detected = false
    }
  }
  
  return detected
}

export function getDetectedTools(): Tool[] {
  return SUPPORTED_TOOLS.filter(t => t.detected)
}

export function getConfigPaths(tool: Tool): { config: string; mcp?: string; skills?: string } {
  return {
    config: expandPath(tool.configPath),
    mcp: tool.mcpPath ? expandPath(tool.mcpPath) : undefined,
    skills: tool.skillsPath ? expandPath(tool.skillsPath) : undefined,
  }
}