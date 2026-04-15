import { createCliRenderer } from "@opentui/core"
import { createRoot } from "@opentui/react"
import { App } from "./app"

const renderer = await createCliRenderer({
  exitOnCtrlC: false,
})

createRoot(renderer).render(<App />)

process.on("SIGINT", () => {
  renderer.destroy()
  process.exit(0)
})

process.on("SIGTERM", () => {
  renderer.destroy()
  process.exit(0)
})

await new Promise(() => {})