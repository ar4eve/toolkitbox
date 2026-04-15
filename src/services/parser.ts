import type { ParsedSkill } from "../types"

export async function parseToolConfig(
  tool: string,
  content: any
): Promise<ParsedSkill[]> {
  if (!content) {
    return []
  }

  switch (tool) {
    case "claude":
      return parseClaudeConfig(content)
    case "cursor":
    case "cline":
    case "windsurf":
    case "qwen":
    case "amazonq":
    case "trae":
      return parseMcpServersConfig(content)
    case "opencode":
      return parseOpenCodeConfig(content)
    case "gemini":
      return parseGeminiConfig(content)
    case "codex":
      return parseCodexConfig(content)
    case "continue":
    case "goose":
      return parseMcpServersConfig(content)
    default:
      return []
  }
}

function parseClaudeConfig(config: any): ParsedSkill[] {
  const result: ParsedSkill[] = []
  
  const mcpServers = config?.mcpServers || {}
  const enabledMcp = config?.enabledMcpjsonServers || []
  const disabledMcp = config?.disabledMcpjsonServers || []
  
  for (const [name, conf] of Object.entries(mcpServers)) {
    const c = conf as any
    const isExplicitlyEnabled = c.enabled === true
    const isExplicitlyDisabled = c.disabled === true || c.enabled === false
    
    let enabled = true
    if (isExplicitlyDisabled) {
      enabled = false
    } else if (isExplicitlyEnabled) {
      enabled = true
    } else if (disabledMcp.includes(name)) {
      enabled = false
    } else if (enabledMcp.includes(name)) {
      enabled = true
    }
    
    result.push({
      name,
      description: c.command ? `MCP: ${c.command} ${c.args?.join(" ")}` : "MCP Server",
      enabled,
    })
  }

  return result
}

function parseMcpServersConfig(config: any): ParsedSkill[] {
  const servers = config?.mcpServers || config?.mcp_servers || {}
  return Object.entries(servers).map(([name, conf]: [string, any]) => ({
    name,
    description: conf.command ? `MCP: ${conf.command} ${conf.args?.join(" ")}` : "MCP Server",
    enabled: conf.disabled !== true && conf.enabled !== false,
  }))
}

function parseOpenCodeConfig(config: any): ParsedSkill[] {
  const result: ParsedSkill[] = []
  
  const mcp = config?.mcp || {}
  for (const [name, conf] of Object.entries(mcp)) {
    const c = conf as any
    result.push({
      name,
      description: c.type === "remote" ? `Remote MCP: ${c.url}` : `MCP: ${c.command}`,
      enabled: c.enabled !== false,
    })
  }

  return result
}

function parseGeminiConfig(config: any): ParsedSkill[] {
  const servers = config?.mcpServers || {}
  return Object.entries(servers).map(([name, conf]: [string, any]) => ({
    name,
    description: conf.command ? `MCP: ${conf.command}` : "MCP Server",
    enabled: conf.enabled !== false,
  }))
}

function parseCodexConfig(config: any): ParsedSkill[] {
  const servers = config?.mcp_servers || config?.["mcp_servers"] || {}
  return Object.entries(servers).map(([name, conf]: [string, any]) => ({
    name,
    description: conf.command ? `MCP: ${conf.command}` : "MCP Server",
    enabled: conf.enabled !== false,
  }))
}