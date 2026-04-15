import { expandPath, SUPPORTED_TOOLS, type Tool } from "../data/tools"
import type { ScanResult, MCPServer, Skill } from "../types"

export async function detectAndScanTools(): Promise<{
  tools: Tool[]
  mcpServers: MCPServer[]
  skills: Skill[]
}> {
  const detectedTools = await detectTools()
  const mcpServers: MCPServer[] = []
  const skills: Skill[] = []

  for (const tool of detectedTools) {
    if (!tool.detected) continue

    const paths = getConfigPaths(tool)
    
    if (paths.mcp) {
      const mcpResult = await scanMcpConfig(tool.id, paths.mcp)
      mcpServers.push(...mcpResult)
    }

    if (paths.skills) {
      const skillResult = await scanSkillDirectory(paths.skills, tool.id)
      skills.push(...skillResult)
    }
  }

  return { tools: detectedTools, mcpServers, skills }
}

async function detectTools(): Promise<Tool[]> {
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

function getConfigPaths(tool: Tool): { config: string; mcp?: string; skills?: string } {
  return {
    config: expandPath(tool.configPath),
    mcp: tool.mcpPath ? expandPath(tool.mcpPath) : undefined,
    skills: tool.skillsPath ? expandPath(tool.skillsPath) : undefined,
  }
}

async function scanMcpConfig(toolId: string, mcpPath: string): Promise<MCPServer[]> {
  try {
    const file = Bun.file(mcpPath)
    if (!await file.exists()) {
      return []
    }

    const content = await file.json()
    
    if (content.mcpServers) {
      return Object.entries(content.mcpServers).map(([name, config]: [string, any]) => ({
        name,
        tool: toolId,
        command: config.command || "",
        args: config.args || [],
        enabled: config.enabled !== false,
        type: "stdio" as const,
      }))
    }
    
    if (content.servers) {
      return Object.entries(content.servers).map(([name, config]: [string, any]) => ({
        name,
        tool: toolId,
        command: config.command || "",
        args: config.args || [],
        enabled: true,
        type: "stdio" as const,
      }))
    }
    
    return []
  } catch {
    return []
  }
}

async function scanSkillDirectory(skillsPath: string, toolId: string): Promise<Skill[]> {
  try {
    const dir = Bun.file(skillsPath)
    if (!await dir.exists()) {
      return []
    }

    const files = await getSkillFiles(skillsPath)
    const skills: Skill[] = []

    for (const file of files) {
      const skill = await parseSkillFile(file, toolId)
      if (skill) {
        skills.push(skill)
      }
    }

    return skills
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

async function parseSkillFile(filePath: string, toolId: string): Promise<Skill | null> {
  try {
    const file = Bun.file(filePath)
    if (!await file.exists()) {
      return null
    }

    const content = await file.text()
    const name = extractSkillName(filePath)
    
    const descriptionMatch = content.match(/^#\s+(.+)$/m)
    const description = descriptionMatch ? descriptionMatch[1] : `Skill: ${name}`

    return {
      id: `${toolId}-${name}`,
      name,
      description: description.slice(0, 100),
      source: "local",
      enabled: true,
    }
  } catch {
    return null
  }
}

function extractSkillName(filePath: string): string {
  const parts = filePath.split("/")
  const lastPart = parts[parts.length - 1]
  return lastPart.replace(/\.md$/, "").replace(/-$/, "")
}

export async function scanTools(tools: { name: string; configPath: string; format: string }[]): Promise<ScanResult[]> {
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
        } else if (tool.format === "markdown" || tool.format === "yaml" || tool.format === "toml") {
          skills = await scanSkillDirectoryLegacy(expandedPath)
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
  if (tool === "cursor" || tool === "cline" || tool === "windsurf") {
    return content?.mcpServers ? Object.keys(content.mcpServers) : []
  }
  return []
}

async function scanSkillDirectoryLegacy(dirPath: string): Promise<string[]> {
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