import { expandPath } from "../data/tools"
import type { ToolConfig, ScanResult } from "../types"

export async function scanTools(tools: ToolConfig[]): Promise<ScanResult[]> {
  const results: ScanResult[] = []

  for (const tool of tools) {
    const expandedPath = expandPath(tool.configPath)

    try {
      const file = Bun.file(expandedPath)
      const exists = await file.exists()

      let skills: string[] = []

      if (exists) {
        if (tool.format === "json") {
          const content = await file.json()
          skills = extractSkillsFromJson(tool.name, content)
        } else if (tool.format === "markdown") {
          skills = await scanSkillDirectory(expandedPath)
        }
      }

      results.push({
        tool: tool.name,
        skills,
        exists,
      })
    } catch {
      results.push({
        tool: tool.name,
        skills: [],
        exists: false,
      })
    }
  }

  return results
}

function extractSkillsFromJson(tool: string, content: any): string[] {
  if (tool === "claude") {
    return content?.skills?.map((s: any) => s.name) || []
  }
  if (tool === "cursor") {
    return content?.mcpServers ? Object.keys(content.mcpServers) : []
  }
  return []
}

async function scanSkillDirectory(dirPath: string): Promise<string[]> {
  try {
    const dir = Bun.file(dirPath)
    if (!await dir.exists()) {
      return []
    }
    
    const files = await getSkillFiles(dirPath)
    return files.map((f) => extractSkillName(f))
  } catch {
    return []
  }
}

async function getSkillFiles(dirPath: string): Promise<string[]> {
  const expandedDir = expandPath(dirPath)
  const dir = Bun.file(expandedDir)
  
  if (!await dir.exists()) {
    return []
  }

  try {
    const contents = await dir.text()
    const lines = contents.split("\n").filter((line) => line.trim())
    return lines.filter((line) => line.includes(".md") || line.includes("/"))
  } catch {
    return []
  }
}

function extractSkillName(filePath: string): string {
  const parts = filePath.split("/")
  const lastPart = parts[parts.length - 1]
  return lastPart.replace(/\.md$/, "").replace(/-$/, "")
}