import type { ParsedSkill } from "../types"

export async function parseToolConfig(
  tool: string,
  content: any
): Promise<ParsedSkill[]> {
  switch (tool) {
    case "claude":
      return parseClaudeSkills(content)
    case "cursor":
      return parseCursorMcp(content)
    case "opencode":
    case "gemini":
    case "codex":
      return parseSkillDirectory(content)
    default:
      return []
  }
}

function parseClaudeSkills(config: any): ParsedSkill[] {
  const skills = config?.skills || []
  return skills.map((s: any) => ({
    name: s.name || "unknown",
    description: s.description || "",
    enabled: true,
  }))
}

function parseCursorMcp(config: any): ParsedSkill[] {
  const servers = config?.mcpServers || {}
  return Object.entries(servers).map(([name, _]: [string, any]) => ({
    name,
    description: `MCP Server: ${name}`,
    enabled: true,
  }))
}

function parseSkillDirectory(_content: any): ParsedSkill[] {
  return []
}