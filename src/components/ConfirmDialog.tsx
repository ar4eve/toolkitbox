import { useState, useEffect } from "react"

interface ConfirmDialogProps {
  title: string
  message: string
  onConfirm: () => void
  onCancel: () => void
}

export function ConfirmDialog({ title, message, onConfirm, onCancel }: ConfirmDialogProps) {
  const [visible, setVisible] = useState(false)

  useEffect(() => {
    setVisible(true)
  }, [])

  if (!visible) return null

  return (
    <box
      position="absolute"
      top="center"
      left="center"
      width={60}
      flexDirection="column"
      backgroundColor="#1a1b26"
      borderColor="#7aa2f7"
      border={1}
      paddingX={2}
      paddingY={1}
    >
      <box paddingY={1}>
        <text fg="#7aa2f7" bold>{title}</text>
      </box>
      
      <box paddingY={1}>
        <text fg="#c0caf5">{message}</text>
      </box>
      
      <box paddingY={1}>
        <text fg="#565f89">Press </text>
        <text fg="#7aa2f7" bold>[Y]</text>
        <text fg="#565f89"> to confirm or </text>
        <text fg="#7aa2f7" bold>[N]</text>
        <text fg="#565f89"> to cancel</text>
      </box>
    </box>
  )
}