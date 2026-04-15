import type { Tool } from "../types"

interface ToolListProps {
  tools: Tool[]
  selectedIndex: number
}

export function ToolList(props: ToolListProps) {
  return (
    <box flexDirection="column">
      {props.tools.map((tool, index) => (
        <box 
          key={tool.id}
          flexDirection="row" 
          alignItems="center" 
          paddingX={1} 
          backgroundColor={index === props.selectedIndex ? "#1a1b26" : "transparent"}
        >
          <text width={4} fg={tool.detected ? "#9ece6a" : "#f7768e"}>
            {tool.detected ? "✓" : "✗"}
          </text>
          <text width={20} fg={index === props.selectedIndex ? "#7aa2f7" : "#c0caf5"}>
            {tool.name}
          </text>
          <text width={15} fg="#565f89">
            {tool.executable}
          </text>
          <text fg="#565f89">
            {tool.detected ? "Installed" : "Not found"}
          </text>
        </box>
      ))}
    </box>
  )
}