import { useState, useEffect, useCallback, useMemo } from "react"
import { detectAndScanTools } from "../services/scanner"
import { type Tool } from "../data/tools"
import type { InventoryItem, MCPServer, Skill, ToolConfigState } from "../types"

interface InventoryState {
  items: InventoryItem[]
  tools: Tool[]
  mcpServers: MCPServer[]
  skills: Skill[]
  configStates: ToolConfigState[]
  loading: boolean
  error: string | null
}

export function useInventory() {
  const [state, setState] = useState<InventoryState>({
    items: [],
    tools: [],
    mcpServers: [],
    skills: [],
    configStates: [],
    loading: false,
    error: null,
  })

  const refresh = useCallback(async () => {
    setState(s => ({ ...s, loading: true, error: null }))

    try {
      const result = await detectAndScanTools()
      const { tools, mcpServers, skills, configStates } = result
      
      const inventory: InventoryItem[] = []
      
      for (const server of mcpServers) {
        const existing = inventory.find((i) => i.skill.name === server.name)
        
        if (existing) {
          existing.tools.push({
            tool: server.tool,
            skillId: server.name,
            enabled: server.enabled,
          })
        } else {
          inventory.push({
            skill: {
              id: `${server.tool}-${server.name}`,
              name: server.name,
              description: server.command ? `MCP: ${server.command} ${server.args?.join(" ")}` : "MCP Server",
              source: "local",
              enabled: server.enabled,
              tool: server.tool,
            },
            tools: [
              {
                tool: server.tool,
                skillId: server.name,
                enabled: server.enabled,
              },
            ],
          })
        }
      }
      
      for (const skill of skills) {
        const existing = inventory.find((i) => i.skill.name === skill.name && i.skill.source === skill.source)
        
        if (existing) {
          if (!existing.tools.find(t => t.tool === skill.tool)) {
            existing.tools.push({
              tool: skill.tool!,
              skillId: skill.name,
              enabled: skill.enabled,
            })
          }
        } else {
          inventory.push({
            skill: {
              id: skill.id,
              name: skill.name,
              description: skill.description,
              source: skill.source,
              enabled: skill.enabled,
              tool: skill.tool,
            },
            tools: [
              {
                tool: skill.tool!,
                skillId: skill.name,
                enabled: skill.enabled,
              },
            ],
          })
        }
      }

      setState({
        items: inventory,
        tools,
        mcpServers,
        skills,
        configStates,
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

  const hasConfigChanges = useMemo(
    () => state.configStates.some(s => s.hasDrifted),
    [state.configStates]
  )

  const driftedTools = useMemo(
    () => state.configStates.filter(s => s.hasDrifted).map(s => s.toolId),
    [state.configStates]
  )

  return {
    items: state.items,
    tools: state.tools,
    mcpServers: state.mcpServers,
    skills: state.skills,
    configStates: state.configStates,
    loading: state.loading,
    error: state.error,
    refresh,
    installedItems,
    detectedToolsCount,
    hasConfigChanges,
    driftedTools,
  }
}