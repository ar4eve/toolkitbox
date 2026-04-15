interface SearchBarProps {
  value: string
  onChange: (value: string) => void
}

export function SearchBar(props: SearchBarProps) {
  return (
    <box flexDirection="row" alignItems="center" gap={1}>
      <text fg="#565f89">/</text>
      <input
        value={props.value}
        onChange={(e) => props.onChange(e.target.value)}
        placeholder="Search skills..."
        backgroundColor="transparent"
        foregroundColor="#c0caf5"
      />
    </box>
  )
}