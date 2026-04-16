import type { MCPServer } from "../types"

interface MCPServerListProps {
  servers: MCPServer[]
  selectedIndex: number
}

const VISIBLE_ROWS = 15

export function MCPServerList(props: MCPServerListProps) {
  const startIndex = Math.max(0, props.selectedIndex - Math.floor(VISIBLE_ROWS / 2))
  const endIndex = Math.min(props.servers.length, startIndex + VISIBLE_ROWS)
  const visibleServers = props.servers.slice(startIndex, endIndex)
  const adjustedSelectedIndex = props.selectedIndex - startIndex

  return (
    <box flexDirection="column">
      {visibleServers.map((server, index) => (
        <box 
          key={`${server.tool}-${server.name}`}
          flexDirection="row" 
          alignItems="center" 
          paddingX={1} 
          backgroundColor={index === adjustedSelectedIndex ? "#1a1b26" : "transparent"}
        >
          <text width={4} fg={server.enabled ? "#9ece6a" : "#f7768e"}>
            {server.enabled ? "✓" : "○"}
          </text>
          <text width={25} fg={index === adjustedSelectedIndex ? "#7aa2f7" : "#c0caf5"}>
            {server.name.length > 23 ? server.name.slice(0, 20) + "..." : server.name}
          </text>
          <text width={12} fg="#565f89">
            {server.tool}
          </text>
          <text fg="#565f89">
            {server.type}
          </text>
        </box>
      ))}
    </box>
  )
}