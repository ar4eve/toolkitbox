type Tab = "all" | "installed" | "updates"

interface HeaderProps {
  activeTab: Tab
  onTabChange: (tab: Tab) => void
  counts: { all: number; installed: number; updates: number }
}

export function Header(props: HeaderProps) {
  const tabs: { key: Tab; label: string }[] = [
    { key: "all", label: "All" },
    { key: "installed", label: "Installed" },
    { key: "updates", label: "Updates" },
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
        {" "}({props.counts[props.activeTab]})
      </text>
    </box>
  )
}