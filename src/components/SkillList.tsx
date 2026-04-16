import type { InventoryItem } from "../types"
import { SkillRow } from "./SkillRow"

interface SkillListProps {
  items: InventoryItem[]
  selectedIndex: number
}

const VISIBLE_ROWS = 15

export function SkillList(props: SkillListProps) {
  const startIndex = Math.max(0, props.selectedIndex - Math.floor(VISIBLE_ROWS / 2))
  const endIndex = Math.min(props.items.length, startIndex + VISIBLE_ROWS)
  const visibleItems = props.items.slice(startIndex, endIndex)
  const adjustedSelectedIndex = props.selectedIndex - startIndex

  return (
    <box flexDirection="column">
      {visibleItems.map((item, index) => (
        <SkillRow
          key={startIndex + index}
          item={item}
          selected={index === adjustedSelectedIndex}
        />
      ))}
    </box>
  )
}