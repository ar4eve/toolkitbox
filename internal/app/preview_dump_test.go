package app

// Visual-preview harness for the screenshot loop: dumps real View()
// output per tab to /tmp/preview for ANSI→HTML→browser screenshotting
// (see /tmp/preview/ansi2html.py). Run explicitly:
// COLORTERM=truecolor CLICOLOR_FORCE=1 go test ./internal/app/ -run TestPreviewDump

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

func TestPreviewDump(t *testing.T) {
	styles.Init() // newScannedModel bypasses New(), which normally does this
	styles.SetDark(true)
	m := newScannedModel(t, func(home string) {
		claude := config.FindToolByName("claude")
		writeFile(t, claude.GetMCPServersPath(home), `{
  "mcpServers": {
    "fs": {"command": "npx", "args": ["-y", "server-fs"], "env": {"ROOT": "/tmp"}},
    "gh": {"command": "node", "args": ["gh.js"]},
    "fetch": {"command": "uvx", "args": ["mcp-server-fetch"]}
  }
}`)
		cursor := config.FindToolByName("cursor")
		writeFile(t, cursor.GetMCPServersPath(home), `{
  "mcpServers": {
    "gh": {"command": "bunx", "args": ["gh-mcp"], "env": {"TOKEN": "x"}},
    "playwright": {"command": "npx", "args": ["@playwright/mcp@latest"]}
  }
}`)
		writeFile(t, home+"/.claude/skills/web-design/SKILL.md",
			"---\ndescription: Design polished web UIs\n---\n# web-design\n")
		writeFile(t, home+"/.claude/skills/legacy-skill/SKILL.md.disabled", "# old skill\n")
		writeFile(t, home+"/.config/opencode/agents/plan.md",
			"---\ndescription: Plans big refactors\n---\n# plan\n")
	})
	dir := "/tmp/preview"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Go through New() so search/help/spinner styles and the footer
	// separator match production, then swap in the fixture scanner.
	nm := New()
	m.searchInput = nm.searchInput
	m.helpM = nm.helpM
	m.spin = nm.spin
	m.refreshComponentStyles()
	m.loading = false
	m.width, m.height = 130, 34
	m.setSelection(0)
	tabs := []Tab{TabTools, TabMCPs, TabSkills, TabAgents, TabErrors, TabAudit}
	for i, tab := range tabs {
		m.activeTab = tab
		m.setSelection(0)
		out := m.View().Content
		name := filepath.Join(dir, fmt.Sprintf("tab%d.ansi", i))
		if err := os.WriteFile(name, []byte(out), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m.width, m.height = 80, 24
	m.activeTab = TabTools
	m.setSelection(1)
	if err := os.WriteFile(filepath.Join(dir, "narrow.ansi"), []byte(m.View().Content), 0o644); err != nil {
		t.Fatal(err)
	}
}
