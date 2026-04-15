type Tab = "tools" | "skills" | "mcps" | "all" | "installed"

interface HeaderProps {
  activeTab: Tab
  onTabChange: (tab: Tab) => void
  counts: { tools: number; skills: number; mcps: number; all: number; installed: number }
}

export function Header(props: HeaderProps) {
  const tabs: { key: Tab; label: string }[] = [
    { key: "tools", label: "Tools" },
    { key: "mcps", label: "MCPs" },
    { key: "skills", label: "Skills" },
    { key: "all", label: "All" },
  ]

  return (
    <box flexDirection="row" gap={1}>
      {tabs.map((tab) => (
        <text
          fg={props.activeTab === tab.key ? "#7aa2f7" : "#565f89"}
          onClick={() => props.onTabChange(tab.key)}
        >
          {`[${tab.label}]`}
        </text>
      ))}
      <text fg="#565f89">
        {" "}({props.counts[props.activeTab] || 0})
      </text>
    </box>
  )
}