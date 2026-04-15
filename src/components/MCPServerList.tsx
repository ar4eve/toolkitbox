import type { MCPServer } from "../types"

interface MCPServerListProps {
  servers: MCPServer[]
  selectedIndex: number
}

export function MCPServerList(props: MCPServerListProps) {
  return (
    <box flexDirection="column">
      {props.servers.map((server, index) => (
        <box 
          key={`${server.tool}-${server.name}`}
          flexDirection="row" 
          alignItems="center" 
          paddingX={1} 
          backgroundColor={index === props.selectedIndex ? "#1a1b26" : "transparent"}
        >
          <text width={4} fg={server.enabled ? "#9ece6a" : "#f7768e"}>
            {server.enabled ? "✓" : "○"}
          </text>
          <text width={25} fg={index === props.selectedIndex ? "#7aa2f7" : "#c0caf5"}>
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