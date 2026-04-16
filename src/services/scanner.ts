import { expandPath, SUPPORTED_TOOLS, findConfigPath, findAllConfigPaths, type Tool } from "../data/tools"
import type { ScanResult, MCPServer, Skill, ToolConfigState } from "../types"

const configHashes = new Map<string, string>()

function hashConfig(content: any): string {
  const str = JSON.stringify(content, Object.keys(content).sort())
  let hash = 0
  for (let i = 0; i < str.length; i++) {
    const char = str.charCodeAt(i)
    hash = ((hash << 5) - hash) + char
    hash = hash & hash
  }
  return Math.abs(hash).toString(16).slice(0, 8)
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

async function readConfigContent(filePath: string, format: string): Promise<any> {
  const file = Bun.file(filePath)
  if (!await file.exists()) {
    return null
  }

  try {
    if (format === "json" || format === "jsonc") {
      const text = await file.text()
      const cleanText = format === "jsonc" ? stripJsonComments(text) : text
      return JSON.parse(cleanText)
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

export async function detectAndScanTools(): Promise<{
  tools: Tool[]
  mcpServers: MCPServer[]
  skills: Skill[]
  configStates: ToolConfigState[]
}> {
  const detectedTools = await detectTools()
  const mcpServers: MCPServer[] = []
  const skills: Skill[] = []
  const configStates: ToolConfigState[] = []

  for (const tool of detectedTools) {
    if (!tool.detected) continue

    const mcpPath = await findConfigPath(tool.id, "mcp")
    const skillsPath = await findConfigPath(tool.id, "skills")
    
    if (mcpPath) {
      const format = mcpPath.endsWith(".toml") ? "toml" 
        : mcpPath.endsWith(".yaml") || mcpPath.endsWith(".yml") ? "yaml"
        : mcpPath.endsWith(".jsonc") ? "jsonc"
        : "json"
      
      const mcpResult = await scanMcpConfig(tool.id, mcpPath, format)
      mcpServers.push(...mcpResult)
      
      const content = await readConfigContent(mcpPath, format)
      if (content) {
        const currentHash = hashConfig(content)
        const previousHash = configHashes.get(mcpPath)
        configStates.push({
          toolId: tool.id,
          configPath: mcpPath,
          currentHash,
          previousHash: previousHash || null,
          hasDrifted: previousHash !== undefined && previousHash !== currentHash,
        })
        configHashes.set(mcpPath, currentHash)
      }
    }

    if (skillsPath) {
      const skillResult = await scanSkillDirectory(skillsPath, tool.id)
      skills.push(...skillResult)
    }

    const allSkillsPaths = await findAllConfigPaths(tool.id, "skills")
    for (const skillPath of allSkillsPaths) {
      if (skillPath !== skillsPath) {
        const additionalSkills = await scanSkillDirectory(skillPath, tool.id)
        for (const skill of additionalSkills) {
          if (!skills.find(s => s.id === skill.id)) {
            skills.push(skill)
          }
        }
      }
    }
  }

  return { tools: detectedTools, mcpServers, skills, configStates }
}

export function hasConfigDrifted(toolId: string): boolean {
  const tool = SUPPORTED_TOOLS.find(t => t.id === toolId)
  if (!tool) return false
  
  const paths = getConfigPaths(tool)
  if (!paths.mcp) return false
  
  const currentHash = configHashes.get(paths.mcp)
  return currentHash !== undefined
}

export function getConfigDriftStatus(toolId: string): boolean | null {
  const tool = SUPPORTED_TOOLS.find(t => t.id === toolId)
  if (!tool) return null
  
  const paths = getConfigPaths(tool)
  if (!paths.mcp) return null
  
  return configHashes.has(paths.mcp) ? configHashes.get(paths.mcp) !== undefined : null
}

export async function detectAndScanToolsWithDrift(): Promise<{
  tools: Tool[]
  mcpServers: MCPServer[]
  skills: Skill[]
  configStates: ToolConfigState[]
  hasChanges: boolean
}> {
  const result = await detectAndScanTools()
  const hasChanges = result.configStates.some(s => s.hasDrifted)
  
  return {
    ...result,
    hasChanges,
  }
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

async function scanMcpConfig(toolId: string, mcpPath: string, format: string = "json"): Promise<MCPServer[]> {
  try {
    const content = await readConfigContent(mcpPath, format)
    if (!content) {
      return []
    }
    
    if (content.mcpServers) {
      return Object.entries(content.mcpServers).map(([name, config]: [string, any]) => ({
        name,
        tool: toolId,
        command: config.command || config.cmd || "",
        args: config.args || [],
        enabled: config.enabled !== false && config.disabled !== true,
        type: config.url || config.httpUrl ? "http" as const : "stdio" as const,
        url: config.url || config.httpUrl,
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
    
    if (content.mcp) {
      const mcpContent = content.mcp
      return Object.entries(mcpContent).map(([name, config]: [string, any]) => ({
        name,
        tool: toolId,
        command: config.command || config.cmd || "",
        args: config.args || [],
        enabled: config.enabled !== false,
        type: config.type === "remote" ? "http" as const : "stdio" as const,
        url: config.url,
      }))
    }
    
    if (content.mcp_servers) {
      return Object.entries(content.mcp_servers).map(([name, config]: [string, any]) => ({
        name,
        tool: toolId,
        command: config.command || config.cmd || "",
        args: config.args || [],
        enabled: config.enabled !== false,
        type: config.url ? "http" as const : "stdio" as const,
        url: config.url,
      }))
    }
    
    return []
  } catch {
    return []
  }
}

async function scanSkillDirectory(skillsPath: string, toolId: string): Promise<Skill[]> {
  try {
    const expandedDir = expandPath(skillsPath)
    const dir = Bun.file(expandedDir)
    
    const stat = await dir.stat()
    if (!stat.isDirectory) {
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

  try {
    const glob = new Bun.Glob(`${expandedDir}/*/SKILL.md`)
    const skillFiles = Array.from(glob.scanSync({ absolute: true }))
    return skillFiles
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
  const fileName = parts[parts.length - 1]
  
  if (fileName === "SKILL.md" || fileName.endsWith(".md")) {
    const dirName = parts[parts.length - 2]
    return dirName.replace(/-$/, "")
  }
  
  return fileName.replace(/\.md$/, "").replace(/-$/, "")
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