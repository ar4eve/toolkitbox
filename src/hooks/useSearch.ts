import { useState, useMemo } from "react"
import type { InventoryItem } from "../types"

export function useSearch(initialItems: InventoryItem[]) {
  const [query, setQuery] = useState("")

  const filteredItems = useMemo(() => {
    if (!query.trim()) return initialItems
    
    const q = query.toLowerCase()
    return initialItems.filter(
      (item) =>
        item.skill.name.toLowerCase().includes(q) ||
        item.skill.description.toLowerCase().includes(q)
    )
  }, [initialItems, query])

  return {
    query,
    setQuery,
    filteredItems,
  }
}