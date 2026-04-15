export interface Skill {
  id: string
  name: string
  description: string
  source: "local" | "registry"
  registry?: string
  version?: string
  enabled: boolean
}

export interface ToolConfig {
  name: string
  configPath: string
  format: "json" | "markdown"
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