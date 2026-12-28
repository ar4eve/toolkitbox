package app

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/ar4eve/toolkitbox/internal/scanner"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

type remoteSkillDoneMsg struct {
	server string
	skill  string
	path   string
	err    error
}

type remoteSkillFetchedMsg struct {
	server  string
	skill   string
	content string
	uri     string
	trust   scanner.SkillTrustReport
	err     error
}

// openRemoteSkills opens the Skills-over-MCP import picker for the selected
// server's cached probe result. Import is always explicit and origin-scoped.
func (m *Model) openRemoteSkills() {
	if m.activeTab != TabMCPs {
		m.statusMsg = "Remote skills: switch to MCPs (m), run H, then press T"
		return
	}
	refs := m.filteredMCPRefs()
	if len(refs) == 0 || m.sel[TabMCPs] >= len(refs) {
		m.statusMsg = "No MCP selected"
		return
	}
	srv := m.sc.MCPServers()[refs[m.sel[TabMCPs]].idx]
	res := m.sc.CachedProbe(srv)
	if res.Status == "" {
		m.statusMsg = "Run health check (H) first to discover Skills over MCP for " + srv.Name
		return
	}
	if len(res.RemoteSkills) == 0 {
		m.statusMsg = srv.Name + " advertises no remote skills"
		return
	}
	m.remoteSkillServer = srv
	m.remoteSkillSel = 0
	m.remoteSkillName = ""
	m.remoteSkillContent = ""
	m.remoteSkillURI = ""
	m.remoteSkillTrust = nil
	m.remoteSkillLoading = false
	m.remoteSkillFetchErr = ""
	m.openOverlay(overlayRemoteSkills)
}

func (m Model) remoteSkillList() []scanner.RemoteSkill {
	return m.sc.CachedProbe(m.remoteSkillServer).RemoteSkills
}

func (m Model) remoteSkillsKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	// Trust-review state: nothing is written until the user explicitly
	// presses y on the reviewed content.
	if m.remoteSkillTrust != nil {
		switch key {
		case "y", "Y":
			srv := m.remoteSkillServer
			skill := m.remoteSkillName
			content := m.remoteSkillContent
			uri := m.remoteSkillURI
			m.remoteSkillTrust = nil
			m.remoteSkillContent = ""
			m.remoteSkillURI = ""
			m.remoteSkillName = ""
			m.closeTopOverlay()
			m.statusMsg = "Importing remote skill " + skill + " from " + srv.Name + "…"
			return m, func() tea.Msg {
				path, err := scanner.SaveRemoteSkill(m.sc.Home(), "", srv, skill, content, uri, false, false)
				return remoteSkillDoneMsg{server: srv.Name, skill: skill, path: path, err: err}
			}
		case "esc", "n", "q":
			m.remoteSkillTrust = nil
			m.remoteSkillContent = ""
			m.remoteSkillURI = ""
			m.remoteSkillName = ""
			m.remoteSkillFetchErr = ""
			return m, nil
		}
		return m, nil
	}
	if m.remoteSkillLoading {
		if key == "esc" || key == "q" {
			m.remoteSkillLoading = false
			m.remoteSkillFetchErr = ""
			m.closeTopOverlay()
		}
		return m, nil
	}
	list := m.remoteSkillList()
	if m.remoteSkillSel < 0 {
		m.remoteSkillSel = 0
	}
	if m.remoteSkillSel >= len(list) && len(list) > 0 {
		m.remoteSkillSel = len(list) - 1
	}
	switch key {
	case "up", "k":
		if len(list) > 0 {
			m.remoteSkillSel = (m.remoteSkillSel - 1 + len(list)) % len(list)
		}
	case "down", "j":
		if len(list) > 0 {
			m.remoteSkillSel = (m.remoteSkillSel + 1) % len(list)
		}
	case "esc", "q":
		m.closeTopOverlay()
	case "enter":
		if m.remoteSkillSel < 0 || m.remoteSkillSel >= len(list) {
			return m, nil
		}
		skill := list[m.remoteSkillSel].Name
		srv := m.remoteSkillServer
		m.remoteSkillName = skill
		m.remoteSkillLoading = true
		m.remoteSkillFetchErr = ""
		m.remoteSkillTrust = nil
		m.remoteSkillContent = ""
		m.remoteSkillURI = ""
		return m, func() tea.Msg {
			content, uri, err := scanner.FetchRemoteSkill(srv, skill)
			if err != nil {
				return remoteSkillFetchedMsg{server: srv.Name, skill: skill, err: err}
			}
			trust := scanner.AnalyzeSkillTrust(content)
			return remoteSkillFetchedMsg{server: srv.Name, skill: skill, content: content, uri: uri, trust: trust}
		}
	}
	return m, nil
}

func (m Model) remoteSkillsView() string {
	bodyW := overlayBodyWidth(m)
	list := m.remoteSkillList()
	if m.remoteSkillLoading {
		title := styles.DialogTitle.Render(truncatePlain("Trust review · "+m.remoteSkillServer.Name+" · "+m.remoteSkillName, bodyW))
		return styles.DialogBox.Render(strings.Join([]string{
			title,
			styles.PanelMeta.Render(truncatePlain("Skills over MCP · fetching content and scanning trust…", bodyW)),
			"",
			styles.DialogContent.Render("Nothing is written until you review and trust the skill."),
		}, "\n"))
	}
	if m.remoteSkillTrust != nil {
		return m.remoteSkillTrustView(bodyW)
	}
	title := styles.DialogTitle.Render(truncatePlain("Remote skills · "+m.remoteSkillServer.Name+" ("+m.remoteSkillServer.Tool+")", bodyW))
	lines := []string{title,
		styles.PanelMeta.Render(truncatePlain("Skills over MCP · untrusted metadata · enter fetches and scans before import", bodyW)), ""}
	maxRows := m.height - 12
	if maxRows < 3 {
		maxRows = 3
	}
	start := 0
	if m.remoteSkillSel >= maxRows {
		start = m.remoteSkillSel - maxRows + 1
	}
	end := start + maxRows
	if end > len(list) {
		end = len(list)
	}
	if start > 0 {
		lines = append(lines, styles.PanelMeta.Render(fmt.Sprintf("  ↑ %d more above", start)))
	}
	for i := start; i < end; i++ {
		rs := list[i]
		marker := "  "
		if i == m.remoteSkillSel {
			marker = "› "
		}
		text := marker + rs.Name
		if rs.Description != "" {
			text += " · " + rs.Description
		}
		if rs.Resources > 0 {
			text += fmt.Sprintf(" · %d files", rs.Resources)
		}
		text = truncatePlain(text, bodyW)
		if i == m.remoteSkillSel {
			lines = append(lines, styles.SelRow.Render(" "+padOrTruncate(strings.TrimPrefix(text, marker), bodyW-2)+" "))
		} else {
			lines = append(lines, styles.DialogContent.Render(text))
		}
	}
	if end < len(list) {
		lines = append(lines, styles.PanelMeta.Render(fmt.Sprintf("  ↓ %d more below", len(list)-end)))
	}
	if m.remoteSkillFetchErr != "" {
		lines = append(lines, "", styles.StatusErr.Render(truncatePlain("fetch failed: "+m.remoteSkillFetchErr, bodyW)))
	}
	if m.remoteSkillSel >= 0 && m.remoteSkillSel < len(list) {
		rs := list[m.remoteSkillSel]
		if rs.URI != "" || rs.Digest != "" {
			lines = append(lines, "", styles.PanelMeta.Render(truncatePlain("origin: "+strings.TrimSpace(rs.URI+"  "+rs.Digest), bodyW)))
		}
	}
	lines = append(lines, "", styles.EmptyHint.Render(truncatePlain("enter fetches + trust scan · esc closes", bodyW)))
	return styles.DialogBox.Render(strings.Join(lines, "\n"))
}

func (m Model) remoteSkillTrustView(bodyW int) string {
	trust := m.remoteSkillTrust
	if trust == nil {
		return ""
	}
	title := styles.DialogTitle.Render(truncatePlain("Trust review · "+m.remoteSkillServer.Name+" · "+m.remoteSkillName, bodyW))
	level := strings.ToUpper(trust.Level)
	lines := []string{
		title,
		styles.PanelMeta.Render(truncatePlain("Skills over MCP · untrusted content · nothing written yet", bodyW)),
		"",
		styles.DialogContent.Render(truncatePlain("source: "+m.remoteSkillServer.Tool+"/"+m.remoteSkillServer.Name, bodyW)),
		styles.PanelMeta.Render(truncatePlain("sha256: "+trust.Digest, bodyW)),
	}
	if m.remoteSkillURI != "" {
		lines = append(lines, styles.PanelMeta.Render(truncatePlain("origin: "+m.remoteSkillURI, bodyW)))
	}
	lines = append(lines, styles.PanelMeta.Render(truncatePlain(fmt.Sprintf("bytes: %d · trust scan: %s", trust.Bytes, level), bodyW)))
	perms := "none declared"
	if len(trust.ToolPermissions) > 0 {
		perms = strings.Join(trust.ToolPermissions, ", ")
	}
	lines = append(lines, styles.PanelMeta.Render(truncatePlain("tool permissions: "+perms, bodyW)))
	if len(trust.Findings) == 0 {
		lines = append(lines, styles.PanelMeta.Render(truncatePlain("scan: no trust signals found (content is still untrusted until you confirm)", bodyW)))
	} else {
		lines = append(lines, "")
		maxFindings := m.height - 16
		if maxFindings < 2 {
			maxFindings = 2
		}
		if len(trust.Findings) > maxFindings {
			trust.Findings = trust.Findings[:maxFindings]
		}
		for _, f := range trust.Findings {
			line := fmt.Sprintf("[%s] %s: %s", f.Severity, f.Category, f.Message)
			if f.Line > 0 {
				line += fmt.Sprintf(" (line %d)", f.Line)
			}
			text := truncatePlain(line, bodyW)
			if f.Severity == "high" {
				lines = append(lines, styles.StatusErr.Render(text))
			} else {
				lines = append(lines, styles.StatusWarn.Render(text))
			}
		}
	}
	previewLines := strings.Split(m.remoteSkillContent, "\n")
	if len(previewLines) > 0 {
		lines = append(lines, "", styles.PanelMeta.Render("Preview:"))
		maxPreview := 5
		if m.height < 30 {
			maxPreview = 2
		}
		for i, ln := range previewLines {
			if i >= maxPreview {
				lines = append(lines, styles.PanelMeta.Render(truncatePlain("  …", bodyW)))
				break
			}
			lines = append(lines, styles.DialogContent.Render(truncatePlain("  "+strings.TrimRight(ln, "\r"), bodyW)))
		}
	}
	lines = append(lines, "", styles.EmptyHint.Render(truncatePlain("y trust and import to canonical skills · esc cancel", bodyW)))
	return styles.DialogBox.Render(strings.Join(lines, "\n"))
}

// openPlugins opens a read-only inventory of installed Claude Code plugins.
func (m *Model) openPlugins() {
	if len(m.sc.Snapshot().Plugins) == 0 {
		m.statusMsg = "No Claude Code plugins detected under ~/.claude/plugins"
		return
	}
	m.pluginSel = 0
	m.openOverlay(overlayPlugins)
}

func (m Model) pluginsKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	plugins := m.sc.Snapshot().Plugins
	if m.pluginSel < 0 {
		m.pluginSel = 0
	}
	switch msg.String() {
	case "up", "k":
		if len(plugins) > 0 {
			m.pluginSel = (m.pluginSel - 1 + len(plugins)) % len(plugins)
		}
	case "down", "j":
		if len(plugins) > 0 {
			m.pluginSel = (m.pluginSel + 1) % len(plugins)
		}
	case "esc", "q", "enter":
		m.closeTopOverlay()
	}
	return m, nil
}

func (m Model) pluginsView() string {
	bodyW := overlayBodyWidth(m)
	plugins := m.sc.Snapshot().Plugins
	lines := []string{
		styles.DialogTitle.Render("Claude Code plugins"),
		styles.PanelMeta.Render(truncatePlain(fmt.Sprintf("%d installed · read-only inventory · change via /plugin", len(plugins)), bodyW)),
		"",
	}
	maxRows := m.height - 16
	if maxRows < 3 {
		maxRows = 3
	}
	start := 0
	if m.pluginSel >= maxRows {
		start = m.pluginSel - maxRows + 1
	}
	if start > len(plugins)-maxRows {
		start = len(plugins) - maxRows
	}
	if start < 0 {
		start = 0
	}
	end := start + maxRows
	if end > len(plugins) {
		end = len(plugins)
	}
	if start > 0 {
		lines = append(lines, styles.PanelMeta.Render(fmt.Sprintf("  ↑ %d more above", start)))
	}
	for i := start; i < end; i++ {
		p := plugins[i]
		label := p.Name
		if p.Version != "" {
			label += " " + p.Version
		}
		if p.Marketplace != "" {
			label += " · " + p.Marketplace
		}
		if i == m.pluginSel {
			lines = append(lines, styles.SelRow.Render(" "+padOrTruncate(label, bodyW-2)+" "))
		} else {
			lines = append(lines, styles.DialogContent.Render(truncatePlain("  "+label, bodyW)))
		}
	}
	if end < len(plugins) {
		lines = append(lines, styles.PanelMeta.Render(fmt.Sprintf("  ↓ %d more below", len(plugins)-end)))
	}
	if m.pluginSel >= 0 && m.pluginSel < len(plugins) {
		p := plugins[m.pluginSel]
		lines = append(lines, "", styles.SectionHead.Render("Bundled components"))
		add := func(k string, vals []string) {
			if len(vals) == 0 {
				return
			}
			lines = append(lines, styles.DialogContent.Render(truncatePlain(k+": "+strings.Join(vals, ", "), bodyW)))
		}
		add("MCP servers", p.MCPServers)
		add("Skills", p.Skills)
		add("Agents", p.Agents)
		if len(p.MCPServers)+len(p.Skills)+len(p.Agents) == 0 {
			lines = append(lines, styles.PanelMeta.Render("No bundled MCP servers, skills, or agents"))
		}
		if p.Path != "" {
			lines = append(lines, styles.PanelMeta.Render(truncatePlain("Path: "+displayPath(m.sc.Home(), p.Path), bodyW)))
		}
	}
	lines = append(lines, "", styles.EmptyHint.Render(truncatePlain("↑↓ select · esc closes · read-only (edit through /plugin)", bodyW)))
	return styles.DialogBox.Render(strings.Join(lines, "\n"))
}
