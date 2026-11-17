# Toolkitbox Implementation Plan (historical)

> **Status: superseded.** This is the original 2026-04-15 design plan for the
> Bun/TypeScript/@opentui/react prototype. The project was migrated to
> Go + Bubble Tea in commit `4e2815c`; do not follow the stack or file layout
> below. The current architecture is documented in `AGENTS.md` and `SPEC.md`.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build an interactive TUI application that provides a single source of truth for managing AI skills and MCPs across Claude Code, OpenCode, Cursor, Gemini CLI, and Codex.

**Architecture:** A Bun-based CLI app using @opentui/react for the terminal UI. The app scans config directories for each AI tool, builds a unified inventory, and allows toggling/syncing skills across tools. Single binary output.

**Tech Stack:** Bun, TypeScript, @opentui/react, @opentui/core

---

## File Structure

```
toolkitbox/
├── src/
│   ├── index.tsx              # Entry point
│   ├── app.tsx                # Main app component
│   ├── components/
│   │   ├── Header.tsx        # App header with tabs
│   │   ├── SkillList.tsx     # List of skills/MCPs
│   │   ├── SkillRow.tsx      # Individual skill row
│   │   ├── SearchBar.tsx     # Fuzzy search input
│   │   └── StatusBar.tsx     # Bottom status bar
│   ├── hooks/
│   │   ├── useInventory.ts   # Inventory state management
│   │   └── useSearch.ts      # Fuzzy search logic
│   ├── services/
│   │   ├── scanner.ts        # Scan config directories
│   │   ├── parser.ts         # Parse tool-specific configs
│   │   └── sync.ts           # Write changes to tools
│   ├── types/
│   │   └── index.ts          # TypeScript types
│   └── data/
│       └── tools.ts          # Tool config paths/mappings
├── package.json
├── tsconfig.json
├── bunfig.toml
└── SPEC.md
```

---

## Tasks

### Task 1: Project Setup

**Files:**
- Create: `package.json`
- Create: `tsconfig.json`
- Create: `bunfig.toml`
- Create: `src/index.tsx`

- [ ] **Step 1: Create package.json**

```json
{
  "name": "toolkitbox",
  "version": "0.1.0",
  "type": "module",
  "scripts": {
    "dev": "bun run --watch src/index.tsx",
    "build": "bun build src/index.tsx --compile --outfile toolkitbox",
    "start": "bun run src/index.tsx"
  },
  "dependencies": {
    "@opentui/core": "^0.1.97",
    "@opentui/react": "^0.1.99",
    "react": "^19.0.0",
    "react-dom": "^19.0.0",
    "fzf": "^0.5.2"
  },
  "devDependencies": {
    "@types/react": "^19.0.0",
    "bun-types": "^1.0.0"
  }
}
```

- [ ] **Step 2: Create tsconfig.json**

```json
{
  "compilerOptions": {
    "lib": ["ESNext", "DOM"],
    "target": "ESNext",
    "module": "ESNext",
    "moduleResolution": "bundler",
    "jsx": "react-jsx",
    "jsxImportSource": "@opentui/react",
    "strict": true,
    "skipLibCheck": true,
    "types": ["bun-types"]
  },
  "include": ["src/**/*"]
}
```

- [ ] **Step 3: Create bunfig.toml**

```toml
[install]
peer = true

[install.scopes]
"@opentui" = { path = "../opentui" }
```

- [ ] **Step 4: Create src/index.tsx entry point**

```tsx
import { render } from "@opentui/react"
import { createCliRenderer } from "@opentui/core"
import { App } from "./app"

const renderer = await createCliRenderer()

render(<App />, renderer)
```

- [ ] **Step 5: Install dependencies**

```bash
bun install
```

- [ ] **Step 6: Test it runs**

```bash
bun run src/index.tsx
```
Expected: Terminal shows blank app (no errors)

- [ ] **Step 7: Commit**

```bash
git add package.json tsconfig.json bunfig.toml src/index.tsx
git commit -m "feat: project setup with OpenTUI"
```

---

### Task 2: TypeScript Types

**Files:**
- Create: `src/types/index.ts`

- [ ] **Step 1: Define types**

```typescript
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
```

- [ ] **Step 2: Commit**

```bash
git add src/types/index.ts
git commit -m "feat: add TypeScript types"
```

---

### Task 3: Tool Configuration Mapping

**Files:**
- Create: `src/data/tools.ts`

- [ ] **Step 1: Define tool configs**

```typescript
import type { ToolConfig } from "../types"

export const TOOLS: ToolConfig[] = [
  {
    name: "claude",
    configPath: "~/.claude/settings.json",
    format: "json",
  },
  {
    name: "opencode",
    configPath: "~/.opencode/skills/",
    format: "markdown",
  },
  {
    name: "cursor",
    configPath: "~/.cursor/mcp.json",
    format: "json",
  },
  {
    name: "gemini",
    configPath: "~/.gemini/skills/",
    format: "markdown",
  },
  {
    name: "codex",
    configPath: "~/.codex/skills/",
    format: "markdown",
  },
]

export function expandPath(path: string): string {
  if (path.startsWith("~")) {
    const home = process.env.HOME || process.env.USERPROFILE || ""
    return path.replace("~", home)
  }
  return path
}
```

- [ ] **Step 2: Commit**

```bash
git add src/data/tools.ts
git commit -m "feat: add tool configuration mappings"
```

---

### Task 4: Scanner Service

**Files:**
- Create: `src/services/scanner.ts`

- [ ] **Step 1: Write test for scanner**

```typescript
import { describe, it, expect } from "bun:test"
import { scanTools } from "./scanner"
import { TOOLS } from "../data/tools"

describe("scanner", () => {
  it("should scan available tools", async () => {
    const results = await scanTools(TOOLS)
    expect(results.length).toBeGreaterThan(0)
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

```bash
bun test src/services/scanner.test.ts
```
Expected: FAIL - file doesn't exist yet

- [ ] **Step 3: Implement scanner**

```typescript
import { expandPath } from "../data/tools"
import type { ToolConfig, InventoryItem } from "../types"

interface ScanResult {
  tool: string
  skills: string[]
  exists: boolean
}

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
    const dir = await Bun.file(dirPath).text()
    // For markdown directories, scan for SKILL.md files
    const files = await getSkillFiles(dirPath)
    return files.map(f => extractSkillName(f))
  } catch {
    return []
  }
}

async function getSkillFiles(dirPath: string): Promise<string[]> {
  const ls = await Bun.file(dirPath).text()
  // Simplified - would need actual directory listing
  return []
}

function extractSkillName(filePath: string): string {
  const parts = filePath.split("/")
  return parts[parts.length - 2] || parts[parts.length - 1]
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
bun test src/services/scanner.test.ts
```
Expected: PASS (or skip if no tools installed)

- [ ] **Step 5: Commit**

```bash
git add src/services/scanner.ts src/services/scanner.test.ts
git commit -m "feat: add scanner service"
```

---

### Task 5: Parser Service

**Files:**
- Create: `src/services/parser.ts`

- [ ] **Step 1: Write test for parser**

```typescript
import { describe, it, expect } from "bun:test"
import { parseToolConfig } from "./parser"

describe("parser", () => {
  it("should parse Claude config", async () => {
    const mockConfig = { skills: [{ name: "test-skill" }] }
    const result = await parseToolConfig("claude", mockConfig)
    expect(result.length).toBe(1)
    expect(result[0].name).toBe("test-skill")
  })

  it("should parse Cursor MCP config", async () => {
    const mockConfig = { 
      mcpServers: { 
        "github": { command: "npx", args: ["-y", "@modelcontextprotocol/server-github"] }
      } 
    }
    const result = await parseToolConfig("cursor", mockConfig)
    expect(result.length).toBe(1)
    expect(result[0].name).toBe("github")
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

```bash
bun test src/services/parser.test.ts
```
Expected: FAIL - file doesn't exist yet

- [ ] **Step 3: Implement parser**

```typescript
import type { Skill, ToolSkill } from "../types"

interface ParsedSkill {
  name: string
  description: string
  enabled: boolean
}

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
  // For markdown-based skills (OpenCode, Gemini, Codex)
  // Would scan SKILL.md files and parse frontmatter
  return []
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
bun test src/services/parser.test.ts
```
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add src/services/parser.ts src/services/parser.test.ts
git commit -m "feat: add parser service"
```

---

### Task 6: Sync Service

**Files:**
- Create: `src/services/sync.ts`

- [ ] **Step 1: Write test for sync**

```typescript
import { describe, it, expect, mock } from "bun:test"
import { toggleSkill } from "./sync"

describe("sync", () => {
  it("should toggle skill for tool", async () => {
    // Mock file operations
    const mockFile = {
      text: () => Promise.resolve('{"skills": []}'),
      write: mock(() => Promise.resolve()),
    }
    
    const result = await toggleSkill("claude", "test-skill", true)
    expect(result.success).toBe(true)
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

```bash
bun test src/services/sync.test.ts
```
Expected: FAIL - file doesn't exist yet

- [ ] **Step 3: Implement sync**

```typescript
import { expandPath } from "../data/tools"
import type { ToolConfig } from "../types"

interface SyncResult {
  success: boolean
  tool: string
  error?: string
}

export async function toggleSkill(
  tool: string,
  skillName: string,
  enabled: boolean
): Promise<SyncResult> {
  try {
    const toolConfig = getToolConfig(tool)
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
      error: error instanceof Error ? error.message : "Unknown error" 
    }
  }
}

function getToolConfig(tool: string): ToolConfig | undefined {
  const { TOOLS } = require("../data/tools")
  return TOOLS.find(t => t.name === tool)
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
```

- [ ] **Step 4: Run test to verify it passes**

```bash
bun test src/services/sync.test.ts
```
Expected: PASS (may need mocking adjustments)

- [ ] **Step 5: Commit**

```bash
git add src/services/sync.ts src/services/sync.test.ts
git commit -m "feat: add sync service"
```

---

### Task 7: Inventory Hook

**Files:**
- Create: `src/hooks/useInventory.ts`

- [ ] **Step 1: Write test for hook**

```typescript
import { describe, it, expect } from "bun:test"
import { useInventory } from "./useInventory"

describe("useInventory", () => {
  it("should initialize with empty inventory", () => {
    const state = useInventory()
    expect(state.items.length).toBe(0)
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

```bash
bun test src/hooks/useInventory.test.ts
```
Expected: FAIL - file doesn't exist yet

- [ ] **Step 3: Implement hook**

```typescript
import { createSignal, createMemo } from "solid-js"
import type { InventoryItem, AppState } from "../types"
import { scanTools } from "../services/scanner"
import { parseToolConfig } from "../services/parser"
import { TOOLS } from "../data/tools"

export function useInventory() {
  const [items, setItems] = createSignal<InventoryItem[]>([])
  const [loading, setLoading] = createSignal(false)
  const [error, setError] = createSignal<string | null>(null)

  async function refresh() {
    setLoading(true)
    setError(null)
    
    try {
      const results = await scanTools(TOOLS)
      const inventory: InventoryItem[] = []
      
      for (const result of results) {
        if (!result.exists) continue
        
        const toolConfig = TOOLS.find(t => t.name === result.tool)
        if (!toolConfig) continue
        
        const filePath = toolConfig.configPath.replace("~", process.env.HOME || "")
        const file = Bun.file(filePath)
        const content = await file.json()
        
        const skills = await parseToolConfig(result.tool, content)
        
        for (const skill of skills) {
          const existing = inventory.find(i => i.skill.name === skill.name)
          
          if (existing) {
            existing.tools.push({
              tool: result.tool,
              skillId: skill.name,
              enabled: skill.enabled,
            })
          } else {
            inventory.push({
              skill: {
                id: skill.name,
                name: skill.name,
                description: skill.description,
                source: "local",
                enabled: true,
              },
              tools: [{
                tool: result.tool,
                skillId: skill.name,
                enabled: skill.enabled,
              }],
            })
          }
        }
      }
      
      setItems(inventory)
    } catch (e) {
      setError(e instanceof Error ? e.message : "Failed to load inventory")
    } finally {
      setLoading(false)
    }
  }

  const installedItems = createMemo(() => 
    items().filter(item => item.tools.some(t => t.enabled))
  )

  return {
    items,
    loading,
    error,
    refresh,
    installedItems,
  }
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
bun test src/hooks/useInventory.test.ts
```
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add src/hooks/useInventory.ts src/hooks/useInventory.test.ts
git commit -m "feat: add inventory hook"
```

---

### Task 8: Search Hook

**Files:**
- Create: `src/hooks/useSearch.ts`

- [ ] **Step 1: Write test for search hook**

```typescript
import { describe, it, expect } from "bun:test"
import { useSearch } from "./useSearch"
import type { InventoryItem } from "../types"

describe("useSearch", () => {
  const mockItems: InventoryItem[] = [
    { skill: { id: "1", name: "github", description: "GitHub integration", source: "local", enabled: true }, tools: [] },
    { skill: { id: "2", name: "filesystem", description: "File operations", source: "local", enabled: true }, tools: [] },
  ]

  it("should filter by search query", () => {
    const { filteredItems, setQuery } = useSearch(mockItems)
    setQuery("git")
    expect(filteredItems().length).toBe(1)
    expect(filteredItems()[0].skill.name).toBe("github")
  })

  it("should return all items for empty query", () => {
    const { filteredItems, setQuery } = useSearch(mockItems)
    setQuery("")
    expect(filteredItems().length).toBe(2)
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

```bash
bun test src/hooks/useSearch.test.ts
```
Expected: FAIL

- [ ] **Step 3: Implement hook**

```typescript
import { createSignal, createMemo } from "solid-js"
import type { InventoryItem } from "../types"

export function useSearch(items: InventoryItem[]) {
  const [query, setQuery] = createSignal("")

  const filteredItems = createMemo(() => {
    const q = query().toLowerCase()
    if (!q) return items
    
    return items.filter(item => 
      item.skill.name.toLowerCase().includes(q) ||
      item.skill.description.toLowerCase().includes(q)
    )
  })

  return {
    query,
    setQuery,
    filteredItems,
  }
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
bun test src/hooks/useSearch.test.ts
```
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add src/hooks/useSearch.ts src/hooks/useSearch.test.ts
git commit -m "feat: add search hook"
```

---

### Task 9: TUI Components

**Files:**
- Create: `src/components/Header.tsx`
- Create: `src/components/SkillList.tsx`
- Create: `src/components/SkillRow.tsx`
- Create: `src/components/SearchBar.tsx`
- Create: `src/components/StatusBar.tsx`

- [ ] **Step 1: Create Header component**

```tsx
import { createSignal } from "solid-js"

type Tab = "all" | "installed" | "updates"

interface HeaderProps {
  activeTab: Tab
  onTabChange: (tab: Tab) => void
}

export function Header(props: HeaderProps) {
  return (
    <box flexDirection="row" gap={2}>
      <text 
        fg={props.activeTab === "all" ? "#7aa2f7" : "#565f89"}
        onClick={() => props.onTabChange("all")}
      >
        [All]
      </text>
      <text 
        fg={props.activeTab === "installed" ? "#7aa2f7" : "#565f89"}
        onClick={() => props.onTabChange("installed")}
      >
        [Installed]
      </text>
      <text 
        fg={props.activeTab === "updates" ? "#7aa2f7" : "#565f89"}
        onClick={() => props.onTabChange("updates")}
      >
        [Updates]
      </text>
    </box>
  )
}
```

- [ ] **Step 2: Create SkillRow component**

```tsx
import type { InventoryItem } from "../types"

interface SkillRowProps {
  item: InventoryItem
  selected: boolean
  onToggle: (tool: string) => void
}

export function SkillRow(props: SkillRowProps) {
  const bg = () => props.selected ? "#1a1b26" : "transparent"
  const fg = () => props.selected ? "#7aa2f7" : "#c0caf5"
  
  const enabledTools = () => 
    props.item.tools.filter(t => t.enabled).map(t => t.tool).join(", ")

  return (
    <box 
      flexDirection="row" 
      alignItems="center"
      paddingX={1}
      backgroundColor={bg()}
      onClick={() => {}}
    >
      <text width={30} fg={fg()}>
        {props.item.skill.name}
      </text>
      <text width={40} fg="#565f89">
        {props.item.skill.description}
      </text>
      <text fg="#9ece6a">
        {enabledTools() || "—"}
      </text>
    </box>
  )
}
```

- [ ] **Step 3: Create SkillList component**

```tsx
import { For } from "solid-js"
import type { InventoryItem } from "../types"
import { SkillRow } from "./SkillRow"

interface SkillListProps {
  items: InventoryItem[]
  selectedIndex: number
  onSelect: (index: number) => void
  onToggle: (item: InventoryItem, tool: string) => void
}

export function SkillList(props: SkillListProps) {
  return (
    <box flexDirection="column">
      <For each={props.items}>
        {(item, index) => (
          <SkillRow 
            item={item}
            selected={index() === props.selectedIndex}
            onToggle={(tool) => props.onToggle(item, tool)}
          />
        )}
      </For>
    </box>
  )
}
```

- [ ] **Step 4: Create SearchBar component**

```tsx
import { createSignal } from "solid-js"

interface SearchBarProps {
  value: string
  onChange: (value: string) => void
}

export function SearchBar(props: SearchBarProps) {
  return (
    <box flexDirection="row" alignItems="center" gap={1}>
      <text fg="#565f89">/</text>
      <input
        value={props.value}
        onChange={(e) => props.onChange(e.target.value)}
        placeholder="Search skills..."
        backgroundColor="transparent"
        foregroundColor="#c0caf5"
      />
    </box>
  )
}
```

- [ ] **Step 5: Create StatusBar component**

```tsx
interface StatusBarProps {
  total: number
  selectedIndex: number
}

export function StatusBar(props: StatusBarProps) {
  return (
    <box flexDirection="row" justifyContent="space-between" paddingX={1}>
      <text fg="#565f89">
        {props.total} skills
      </text>
      <text fg="#565f89">
        [Space]Toggle [j/k]Navigate [r]Refresh [q]Quit
      </text>
    </box>
  )
}
```

- [ ] **Step 6: Commit**

```bash
git add src/components/Header.tsx src/components/SkillList.tsx src/components/SkillRow.tsx src/components/SearchBar.tsx src/components/StatusBar.tsx
git commit -m "feat: add TUI components"
```

---

### Task 10: Main App Component

**Files:**
- Create: `src/app.tsx`

- [ ] **Step 1: Create main app**

```tsx
import { createSignal, onMount, Show, For } from "solid-js"
import { box, text } from "@opentui/react"
import { Header } from "./components/Header"
import { SkillList } from "./components/SkillList"
import { SearchBar } from "./components/SearchBar"
import { StatusBar } from "./components/StatusBar"
import { useInventory } from "./hooks/useInventory"
import type { InventoryItem } from "./types"

type Tab = "all" | "installed" | "updates"

export function App() {
  const [activeTab, setActiveTab] = createSignal<Tab>("all")
  const [searchQuery, setSearchQuery] = createSignal("")
  const [selectedIndex, setSelectedIndex] = createSignal(0)
  
  const { items, loading, error, refresh } = useInventory()

  onMount(() => {
    refresh()
  })

  const filteredItems = () => {
    let result = items()
    
    if (activeTab() === "installed") {
      result = result.filter(item => item.tools.some(t => t.enabled))
    }
    
    const query = searchQuery().toLowerCase()
    if (query) {
      result = result.filter(item => 
        item.skill.name.toLowerCase().includes(query) ||
        item.skill.description.toLowerCase().includes(query)
      )
    }
    
    return result
  }

  const handleKeyDown = (key: string) => {
    const itemsList = filteredItems()
    
    switch (key) {
      case "j":
      case "down":
        setSelectedIndex(i => Math.min(i + 1, itemsList.length - 1))
        break
      case "k":
      case "up":
        setSelectedIndex(i => Math.max(i - 1, 0))
        break
      case "g":
        setSelectedIndex(0)
        break
      case "G":
        setSelectedIndex(itemsList.length - 1)
        break
      case "r":
        refresh()
        break
      case "q":
      case "escape":
        process.exit(0)
        break
    }
  }

  return (
    <box 
      width="100%" 
      height="100%" 
      flexDirection="column"
      backgroundColor="#0a0a0f"
    >
      {/* Header */}
      <box paddingX={2} paddingY={1} borderBottomColor="#1a1b26" borderBottom={1}>
        <text fg="#7aa2f7" bold>Toolkitbox</text>
        <text fg="#565f89"> ─── Manage your AI tools</text>
      </box>

      {/* Tabs */}
      <box paddingX={2} paddingY={1}>
        <Header activeTab={activeTab()} onTabChange={setActiveTab} />
      </box>

      {/* Content */}
      <box flex={1} paddingX={2} overflow="hidden">
        <Show when={loading()}>
          <text fg="#e0af68">Loading...</text>
        </Show>
        <Show when={error()}>
          <text fg="#f7768e">Error: {error()}</text>
        </Show>
        <Show when={!loading() && !error()}>
          <SkillList 
            items={filteredItems()}
            selectedIndex={selectedIndex()}
            onSelect={setSelectedIndex}
            onToggle={() => {}}
          />
        </Show>
      </box>

      {/* Search */}
      <box paddingX={2} paddingY={1} borderTopColor="#1a1b26" borderTop={1}>
        <SearchBar value={searchQuery()} onChange={setSearchQuery} />
      </box>

      {/* Status */}
      <box paddingX={2} paddingY={1} borderTopColor="#1a1b26" borderTop={1}>
        <StatusBar total={filteredItems().length} selectedIndex={selectedIndex()} />
      </box>
    </box>
  )
}
```

- [ ] **Step 2: Test the app**

```bash
bun run src/index.tsx
```

- [ ] **Step 3: Commit**

```bash
git add src/app.tsx
git commit -m "feat: add main app component"
```

---

### Task 11: Build Binary

**Files:**
- Modify: `package.json`

- [ ] **Step 1: Update build script**

```json
{
  "scripts": {
    "build": "bun build src/index.tsx --compile --outfile toolkitbox",
    "build:macos": "bun build src/index.tsx --compile --outfile toolkitbox-macos --target=bun-darwin-arm64",
    "build:linux": "bun build src/index.tsx --compile --outfile toolkitbox-linux --target=bun-linux-x64"
  }
}
```

- [ ] **Step 2: Build binary**

```bash
bun run build
```

- [ ] **Step 3: Test binary**

```bash
./toolkitbox
```

- [ ] **Step 4: Commit**

```bash
git add package.json
git commit -m "feat: add build scripts"
```

---

## Plan Complete

**Next step:** Choose execution approach:

**1. Subagent-Driven (recommended)** - I dispatch fresh subagents per task, fast iteration

**2. Inline Execution** - Execute tasks in this session

Which approach?