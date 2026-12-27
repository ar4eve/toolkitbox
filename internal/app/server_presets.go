package app

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

type serverPreset struct {
	Name     string
	Summary  string
	Command  string
	Args     []string
	Env      map[string]string
	Remote   string
	Required string
}

// Curated, pinned MCP presets. Nothing runs or is saved until the user
// reviews the prefilled editor and confirms with enter.
var serverPresets = []serverPreset{
	{
		Name:     "filesystem",
		Summary:  "local files in an allowed directory (edit the path arg)",
		Command:  "npx",
		Args:     []string{"-y", "@modelcontextprotocol/server-filesystem@2.5.0", "/path/to/allowed/dir"},
		Required: "replace /path/to/allowed/dir with the directory this server may read",
	},
	{
		Name:     "github",
		Summary:  "GitHub repos, issues and PRs via API token",
		Command:  "npx",
		Args:     []string{"-y", "@modelcontextprotocol/server-github@2025.4.8"},
		Env:      map[string]string{"GITHUB_PERSONAL_ACCESS_TOKEN": "${GITHUB_PERSONAL_ACCESS_TOKEN}"},
		Required: "export GITHUB_PERSONAL_ACCESS_TOKEN before starting the client",
	},
	{
		Name:     "memory",
		Summary:  "persistent knowledge graph memory",
		Command:  "npx",
		Args:     []string{"-y", "@modelcontextprotocol/server-memory@2.2.4"},
		Required: "no credentials required",
	},
	{
		Name:     "playwright",
		Summary:  "browser automation with Playwright",
		Command:  "npx",
		Args:     []string{"-y", "@playwright/mcp@0.0.88"},
		Required: "first run may download browser binaries",
	},
	{
		Name:     "agensi",
		Summary:  "Agensi skill marketplace (remote OAuth MCP; one active agent)",
		Remote:   "https://mcp.agensi.io/mcp/auth",
		Required: "OAuth-only: sign in from one agent. Agensi keeps one active agent per account; toolkitbox cannot finish browser OAuth. Target one client/profile.",
	},
}

func (m *Model) openPresets() {
	if m.sc == nil {
		return
	}
	m.presetSel = 0
	m.openOverlay(overlayPresets)
}

func (m Model) presetsKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		n := len(serverPresets)
		m.presetSel = (m.presetSel - 1 + n) % n
		return m, nil
	case "down", "j":
		n := len(serverPresets)
		m.presetSel = (m.presetSel + 1) % n
		return m, nil
	case "enter":
		if m.presetSel < 0 || m.presetSel >= len(serverPresets) {
			return m, nil
		}
		p := serverPresets[m.presetSel]
		srv := config.MCPServer{
			Name:    p.Name,
			Command: p.Command,
			Args:    append([]string(nil), p.Args...),
			URL:     p.Remote,
			Enabled: true,
			Env:     map[string]string{},
		}
		for k, v := range p.Env {
			srv.Env[k] = v
		}
		m.closeTopOverlay()
		m.openServerEditor("", srv)
		m.statusMsg = "Preset " + p.Name + " loaded · " + p.Required + " · review then enter saves to canonical.json"
		return m, nil
	}
	return m, nil
}

func (m Model) presetsView() string {
	bodyW := overlayBodyWidth(m)
	lines := []string{
		styles.DialogTitle.Render("Server presets (pinned npx packages + remote endpoints)"),
		styles.PanelMeta.Render(truncatePlain("Presets only prefill the editor. Nothing executes until you sync and a client or health check runs it.", bodyW)),
		"",
	}
	for i, p := range serverPresets {
		marker := "  "
		if i == m.presetSel {
			marker = "› "
		}
		head := fmt.Sprintf("%s%-12s %s", marker, p.Name, p.Summary)
		cmd := "    " + strings.Join(append([]string{p.Command}, p.Args...), " ")
		if p.Remote != "" {
			cmd = "    " + p.Remote
		}
		line := truncatePlain(head, bodyW)
		cmdLine := truncatePlain(cmd, bodyW)
		if i == m.presetSel {
			lines = append(lines, styles.SelRow.Render(line), styles.PanelMeta.Render(cmdLine))
		} else {
			lines = append(lines, styles.DialogContent.Render(line), styles.PanelMeta.Render(cmdLine))
		}
	}
	sel := serverPresets[m.presetSel]
	lines = append(lines, "",
		styles.PanelMeta.Render(truncatePlain("Needs: "+sel.Required, bodyW)),
		styles.EmptyHint.Render(truncatePlain("↑↓ select · enter opens the prefilled editor · esc cancels", bodyW)))
	return styles.DialogBox.Render(strings.Join(lines, "\n"))
}
