import { expandPath, getToolByName, SUPPORTED_TOOLS } from "../data/tools"
import type { SyncResult } from "../types"

function getToolConfigPath(toolId: string): string | undefined {
  const tool = SUPPORTED_TOOLS.find(t => t.id === toolId)
  return tool?.configPath
}

function getToolFormat(toolId: string): string {
  const tool = SUPPORTED_TOOLS.find(t => t.id === toolId)
  return tool?.configFormat || "json"
}

async function readConfigFile(filePath: string, format: string): Promise<any> {
  const file = Bun.file(filePath)
  if (!await file.exists()) {
    return null
  }

  if (format === "json") {
    return await file.json()
  }
  
  if (format === "toml") {
    const { parse, stringify } = await import("smol-toml")
    const content = await file.text()
    return parse(content)
  }
  
  if (format === "yaml") {
    const yaml = await import("js-yaml")
    const content = await file.text()
    return yaml.load(content)
  }
  
  return await file.json()
}

async function writeConfigFile(filePath: string, format: string, content: any): Promise<void> {
  let output: string
  
  if (format === "json") {
    output = JSON.stringify(content, null, 2)
  } else if (format === "toml") {
    const { stringify } = await import("smol-toml")
    output = stringify(content)
  } else if (format === "yaml") {
    const yaml = await import("js-yaml")
    output = yaml.dump(content, { indent: 2 })
  } else {
    output = JSON.stringify(content, null, 2)
  }
  
  const file = Bun.file(filePath)
  await file.write(output)
}

export async function toggleSkill(
  toolId: string,
  skillName: string,
  enabled: boolean
): Promise<SyncResult> {
  try {
    const configPath = getToolConfigPath(toolId)
    if (!configPath) {
      return { success: false, tool: toolId, error: "Unknown tool" }
    }

    const filePath = expandPath(configPath)
    const format = getToolFormat(toolId)
    const content = await readConfigFile(filePath, format)

    if (!content) {
      return { success: false, tool: toolId, error: "Config not found" }
    }

    const updated = updateToolConfig(toolId, content, skillName, enabled)
    await writeConfigFile(filePath, format, updated)

    return { success: true, tool: toolId }
  } catch (error) {
    return {
      success: false,
      tool: toolId,
      error: error instanceof Error ? error.message : "Unknown error",
    }
  }
}

export async function toggleMcpServer(
  toolId: string,
  serverName: string,
  enabled: boolean
): Promise<SyncResult> {
  return toggleSkill(toolId, serverName, enabled)
}

function updateToolConfig(
  toolId: string,
  content: any,
  name: string,
  enabled: boolean
): any {
  switch (toolId) {
    case "claude": {
      const enabledServers = content.enabledMcpjsonServers || []
      const disabledServers = content.disabledMcpjsonServers || []
      
      if (enabled) {
        return {
          ...content,
          enabledMcpjsonServers: [...enabledServers.filter((s: string) => s !== name), name],
          disabledMcpjsonServers: disabledServers.filter((s: string) => s !== name),
        }
      } else {
        return {
          ...content,
          enabledMcpjsonServers: enabledServers.filter((s: string) => s !== name),
          disabledMcpjsonServers: [...disabledServers.filter((s: string) => s !== name), name],
        }
      }
    }

    case "opencode": {
      const mcp = content.mcp || {}
      if (mcp[name]) {
        mcp[name] = { ...mcp[name], enabled }
      }
      return { ...content, mcp }
    }

    case "cursor":
    case "cline":
    case "windsurf":
    case "qwen":
    case "amazonq":
    case "trae": {
      const servers = content.mcpServers || {}
      if (servers[name]) {
        servers[name] = { ...servers[name], disabled: !enabled }
      }
      return { ...content, mcpServers: servers }
    }

    case "gemini": {
      const servers = content.mcpServers || {}
      if (servers[name]) {
        servers[name] = { ...servers[name], enabled }
      }
      return { ...content, mcpServers: servers }
    }

    case "codex": {
      const servers = content.mcp_servers || content["mcp_servers"] || {}
      if (servers[name]) {
        servers[name] = { ...servers[name], enabled }
      }
      return { ...content, mcp_servers: servers }
    }

    case "continue":
    case "goose": {
      const servers = content.mcpServers || content.mcp_servers || {}
      if (servers[name]) {
        servers[name] = { ...servers[name], enabled }
      }
      return { ...content, mcpServers: servers }
    }

    default:
      return content
  }
}

export async function syncAllTools(
  skillName: string,
  enabled: boolean
): Promise<SyncResult[]> {
  const toolIds = SUPPORTED_TOOLS.map(t => t.id)
  const results: SyncResult[] = []

  for (const toolId of toolIds) {
    const result = await toggleSkill(toolId, skillName, enabled)
    results.push(result)
  }

  return results
}

export async function bulkToggleMcpServers(
  toolId: string,
  serverNames: string[],
  enabled: boolean
): Promise<SyncResult[]> {
  const results: SyncResult[] = []

  for (const serverName of serverNames) {
    const result = await toggleMcpServer(toolId, serverName, enabled)
    results.push(result)
  }

  return results
}