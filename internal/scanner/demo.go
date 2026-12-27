package scanner

import (
	"os"
	"path/filepath"
)

// SetupDemoHome creates a temporary home with realistic sample configs for
// `toolkitbox --demo`. Nothing touches the user's real home; the returned
// cleanup removes the sandbox.
func SetupDemoHome() (string, func(), error) {
	home, err := os.MkdirTemp("", "toolkitbox-demo-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(home) }
	write := func(rel, content string) error {
		path := filepath.Join(home, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		return os.WriteFile(path, []byte(content), 0o644)
	}
	files := map[string]string{
		".claude.json": `{
  "mcpServers": {
    "fs": {"command": "npx", "args": ["-y", "@modelcontextprotocol/server-filesystem", "/tmp"], "env": {"NODE_ENV": "production"}},
    "gh": {"type": "http", "url": "https://mcp.example.com/github", "headers": {"Authorization": "Bearer ${GITHUB_TOKEN}"}},
    "fetch": {"command": "uvx", "args": ["mcp-server-fetch"]}
  }
}
`,
		".cursor/mcp.json": `{
  "mcpServers": {
    "gh": {"url": "https://mcp.example.com/github", "headers": {"Authorization": "Bearer ${GITHUB_TOKEN}"}},
    "playwright": {"command": "npx", "args": ["@playwright/mcp@latest"]}
  }
}
`,
		".kiro/settings/mcp.json": `{"mcpServers":{"fs":{"command":"npx","args":["-y","@modelcontextprotocol/server-filesystem","/tmp"]}}}`,
		".claude/skills/web-design/SKILL.md": `---
name: web-design
description: Design and review polished web interfaces
license: Apache-2.0
---
# Web design

Use when building or reviewing UI layout, typography, spacing, and states.
`,
		".claude/skills/legacy-skill/SKILL.md.disabled": `---
name: legacy-skill
description: Disabled example skill
---
# Legacy
`,
		".agents/skills/release-notes/SKILL.md": `---
name: release-notes
description: Draft release notes from merged changes
---
# Release notes

Summarize user-facing changes, fixes, and migration notes.
`,
		".config/opencode/agents/plan.md": `---
description: Plans multi-step refactors before coding
---
# Plan agent

Break work into small verified steps.
`,
		".toolkitbox/canonical.json": `{
  "schema": 1,
  "servers": {
    "fs": {"name": "fs", "command": "npx", "args": ["-y", "@modelcontextprotocol/server-filesystem", "/tmp"], "env": {"NODE_ENV": "production"}},
    "gh": {"name": "gh", "type": "http", "url": "https://mcp.example.com/github", "headers": {"Authorization": "Bearer ${GITHUB_TOKEN}"}}
  }
}
`,
	}
	for rel, content := range files {
		if err := write(rel, content); err != nil {
			cleanup()
			return "", nil, err
		}
	}
	return home, cleanup, nil
}
