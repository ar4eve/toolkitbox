import { useState, useEffect, useCallback, useMemo } from "react"
import { scanTools } from "../services/scanner"
import { parseToolConfig } from "../services/parser"
import { TOOLS, expandPath } from "../data/tools"
import type { InventoryItem } from "../types"

export function useInventory() {
  const [items, setItems] = useState<InventoryItem[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const refresh = useCallback(async () => {
    setLoading(true)
    setError(null)

    try {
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
        const skills = await parseToolConfig(result.tool, content)

        for (const skill of skills) {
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

      setItems(inventory)
    } catch (e) {
      setError(e instanceof Error ? e.message : "Failed to load inventory")
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    refresh()
  }, [refresh])

  const installedItems = useMemo(
    () => items.filter((item) => item.tools.some((t) => t.enabled)),
    [items]
  )

  return {
    items,
    loading,
    error,
    refresh,
    installedItems,
  }
}