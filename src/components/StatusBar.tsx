interface StatusBarProps {
  total: number
}

export function StatusBar(props: StatusBarProps) {
  return (
    <box flexDirection="row" justifyContent="space-between" paddingX={1}>
      <text fg="#565f89">{props.total} skills</text>
      <text fg="#565f89">
        [j/k]Navigate [Space]Toggle [r]Refresh [q]Quit
      </text>
    </box>
  )
}