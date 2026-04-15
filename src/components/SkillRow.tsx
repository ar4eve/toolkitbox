import type { InventoryItem } from "../types"

interface SkillRowProps {
  item: InventoryItem
  selected: boolean
}

export function SkillRow(props: SkillRowProps) {
  const bg = () => (props.selected ? "#1a1b26" : "transparent")
  const fg = () => (props.selected ? "#7aa2f7" : "#c0caf5")

  const enabledTools = () =>
    props.item.tools
      .filter((t) => t.enabled)
      .map((t) => t.tool)
      .join(", ")

  return (
    <box flexDirection="row" alignItems="center" paddingX={1} backgroundColor={bg()}>
      <text width={30} fg={fg()}>
        {props.item.skill.name.length > 28
          ? props.item.skill.name.slice(0, 25) + "..."
          : props.item.skill.name}
      </text>
      <text width={35} fg="#565f89">
        {props.item.skill.description.length > 33
          ? props.item.skill.description.slice(0, 30) + "..."
          : props.item.skill.description}
      </text>
      <text fg="#9ece6a">{enabledTools() || "—"}</text>
    </box>
  )
}