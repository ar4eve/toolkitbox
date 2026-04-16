import type { Tool } from "../types"

interface ToolListProps {
  tools: Tool[]
  selectedIndex: number
}

const VISIBLE_ROWS = 15

export function ToolList(props: ToolListProps) {
  const startIndex = Math.max(0, props.selectedIndex - Math.floor(VISIBLE_ROWS / 2))
  const endIndex = Math.min(props.tools.length, startIndex + VISIBLE_ROWS)
  const visibleTools = props.tools.slice(startIndex, endIndex)
  const adjustedSelectedIndex = props.selectedIndex - startIndex

  return (
    <box flexDirection="column">
      {visibleTools.map((tool, index) => (
        <box 
          key={startIndex + index}
          flexDirection="row" 
          alignItems="center" 
          paddingX={1} 
          backgroundColor={index === adjustedSelectedIndex ? "#1a1b26" : "transparent"}
        >
          <text width={4} fg={tool.detected ? "#9ece6a" : "#f7768e"}>
            {tool.detected ? "✓" : "✗"}
          </text>
          <text width={20} fg={index === adjustedSelectedIndex ? "#7aa2f7" : "#c0caf5"}>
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