import type { InventoryItem } from "../types"
import { SkillRow } from "./SkillRow"

interface SkillListProps {
  items: InventoryItem[]
  selectedIndex: number
}

export function SkillList(props: SkillListProps) {
  return (
    <box flexDirection="column">
      {props.items.map((item, index) => (
        <SkillRow
          item={item}
          selected={index === props.selectedIndex}
        />
      ))}
    </box>
  )
}