import { describe, test, expect, beforeEach } from "bun:test"
import { parseToolConfig } from "../src/services/parser"

describe("parser.ts", () => {
  test("parseToolConfig returns empty for null content", async () => {
    const result = await parseToolConfig("claude", null)
    expect(result).toEqual([])
  })

  test("parseToolConfig returns empty for undefined content", async () => {
    const result = await parseToolConfig("claude", undefined)
    expect(result).toEqual([])
  })

  test("parseToolConfig handles Claude config with mcpServers", async () => {
    const config = {
      mcpServers: {
        github: {
          command: "npx",
          args: ["-y", "@modelcontextprotocol/server-github"],
        },
        filesystem: {
          command: "npx",
          args: ["-y", "@modelcontextprotocol/server-filesystem", "/path"],
          enabled: false,
        },
      },
    }

    const result = await parseToolConfig("claude", config)
    
    expect(result.length).toBe(2)
    expect(result[0].name).toBe("github")
    expect(result[0].enabled).toBe(true)
    expect(result[1].name).toBe("filesystem")
    expect(result[1].enabled).toBe(false)
  })

  test("parseToolConfig handles Cursor config with mcpServers", async () => {
    const config = {
      mcpServers: {
        "github-runner": {
          command: "npx",
          args: ["-y", "@modelcontextprotocol/server-github"],
          disabled: true,
        },
      },
    }

    const result = await parseToolConfig("cursor", config)
    
    expect(result.length).toBe(1)
    expect(result[0].name).toBe("github-runner")
    expect(result[0].enabled).toBe(false)
  })

  test("parseToolConfig handles OpenCode config with mcp object", async () => {
    const config = {
      mcp: {
        local: {
          type: "local",
          command: ["npx", "-y", "@modelcontextprotocol/server-filesystem"],
          enabled: true,
        },
        remote: {
          type: "remote",
          url: "https://example.com/mcp",
          enabled: false,
        },
      },
    }

    const result = await parseToolConfig("opencode", config)
    
    expect(result.length).toBe(2)
    expect(result[0].name).toBe("local")
    expect(result[0].enabled).toBe(true)
    expect(result[1].name).toBe("remote")
    expect(result[1].enabled).toBe(false)
  })

  test("parseToolConfig handles Codex config with mcp_servers", async () => {
    const config = {
      mcp_servers: {
        figma: {
          url: "https://mcp.figma.com/mcp",
          enabled: true,
        },
      },
    }

    const result = await parseToolConfig("codex", config)
    
    expect(result.length).toBe(1)
    expect(result[0].name).toBe("figma")
    expect(result[0].enabled).toBe(true)
  })

  test("parseToolConfig handles Gemini config", async () => {
    const config = {
      mcpServers: {
        test: {
          command: "node",
          args: ["server.js"],
        },
      },
    }

    const result = await parseToolConfig("gemini", config)
    
    expect(result.length).toBe(1)
    expect(result[0].name).toBe("test")
  })

  test("parseToolConfig handles Cline config", async () => {
    const config = {
      mcpServers: {
        test: {
          command: "npx",
          args: ["-y", "some-server"],
          disabled: false,
        },
      },
    }

    const result = await parseToolConfig("cline", config)
    
    expect(result.length).toBe(1)
    expect(result[0].enabled).toBe(true)
  })

  test("parseToolConfig returns empty for unknown tool", async () => {
    const config = { some: "data" }
    const result = await parseToolConfig("unknown-tool", config)
    
    expect(result).toEqual([])
  })
})