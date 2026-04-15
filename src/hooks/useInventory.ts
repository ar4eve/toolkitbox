import { useState, useEffect, useCallback, useMemo } from "react"
import { detectAndScanTools, scanTools } from "../services/scanner"
import { parseToolConfig } from "../services/parser"
import { TOOLS, expandPath, SUPPORTED_TOOLS, type Tool } from "../data/tools"
import type { InventoryItem, MCPServer, Skill } from "../types"

interface InventoryState {
  items: InventoryItem[]
  tools: Tool[]
  mcpServers: MCPServer[]
  skills: Skill[]
  loading: boolean
  error: string | null
}

export function useInventory() {
  const [state, setState] = useState<InventoryState>({
    items: [],
    tools: [],
    mcpServers: [],
    skills: [],
    loading: false,
    error: null,
  })

  const refresh = useCallback(async () => {
    setState(s => ({ ...s, loading: true, error: null }))

    try {
      const { tools, mcpServers, skills } = await detectAndScanTools()
      
      const results = await scanTools(TOOLS)
      const inventory: InventoryItem[] = []

      for (const result of results) {
        if (!result.exists) continue

        const toolConfig = TOOLS.find((t) => t.name === result.tool)
        if (!toolConfig) continue

        const filePath = expandPath(toolConfig.configPath)
        const file = Bun.file(filePath)
        
        if (!(await file.exists())) continue
        
        const content = await file.json()
        const parsedSkills = await parseToolConfig(result.tool, content)

        for (const skill of parsedSkills) {
          const existing = inventory.find((i) => i.skill.name === skill.name)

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
                tool: result.tool,
              },
              tools: [
                {
                  tool: result.tool,
                  skillId: skill.name,
                  enabled: skill.enabled,
                },
              ],
            })
          }
        }
      }

      setState({
        items: inventory,
        tools,
        mcpServers,
        skills,
        loading: false,
        error: null,
      })
    } catch (e) {
      setState(s => ({
        ...s,
        loading: false,
        error: e instanceof Error ? e.message : "Failed to load inventory",
      }))
    }
  }, [])

  useEffect(() => {
    refresh()
  }, [refresh])

  const installedItems = useMemo(
    () => state.items.filter((item) => item.tools.some((t) => t.enabled)),
    [state.items]
  )

  const detectedToolsCount = useMemo(
    () => state.tools.filter(t => t.detected).length,
    [state.tools]
  )

  return {
    items: state.items,
    tools: state.tools,
    mcpServers: state.mcpServers,
    skills: state.skills,
    loading: state.loading,
    error: state.error,
    refresh,
    installedItems,
    detectedToolsCount,
  }
}