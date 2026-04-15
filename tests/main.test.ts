import { describe, test, expect, beforeEach, afterEach } from "bun:test"
import { expandPath, SUPPORTED_TOOLS, getToolByName } from "../src/data/tools"
import { detectAndScanTools } from "../src/services/scanner"
import { toggleSkill } from "../src/services/sync"

describe("tools.ts", () => {
  test("expandPath replaces ~ with HOME", () => {
    const result = expandPath("~/.config/test")
    expect(result).toContain("test")
    expect(result).not.toContain("~")
  })

  test("getToolByName returns correct tool", () => {
    const tool = getToolByName("claude")
    expect(tool).toBeDefined()
    expect(tool?.name).toBe("claude")
  })

  test("SUPPORTED_TOOLS has 12 tools", () => {
    expect(SUPPORTED_TOOLS.length).toBe(12)
  })

  test("SUPPORTED_TOOLS contains all expected tools", () => {
    const toolIds = SUPPORTED_TOOLS.map(t => t.id)
    expect(toolIds).toContain("claude")
    expect(toolIds).toContain("cursor")
    expect(toolIds).toContain("opencode")
    expect(toolIds).toContain("gemini")
    expect(toolIds).toContain("codex")
    expect(toolIds).toContain("cline")
    expect(toolIds).toContain("windsurf")
    expect(toolIds).toContain("qwen")
    expect(toolIds).toContain("continue")
    expect(toolIds).toContain("amazonq")
    expect(toolIds).toContain("goose")
    expect(toolIds).toContain("trae")
  })

  test("each tool has required properties", () => {
    for (const tool of SUPPORTED_TOOLS) {
      expect(tool.id).toBeDefined()
      expect(tool.name).toBeDefined()
      expect(tool.executable).toBeDefined()
      expect(tool.configPath).toBeDefined()
      expect(tool.configFormat).toBeDefined()
    }
  })

  test("config paths use correct format", () => {
    const jsonTools = SUPPORTED_TOOLS.filter(t => t.configFormat === "json")
    const tomlTools = SUPPORTED_TOOLS.filter(t => t.configFormat === "toml")
    const yamlTools = SUPPORTED_TOOLS.filter(t => t.configFormat === "yaml")

    expect(jsonTools.length).toBeGreaterThan(0)
    expect(tomlTools.length).toBe(1)
    expect(tomlTools[0]?.id).toBe("codex")
    expect(yamlTools.length).toBe(2)
  })
})

describe("scanner.ts", () => {
  test("detectAndScanTools returns expected structure", async () => {
    const result = await detectAndScanTools()
    
    expect(result).toHaveProperty("tools")
    expect(result).toHaveProperty("mcpServers")
    expect(result).toHaveProperty("skills")
    expect(Array.isArray(result.tools)).toBe(true)
    expect(Array.isArray(result.mcpServers)).toBe(true)
    expect(Array.isArray(result.skills)).toBe(true)
  })

  test("tools have detected property", async () => {
    const { tools } = await detectAndScanTools()
    
    for (const tool of tools) {
      expect(typeof tool.detected).toBe("boolean")
    }
  })
})

describe("sync.ts", () => {
  test("toggleSkill returns success false for unknown tool", async () => {
    const result = await toggleSkill("unknown-tool", "test-skill", true)
    
    expect(result.success).toBe(false)
    expect(result.error).toBe("Unknown tool")
  })

  test("toggleSkill returns error for non-existent config", async () => {
    const result = await toggleSkill("amazonq", "test-server", true)
    
    expect(result.success).toBe(false)
    expect(result.error).toBe("Config not found")
  })
})