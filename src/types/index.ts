export interface Skill {
  id: string
  name: string
  description: string
  source: "local" | "registry"
  registry?: string
  version?: string
  enabled: boolean
  tool?: string
}

export interface MCPServer {
  name: string
  tool: string
  command: string
  args: string[]
  enabled: boolean
  type: "stdio" | "http" | "sse"
  url?: string
}

export interface Tool {
  id: string
  name: string
  executable: string
  configPath: string
  configFormat: "json" | "toml" | "yaml" | "markdown"
  skillsPath?: string
  mcpPath?: string
  detected: boolean
  running?: boolean
}

export interface ToolConfig {
  name: string
  configPath: string
  format: "json" | "toml" | "yaml" | "markdown"
  skillsPath?: string
  mcpPath?: string
}

export interface ToolSkill {
  tool: string
  skillId: string
  enabled: boolean
  path?: string
}

export interface InventoryItem {
  skill: Skill
  tools: ToolSkill[]
}

export interface AppState {
  items: InventoryItem[]
  filteredItems: InventoryItem[]
  activeTab: "all" | "installed" | "updates"
  searchQuery: string
  selectedIndex: number
}

export interface ScanResult {
  tool: string
  skills: string[]
  exists: boolean
}

export interface ParsedSkill {
  name: string
  description: string
  enabled: boolean
}

export interface SyncResult {
  success: boolean
  tool: string
  error?: string
}

export interface ToolConfigState {
  toolId: string
  configPath: string
  currentHash: string
  previousHash: string | null
  hasDrifted: boolean
}