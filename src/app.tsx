import { useState, useMemo } from "react"
import { useKeyboard } from "@opentui/react"
import { Header } from "./components/Header"
import { SkillList } from "./components/SkillList"
import { SearchBar } from "./components/SearchBar"
import { StatusBar } from "./components/StatusBar"
import { useInventory } from "./hooks/useInventory"
import { toggleSkill } from "./services/sync"
import type { InventoryItem } from "./types"

type Tab = "all" | "installed" | "updates"

export function App() {
  const [activeTab, setActiveTab] = useState<Tab>("all")
  const [searchQuery, setSearchQuery] = useState("")
  const [selectedIndex, setSelectedIndex] = useState(0)

  const { items, loading, error, refresh, installedItems } = useInventory()

  const filteredItems = useMemo(() => {
    let result = items

    if (activeTab === "installed") {
      result = result.filter((item) => item.tools.some((t) => t.enabled))
    }

    if (searchQuery) {
      const q = searchQuery.toLowerCase()
      result = result.filter(
        (item) =>
          item.skill.name.toLowerCase().includes(q) ||
          item.skill.description.toLowerCase().includes(q)
      )
    }

    return result
  }, [items, activeTab, searchQuery])

  useMemo(() => {
    setSelectedIndex(0)
  }, [filteredItems])

  useKeyboard((key) => {
    switch (key.name) {
      case "j":
      case "down":
        setSelectedIndex((i) => Math.min(i + 1, filteredItems.length - 1))
        break
      case "k":
      case "up":
        setSelectedIndex((i) => Math.max(i - 1, 0))
        break
      case "g":
        setSelectedIndex(0)
        break
      case "G":
        setSelectedIndex(filteredItems.length - 1)
        break
      case "r":
        refresh()
        break
      case " ":
        handleToggle()
        break
      case "q":
      case "escape":
        process.exit(0)
        break
    }
  })

  const handleToggle = async () => {
    const item = filteredItems[selectedIndex]
    if (!item || item.tools.length === 0) return

    const toolSkill = item.tools[0]
    const newEnabled = !toolSkill.enabled

    await toggleSkill(toolSkill.tool, toolSkill.skillId, newEnabled)
    refresh()
  }

  const counts = {
    all: items.length,
    installed: installedItems.length,
    updates: 0,
  }

  return (
    <box
      width="100%"
      height="100%"
      flexDirection="column"
      backgroundColor="#0a0a0f"
    >
      <box paddingX={2} paddingY={1} borderBottomColor="#1a1b26" borderBottom={1}>
        <text fg="#7aa2f7" bold>
          Toolkitbox
        </text>
        <text fg="#565f89">
          {" "}─── Manage your AI tools
        </text>
      </box>

      <box paddingX={2} paddingY={1}>
        <Header
          activeTab={activeTab}
          onTabChange={setActiveTab}
          counts={counts}
        />
      </box>

      <box flex={1} paddingX={2} overflow="hidden">
        {loading && (
          <text fg="#e0af68">Loading...</text>
        )}
        {error && (
          <text fg="#f7768e">Error: {error}</text>
        )}
        {!loading && !error && (
          <>
            {filteredItems.length === 0 ? (
              <text fg="#565f89">No skills found</text>
            ) : (
              <SkillList items={filteredItems} selectedIndex={selectedIndex} />
            )}
          </>
        )}
      </box>

      <box paddingX={2} paddingY={1} borderTopColor="#1a1b26" borderTop={1}>
        <SearchBar value={searchQuery} onChange={setSearchQuery} />
      </box>

      <box paddingX={2} paddingY={1} borderTopColor="#1a1b26" borderTop={1}>
        <StatusBar total={filteredItems.length} />
      </box>
    </box>
  )
}