import type { Tool, ToolConfig } from "../types"

export const SUPPORTED_TOOLS: Tool[] = [
  {
    id: "claude",
    name: "Claude Code",
    executable: "claude",
    configPath: "~/.claude.json",
    configFormat: "json",
    skillsPath: "~/.claude/skills/",
    mcpPath: "~/.claude.json",
    detected: false,
  },
  {
    id: "opencode",
    name: "OpenCode",
    executable: "opencode",
    configPath: "~/.config/opencode/opencode.jsonc",
    configFormat: "jsonc",
    skillsPath: "~/.config/opencode/skills/",
    mcpPath: "~/.config/opencode/opencode.jsonc",
    detected: false,
  },
  {
    id: "cursor",
    name: "Cursor",
    executable: "cursor",
    configPath: "~/.cursor/mcp.json",
    configFormat: "json",
    skillsPath: "~/.cursor/skills/",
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
    mcpPath: "~/.gemini/settings.json",
    detected: false,
  },
  {
    id: "codex",
    name: "Codex",
    executable: "codex",
    configPath: "~/.codex/config.toml",
    configFormat: "toml",
    skillsPath: "~/.codex/skills/",
    mcpPath: "~/.codex/config.toml",
    detected: false,
  },
  {
    id: "cline",
    name: "Cline",
    executable: "cline",
    configPath: "~/.cline/data/settings/cline_mcp_settings.json",
    configFormat: "json",
    skillsPath: "~/.cline/skills/",
    mcpPath: "~/.cline/data/settings/cline_mcp_settings.json",
    detected: false,
  },
  {
    id: "windsurf",
    name: "Windsurf",
    executable: "windsurf",
    configPath: "~/.codeium/windsurf/mcp_config.json",
    configFormat: "json",
    skillsPath: "~/.codeium/windsurf/skills/",
    mcpPath: "~/.codeium/windsurf/mcp_config.json",
    detected: false,
  },
  {
    id: "qwen",
    name: "Qwen Code",
    executable: "qwen",
    configPath: "~/.qwen/settings.json",
    configFormat: "json",
    skillsPath: "~/.qwen/skills/",
    mcpPath: "~/.qwen/settings.json",
    detected: false,
  },
  {
    id: "continue",
    name: "Continue.dev",
    executable: "continue",
    configPath: "~/.continue/config.yaml",
    configFormat: "yaml",
    skillsPath: undefined,
    mcpPath: "~/.continue/config.yaml",
    detected: false,
  },
  {
    id: "amazonq",
    name: "Amazon Q",
    executable: "q",
    configPath: "~/.aws/amazonq/mcp.json",
    configFormat: "json",
    skillsPath: undefined,
    mcpPath: "~/.aws/amazonq/mcp.json",
    detected: false,
  },
  {
    id: "goose",
    name: "Goose",
    executable: "goose",
    configPath: "~/.config/goose/config.yaml",
    configFormat: "yaml",
    skillsPath: undefined,
    mcpPath: "~/.config/goose/config.yaml",
    detected: false,
  },
  {
    id: "trae",
    name: "Trae",
    executable: "trae",
    configPath: "~/.trae/mcp.json",
    configFormat: "json",
    skillsPath: undefined,
    mcpPath: "~/.trae/mcp.json",
    detected: false,
  },
]

export const TOOL_FALLBACK_PATHS: Record<string, { config: string[]; mcp: string[]; skills: string[] }> = {
  opencode: {
    config: ["~/.config/opencode/opencode.jsonc", "~/.config/opencode/opencode.json", "~/.opencode.json"],
    mcp: ["~/.config/opencode/opencode.jsonc", "~/.config/opencode/opencode.json", "~/.opencode.json"],
    skills: ["~/.config/opencode/skills/", "~/.opencode/skills/", "~/.agents/skills/", ".opencode/skills/", ".agents/skills/"],
  },
  claude: {
    config: ["~/.claude.json", "~/.claude/settings.json", ".mcp.json"],
    mcp: ["~/.claude.json", "~/.claude/mcp.json", ".mcp.json"],
    skills: ["~/.claude/skills/", "~/.agents/skills/", ".claude/skills/", ".agents/skills/"],
  },
  cursor: {
    config: ["~/.cursor/mcp.json", "~/.cursor/settings/mcp.json", ".cursor/mcp.json", ".mcp.json"],
    mcp: ["~/.cursor/mcp.json", "~/.cursor/settings/mcp.json", ".cursor/mcp.json", ".mcp.json"],
    skills: ["~/.cursor/skills/", "~/.agents/skills/", ".cursor/skills/", ".agents/skills/"],
  },
  gemini: {
    config: ["~/.gemini/settings.json", "~/.gemini/config.json", ".gemini/settings.json"],
    mcp: ["~/.gemini/settings.json", "~/.gemini/mcp.json", ".gemini/mcp.json"],
    skills: ["~/.gemini/skills/", "~/.agents/skills/", ".gemini/skills/", ".agents/skills/"],
  },
  codex: {
    config: ["~/.codex/config.toml", "~/.codex/config.json", ".codex/config.toml"],
    mcp: ["~/.codex/config.toml", ".mcp.json"],
    skills: ["~/.codex/skills/", "~/.agents/skills/", ".codex/skills/", ".agents/skills/"],
  },
  cline: {
    config: ["~/.cline/data/settings/cline_mcp_settings.json", ".cline/mcp.json", ".mcp.json"],
    mcp: ["~/.cline/data/settings/cline_mcp_settings.json", ".cline/mcp.json", ".mcp.json"],
    skills: ["~/.cline/skills/", ".cline/skills/", ".agents/skills/"],
  },
  windsurf: {
    config: ["~/.codeium/windsurf/mcp_config.json", ".windsurf/mcp.json", ".mcp.json"],
    mcp: ["~/.codeium/windsurf/mcp_config.json", ".windsurf/mcp.json", ".mcp.json"],
    skills: ["~/.codeium/windsurf/skills/", ".windsurf/skills/", "~/.agents/skills/", ".agents/skills/"],
  },
  qwen: {
    config: ["~/.qwen/settings.json", ".qwen/settings.json"],
    mcp: ["~/.qwen/settings.json", ".qwen/mcp.json"],
    skills: ["~/.qwen/skills/", ".qwen/skills/", "~/.agents/skills/", ".agents/skills/"],
  },
  continue: {
    config: ["~/.continue/config.yaml", "~/.continue/config.json", ".continue/config.yaml"],
    mcp: ["~/.continue/config.yaml", "~/.continue/config.json", ".continue/mcp.json"],
    skills: ["~/.agents/skills/", ".agents/skills/"],
  },
  amazonq: {
    config: ["~/.aws/amazonq/mcp.json", ".amazonq/mcp.json", ".mcp.json"],
    mcp: ["~/.aws/amazonq/mcp.json", ".amazonq/mcp.json", ".mcp.json"],
    skills: ["~/.agents/skills/", ".agents/skills/"],
  },
  goose: {
    config: ["~/.config/goose/config.yaml", "~/.goose/config.yaml", ".goose/config.yaml"],
    mcp: ["~/.config/goose/config.yaml", "~/.goose/config.yaml", ".goose/mcp.json"],
    skills: ["~/.agents/skills/", ".agents/skills/"],
  },
  trae: {
    config: ["~/.trae/mcp.json", ".trae/mcp.json", ".mcp.json"],
    mcp: ["~/.trae/mcp.json", ".trae/mcp.json", ".mcp.json"],
    skills: ["~/.agents/skills/", ".agents/skills/"],
  },
}

export const LEGACY_TOOLS: ToolConfig[] = [
  { name: "claude", configPath: "~/.claude.json", format: "json" },
  { name: "opencode", configPath: "~/.config/opencode/opencode.jsonc", format: "jsonc" },
  { name: "cursor", configPath: "~/.cursor/mcp.json", format: "json" },
  { name: "gemini", configPath: "~/.gemini/settings.json", format: "json" },
  { name: "codex", configPath: "~/.codex/config.toml", format: "toml" },
  { name: "cline", configPath: "~/.cline/data/settings/cline_mcp_settings.json", format: "json" },
  { name: "windsurf", configPath: "~/.codeium/windsurf/mcp_config.json", format: "json" },
  { name: "qwen", configPath: "~/.qwen/settings.json", format: "json" },
  { name: "continue", configPath: "~/.continue/config.yaml", format: "yaml" },
  { name: "amazonq", configPath: "~/.aws/amazonq/mcp.json", format: "json" },
  { name: "goose", configPath: "~/.config/goose/config.yaml", format: "yaml" },
  { name: "trae", configPath: "~/.trae/mcp.json", format: "json" },
]

export const TOOLS = LEGACY_TOOLS

export function expandPath(path: string): string {
  if (path.startsWith("~")) {
    const home = Bun.env.HOME || process.env.HOME || process.env.USERPROFILE || ""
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

export async function findConfigPath(toolId: string, type: "config" | "mcp" | "skills"): Promise<string | null> {
  const tool = SUPPORTED_TOOLS.find(t => t.id === toolId)
  if (!tool) return null

  const primaryPath = type === "config" ? tool.configPath 
    : type === "mcp" ? tool.mcpPath 
    : tool.skillsPath

  if (primaryPath) {
    const expanded = expandPath(primaryPath)
    if (await pathExists(expanded)) {
      return expanded
    }
  }

  const fallbacks = TOOL_FALLBACK_PATHS[toolId]?.[type] || []
  for (const path of fallbacks) {
    const expanded = expandPath(path)
    if (await pathExists(expanded)) {
      return expanded
    }
  }

  return null
}

async function pathExists(filePath: string): Promise<boolean> {
  const file = Bun.file(filePath)
  try {
    const stat = await file.stat()
    return stat.isDirectory || stat.isFile
  } catch {
    return false
  }
}

export async function findAllConfigPaths(toolId: string, type: "config" | "mcp" | "skills"): Promise<string[]> {
  const tool = SUPPORTED_TOOLS.find(t => t.id === toolId)
  if (!tool) return []

  const paths: string[] = []

  const primaryPath = type === "config" ? tool.configPath 
    : type === "mcp" ? tool.mcpPath 
    : tool.skillsPath

  if (primaryPath) {
    const expanded = expandPath(primaryPath)
    if (await pathExists(expanded)) {
      paths.push(expanded)
    }
  }

  const fallbacks = TOOL_FALLBACK_PATHS[toolId]?.[type] || []
  for (const path of fallbacks) {
    const expanded = expandPath(path)
    if (!paths.includes(expanded)) {
      if (await pathExists(expanded)) {
        paths.push(expanded)
      }
    }
  }

  return paths
}