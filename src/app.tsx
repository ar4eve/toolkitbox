import { useState, useMemo, useEffect, useCallback, useRef } from "react"
import { useKeyboard } from "@opentui/react"
import { Header } from "./components/Header"
import { SkillList } from "./components/SkillList"
import { ToolList } from "./components/ToolList"
import { MCPServerList } from "./components/MCPServerList"
import { SearchBar } from "./components/SearchBar"
import { StatusBar } from "./components/StatusBar"
import { ConfirmDialog } from "./components/ConfirmDialog"
import { useInventory } from "./hooks/useInventory"
import { toggleMcpServer, toggleSkill } from "./services/sync"

type Tab = "tools" | "skills" | "mcps" | "all" | "installed"

export function App() {
  const [activeTab, setActiveTab] = useState<Tab>("tools")
  const [searchQuery, setSearchQuery] = useState("")
  const [selectedIndex, setSelectedIndex] = useState(0)
  const [confirmAction, setConfirmAction] = useState<{
    type: "toggle" | "bulk"
    tool: string
    name: string
    enabled: boolean
    callback: () => void
  } | null>(null)
  const listScrollRef = useRef(0)

  const { 
    items, 
    tools, 
    mcpServers, 
    skills, 
    loading, 
    error, 
    refresh, 
    installedItems,
    detectedToolsCount 
  } = useInventory()

  const filteredTools = useMemo(() => {
    if (!searchQuery) return tools
    const q = searchQuery.toLowerCase()
    return tools.filter(t => 
      t.name.toLowerCase().includes(q) || 
      t.executable.toLowerCase().includes(q)
    )
  }, [tools, searchQuery])

  const filteredMcpServers = useMemo(() => {
    if (!searchQuery) return mcpServers
    const q = searchQuery.toLowerCase()
    return mcpServers.filter(m => 
      m.name.toLowerCase().includes(q) || 
      m.tool.toLowerCase().includes(q)
    )
  }, [mcpServers, searchQuery])

  const filteredSkills = useMemo(() => {
    if (!searchQuery) return skills
    const q = searchQuery.toLowerCase()
    return skills.filter(s => 
      s.name.toLowerCase().includes(q) || 
      s.description.toLowerCase().includes(q)
    )
  }, [skills, searchQuery])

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

  const currentListLength = useMemo(() => {
    switch (activeTab) {
      case "tools": return filteredTools.length
      case "mcps": return filteredMcpServers.length
      case "skills": return filteredSkills.length
      default: return filteredItems.length
    }
  }, [activeTab, filteredTools, filteredMcpServers, filteredSkills, filteredItems])

  useEffect(() => {
    setSelectedIndex(0)
    listScrollRef.current = 0
  }, [activeTab, searchQuery])

  const handleKeyDown = useCallback((key: { name: string; ctrl?: boolean; meta?: boolean }) => {
    if (confirmAction) {
      if (key.name === "y" || key.name === "enter") {
        confirmAction.callback()
        setConfirmAction(null)
      } else if (key.name === "n" || key.name === "escape") {
        setConfirmAction(null)
      }
      return
    }

    const length = currentListLength
    if (length === 0) return
    
    switch (key.name) {
      case "j":
      case "down":
        setSelectedIndex((i) => Math.min(i + 1, length - 1))
        break
      case "k":
      case "up":
        setSelectedIndex((i) => Math.max(i - 1, 0))
        break
      case "g":
        if (key.ctrl || key.meta) {
          setSelectedIndex(0)
        } else {
          const isFirstPress = listScrollRef.current === 0
          setSelectedIndex(0)
          if (!isFirstPress) {
            listScrollRef.current = -1
          }
        }
        break
      case "G":
        setSelectedIndex(Math.max(0, length - 1))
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
      case "t":
        setActiveTab("tools")
        break
      case "s":
        setActiveTab(activeTab === "skills" ? "tools" : "skills")
        break
      case "m":
        setActiveTab(activeTab === "mcps" ? "tools" : "mcps")
        break
      case "a":
        handleBulkToggle()
        break
    }
  }, [confirmAction, currentListLength, activeTab, refresh])

  useKeyboard(handleKeyDown)

  const handleToggle = async () => {
    if (activeTab === "mcps") {
      const server = filteredMcpServers[selectedIndex]
      if (!server) return

      const newEnabled = !server.enabled
      setConfirmAction({
        type: "toggle",
        tool: server.tool,
        name: server.name,
        enabled: newEnabled,
        callback: async () => {
          await toggleMcpServer(server.tool, server.name, newEnabled)
          refresh()
        },
      })
    } else if (activeTab === "skills" || activeTab === "all" || activeTab === "installed") {
      const item = filteredItems[selectedIndex]
      if (!item || item.tools.length === 0) return

      const toolSkill = item.tools[0]
      const newEnabled = !toolSkill.enabled

      setConfirmAction({
        type: "toggle",
        tool: toolSkill.tool,
        name: toolSkill.skillId,
        enabled: newEnabled,
        callback: async () => {
          await toggleSkill(toolSkill.tool, toolSkill.skillId, newEnabled)
          refresh()
        },
      })
    }
  }

  const handleBulkToggle = () => {
    if (activeTab === "mcps" && filteredMcpServers.length > 0) {
      const firstServer = filteredMcpServers[0]
      const allSameEnabled = filteredMcpServers.every(s => s.enabled === firstServer.enabled)
      const newEnabled = !firstServer.enabled

      if (allSameEnabled) {
        setConfirmAction({
          type: "bulk",
          tool: firstServer.tool,
          name: `${filteredMcpServers.length} servers`,
          enabled: newEnabled,
          callback: async () => {
            for (const server of filteredMcpServers) {
              await toggleMcpServer(server.tool, server.name, newEnabled)
            }
            refresh()
          },
        })
      }
    }
  }

  const counts = {
    tools: detectedToolsCount,
    skills: skills.length,
    mcps: mcpServers.length,
    all: items.length,
    installed: installedItems.length,
  }

  const renderList = () => {
    if (activeTab === "tools") {
      if (filteredTools.length === 0) {
        return <text fg="#565f89">No tools detected. Press 'r' to refresh.</text>
      }
      return <ToolList tools={filteredTools} selectedIndex={selectedIndex} />
    }
    
    if (activeTab === "mcps") {
      if (filteredMcpServers.length === 0) {
        return <text fg="#565f89">No MCP servers configured</text>
      }
      return <MCPServerList servers={filteredMcpServers} selectedIndex={selectedIndex} />
    }
    
    if (activeTab === "skills") {
      if (filteredSkills.length === 0) {
        return <text fg="#565f89">No skills found</text>
      }
      return (
        <SkillList 
          items={filteredSkills.map(s => ({
            skill: s,
            tools: []
          }))} 
          selectedIndex={selectedIndex} 
        />
      )
    }
    
    if (activeTab === "all" || activeTab === "installed") {
      if (filteredItems.length === 0) {
        return <text fg="#565f89">No skills found</text>
      }
      return <SkillList items={filteredItems} selectedIndex={selectedIndex} />
    }
    
    return null
  }

  return (
    <box
      width="100%"
      height="100%"
      flexDirection="column"
      backgroundColor="#0a0a0f"
    >
      <box paddingX={2} paddingY={1} borderBottomColor="#1a1b26" borderBottom={1}>
        <text fg="#7aa2f7" bold>Toolkitbox</text>
        <text fg="#565f89"> ─── {detectedToolsCount}/12 tools detected</text>
        <text fg="#565f89"> │ </text>
        <text fg="#e0af68">{skills.length} skills</text>
      </box>

      <box paddingX={2} paddingY={1} flexDirection="row" alignItems="center">
        <Header
          activeTab={activeTab}
          onTabChange={setActiveTab}
          counts={counts}
        />
        <text fg="#565f89"> │ </text>
        <text fg="#e0af68">{skills.length} skills</text>
      </box>

      <box flex={1} paddingX={2} overflow="hidden">
        {loading && <text fg="#e0af68">Loading...</text>}
        {error && <text fg="#f7768e">Error: {error}</text>}
        {!loading && !error && renderList()}
      </box>

      <box paddingX={2} paddingY={1} borderTopColor="#1a1b26" borderTop={1}>
        <SearchBar value={searchQuery} onChange={setSearchQuery} />
      </box>

      <box paddingX={2} paddingY={1} borderTopColor="#1a1b26" borderTop={1}>
        <StatusBar 
          total={currentListLength} 
          tab={activeTab}
          detected={detectedToolsCount}
        />
      </box>

      {confirmAction && (
        <ConfirmDialog
          title={confirmAction.type === "bulk" ? "Bulk Toggle MCP Servers" : "Toggle MCP Server"}
          message={`${confirmAction.enabled ? "Enable" : "Disable"} "${confirmAction.name}" on ${confirmAction.tool}?`}
          onConfirm={confirmAction.callback}
          onCancel={() => setConfirmAction(null)}
        />
      )}
    </box>
  )
}