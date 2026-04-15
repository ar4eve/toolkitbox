import { expandPath, getToolByName, SUPPORTED_TOOLS, findConfigPath } from "../data/tools"
import type { SyncResult } from "../types"

function getToolFormat(filePath: string): string {
  if (filePath.endsWith(".toml")) return "toml"
  if (filePath.endsWith(".yaml") || filePath.endsWith(".yml")) return "yaml"
  if (filePath.endsWith(".jsonc")) return "jsonc"
  return "json"
}

async function readConfigFile(filePath: string, format: string): Promise<any> {
  const file = Bun.file(filePath)
  if (!await file.exists()) {
    return null
  }

  try {
    if (format === "json" || format === "jsonc") {
      const text = await file.text()
      if (format === "jsonc") {
        const cleanText = stripJsonComments(text)
        return JSON.parse(cleanText)
      }
      return JSON.parse(text)
    }
    
    if (format === "toml") {
      const { parse } = await import("smol-toml")
      const content = await file.text()
      return parse(content)
    }
    
    if (format === "yaml") {
      const yaml = await import("js-yaml")
      const content = await file.text()
      return yaml.load(content)
    }
    
    return await file.json()
  } catch (e) {
    return null
  }
}

function stripJsonComments(content: string): string {
  let result = ""
  let inString = false
  let inSingleLineComment = false
  let inMultiLineComment = false
  
  for (let i = 0; i < content.length; i++) {
    const char = content[i]
    const nextChar = content[i + 1]
    
    if (inSingleLineComment) {
      if (char === "\n") {
        inSingleLineComment = false
        result += char
      }
      continue
    }
    
    if (inMultiLineComment) {
      if (char === "*" && nextChar === "/") {
        inMultiLineComment = false
        i++
      }
      continue
    }
    
    if (char === '"' && (i === 0 || content[i-1] !== "\\")) {
      inString = !inString
    }
    
    if (!inString) {
      if (char === "/" && nextChar === "/") {
        inSingleLineComment = true
        i++
        continue
      }
      if (char === "/" && nextChar === "*") {
        inMultiLineComment = true
        i++
        continue
      }
    }
    
    result += char
  }
  
  return result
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
    const configPath = await findConfigPath(toolId, "mcp")
    if (!configPath) {
      return { success: false, tool: toolId, error: "Config not found" }
    }

    const format = getToolFormat(configPath)
    const content = await readConfigFile(configPath, format)

    if (!content) {
      return { success: false, tool: toolId, error: "Config not found" }
    }

    const updated = updateToolConfig(toolId, content, skillName, enabled)
    await writeConfigFile(configPath, format, updated)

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