import { expandPath, getToolByName } from "../data/tools"
import type { SyncResult } from "../types"

export async function toggleSkill(
  tool: string,
  skillName: string,
  enabled: boolean
): Promise<SyncResult> {
  try {
    const toolConfig = getToolByName(tool)
    if (!toolConfig) {
      return { success: false, tool, error: "Unknown tool" }
    }

    const filePath = expandPath(toolConfig.configPath)
    const file = Bun.file(filePath)

    if (!(await file.exists())) {
      return { success: false, tool, error: "Config not found" }
    }

    const content = await file.json()
    const updated = updateToolConfig(tool, content, skillName, enabled)

    await file.write(JSON.stringify(updated, null, 2))

    return { success: true, tool }
  } catch (error) {
    return {
      success: false,
      tool,
      error: error instanceof Error ? error.message : "Unknown error",
    }
  }
}

function updateToolConfig(
  tool: string,
  content: any,
  skillName: string,
  enabled: boolean
): any {
  if (tool === "claude") {
    const skills = content.skills || []
    const idx = skills.findIndex((s: any) => s.name === skillName)
    if (idx >= 0) {
      skills[idx].enabled = enabled
    }
    return { ...content, skills }
  }

  if (tool === "cursor") {
    const servers = content.mcpServers || {}
    if (servers[skillName]) {
      servers[skillName].enabled = enabled
    }
    return { ...content, mcpServers: servers }
  }

  return content
}

export async function syncAllTools(
  skillName: string,
  enabled: boolean
): Promise<SyncResult[]> {
  const tools = ["claude", "cursor", "opencode"]
  const results: SyncResult[] = []

  for (const tool of tools) {
    const result = await toggleSkill(tool, skillName, enabled)
    results.push(result)
  }

  return results
}