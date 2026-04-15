interface StatusBarProps {
  total: number
  tab?: string
  detected?: number
}

export function StatusBar(props: StatusBarProps) {
  const getLabel = () => {
    switch (props.tab) {
      case "tools": return "tools"
      case "mcps": return "MCP servers"
      case "skills": return "skills"
      default: return "items"
    }
  }

  return (
    <box flexDirection="row" justifyContent="space-between" paddingX={1}>
      <text fg="#565f89">
        {props.total} {getLabel()}
        {props.detected !== undefined && props.tab === "tools" && ` (${props.detected} detected)`}
      </text>
      <text fg="#565f89">
        [t]Tools [m]MCPs [s]Skills [j/k]Nav [r]Refresh [q]Quit
      </text>
    </box>
  )
}