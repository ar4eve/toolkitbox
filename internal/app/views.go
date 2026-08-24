package app

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/toolkitbox/toolkitbox/internal/config"
	"github.com/toolkitbox/toolkitbox/internal/ui/styles"
)

func (m Model) contentBudget() int {
	header := lipgloss.Height(m.renderHeader())
	footer := lipgloss.Height(m.renderFooter())
	status := 1
	decor := 6
	budget := m.height - header - footer - status - decor
	if budget < 1 {
		return 1
	}
	return budget
}

func (m Model) View() string {
	if m.loading && len(m.sc.Tools()) == 0 {
		return styles.AppStyle.Render(m.loadingView())
	}
	if m.showHelp {
		return styles.AppStyle.Render(m.helpView())
	}
	if m.showConfirm {
		return styles.AppStyle.Render(m.confirmView())
	}

	var content string
	switch m.activeTab {
	case TabTools:
		content = m.renderToolsView()
	case TabMCPs:
		content = m.renderMCPsView()
	default:
		content = m.renderSkillsView()
	}

	body := lipgloss.JoinVertical(lipgloss.Top,
		m.renderHeader(),
		content,
		m.renderStatusLine(),
	)
	if m.width > 0 {
		body = lipgloss.NewStyle().Width(m.width).Render(body)
	}
	return styles.AppStyle.Render(body + "\n" + m.renderFooter())
}

func (m Model) renderHeader() string {
	tabs := []string{
		fmt.Sprintf("Tools (%d)", len(m.sc.Tools())),
		fmt.Sprintf("MCPs (%d)", len(m.sc.MCPServers())),
		fmt.Sprintf("Skills (%d)", len(m.sc.Skills())),
	}
	items := make([]string, 0, len(tabs))
	for i, tab := range tabs {
		if Tab(i) == m.activeTab {
			items = append(items, styles.TabActive.Render(tab))
		} else {
			items = append(items, styles.TabNormal.Render(tab))
		}
	}
	header := styles.TabContainer.Render(lipgloss.JoinHorizontal(lipgloss.Top, items...))
	if m.searching {
		cursor := "█"
		header += "\n" + styles.SearchBar.Render(styles.SearchPrompt.Render(" / ")+m.searchQuery+cursor)
	} else if m.refreshing {
		header += "\n" + styles.StatusBar.Render(styles.HelpText.Render("Refreshing..."))
	}
	return header
}

func (m Model) renderStatusLine() string {
	line := ""
	switch {
	case m.errorMsg != "":
		line = styles.StatusErrorText.Render(" ✘ " + m.errorMsg)
	case m.statusMsg != "":
		line = styles.StatusInfoText.Render(" ✔ " + m.statusMsg)
	default:
		hint := "Press ? for help"
		if desc, ok := m.sc.HistoryTopDesc(); ok {
			hint += " · u to undo: " + desc
		}
		line = styles.StatusBar.Render(styles.HelpText.Render(" " + hint))
	}
	return line
}

func (m Model) renderFooter() string {
	hints := []string{
		styles.HelpKey.Render("↑↓") + styles.HelpText.Render("Navigate"),
		styles.HelpKey.Render("Space") + styles.HelpText.Render("Toggle"),
		styles.HelpKey.Render("/") + styles.HelpText.Render("Search"),
		styles.HelpKey.Render("a") + styles.HelpText.Render("All"),
		styles.HelpKey.Render("u") + styles.HelpText.Render("Undo"),
		styles.HelpKey.Render("r") + styles.HelpText.Render("Refresh"),
		styles.HelpKey.Render("?") + styles.HelpText.Render("Help"),
		styles.HelpKey.Render("q") + styles.HelpText.Render("Quit"),
	}
	return styles.FooterStyle.Render(lipgloss.JoinHorizontal(lipgloss.Top, hints...))
}

func (m Model) renderToolsView() string {
	refs := m.filteredToolRefs()
	rows := make([]string, 0, len(refs)+2)
	rows = append(rows, styles.ListTitle.Render("AI Coding Tools"))
	for pos, r := range refs {
		rows = append(rows, m.renderToolRow(m.sc.Tools()[r.idx], pos == m.sel[TabTools]))
	}
	return m.renderListFrame(rows, refs, TabTools)
}

func (m Model) renderMCPsView() string {
	refs := m.filteredMCPRefs()
	rows := make([]string, 0, len(refs)+2)
	rows = append(rows, styles.ListTitle.Render("MCP Servers"))
	for pos, r := range refs {
		rows = append(rows, m.renderMCPRow(m.sc.MCPServers()[r.idx], pos == m.sel[TabMCPs]))
	}
	return m.renderListFrame(rows, refs, TabMCPs)
}

func (m Model) renderSkillsView() string {
	refs := m.filteredSkillRefs()
	rows := make([]string, 0, len(refs)+2)
	rows = append(rows, styles.ListTitle.Render("Skills"))
	for pos, r := range refs {
		rows = append(rows, m.renderSkillRow(m.sc.Skills()[r.idx], pos == m.sel[TabSkills]))
	}
	return m.renderListFrame(rows, refs, TabSkills)
}

func (m Model) renderListFrame(rows []string, refs []ref, tab Tab) string {
	if len(refs) == 0 {
		msg := map[Tab]string{
			TabTools:  "No tools detected",
			TabMCPs:   "No MCP servers configured",
			TabSkills: "No skills installed",
		}[tab]
		rows = append(rows, styles.ListItem.Render(
			lipgloss.NewStyle().Foreground(styles.TextMuted).Render(msg),
		))
		return styles.ListContainer.Render(strings.Join(rows, "\n"))
	}

	start := m.scroll[tab]
	visible := m.visibleItems()
	end := start + visible
	if end > len(refs) {
		end = len(refs)
	}

	windowRows := append([]string{rows[0]}, rows[start+1:end+1]...)
	if end < len(refs) || start > 0 {
		pos := fmt.Sprintf("%d-%d of %d", start+1, end, len(refs))
		windowRows = append(windowRows, styles.StatusBar.Render(styles.HelpText.Render("  ⋮ "+pos)))
	}
	return styles.ListContainer.Render(strings.Join(windowRows, "\n"))
}

func (m Model) renderToolRow(tool config.Tool, selected bool) string {
	style := styles.ListItem
	if selected {
		style = styles.ListItemActive
	}

	title := tool.DisplayName
	if !tool.Installed {
		title += " (not installed)"
	}
	if tool.HasConfigDrift {
		title += "  " + styles.BadgeDrift.Render("⚠ drift")
	}

	errCount := 0
	for _, e := range m.sc.Errors() {
		if e.Tool == tool.Name {
			errCount++
		}
	}

	mcpStatus := fmt.Sprintf("MCP %d/%d", tool.EnabledMCPCount, len(tool.MCPServers))
	skillStatus := fmt.Sprintf("Skills %d", len(tool.Skills))
	status := lipgloss.JoinHorizontal(
		lipgloss.Left,
		styles.StatusDot.Foreground(styles.StatusIdle).Render("●"),
		styles.StatusIndicator.Render(" "+mcpStatus),
		"   ",
		styles.StatusDot.Foreground(styles.StatusIdle).Render("●"),
		styles.StatusIndicator.Render(" "+skillStatus),
	)
	if errCount > 0 {
		status = lipgloss.JoinHorizontal(lipgloss.Left, status, "  ",
			styles.BadgeError.Render(fmt.Sprintf("✘ %d config error(s)", errCount)))
	}

	return style.Render(lipgloss.JoinVertical(lipgloss.Top,
		lipgloss.NewStyle().Bold(true).Render(title),
		status,
	))
}

func (m Model) renderMCPRow(server config.MCPServer, selected bool) string {
	style := styles.ListItem
	if selected {
		style = styles.ListItemActive
	}
	color := styles.StatusDisabled
	icon := "○"
	if server.Enabled {
		color = styles.StatusEnabled
		icon = "●"
	}
	name := lipgloss.NewStyle().Bold(true).Render(server.Name)
	toolTag := lipgloss.NewStyle().Foreground(styles.TextMuted).Render(" (" + server.Tool + ")")
	row := lipgloss.JoinHorizontal(lipgloss.Left,
		styles.StatusDot.Foreground(color).Render(icon), " ", name, toolTag)
	if server.Drift {
		row = lipgloss.JoinHorizontal(lipgloss.Left, row, "  ", styles.BadgeDrift.Render("⚠ drift"))
	}
	return style.Render(row)
}

func (m Model) renderSkillRow(skill config.Skill, selected bool) string {
	style := styles.ListItem
	if selected {
		style = styles.ListItemActive
	}
	color := styles.StatusDisabled
	icon := "○"
	if skill.Enabled {
		color = styles.StatusEnabled
		icon = "●"
	}
	desc := skill.Description
	if desc == "" {
		desc = "No description"
	}
	maxDesc := m.width - 14
	if maxDesc < 12 {
		maxDesc = 12
	}
	if len([]rune(desc)) > maxDesc {
		desc = string([]rune(desc)[:maxDesc])
	}
	return style.Render(lipgloss.JoinVertical(lipgloss.Top,
		lipgloss.JoinHorizontal(lipgloss.Left,
			styles.StatusDot.Foreground(color).Render(icon), " ",
			lipgloss.NewStyle().Bold(true).Render(skill.Name),
			lipgloss.NewStyle().Foreground(styles.TextMuted).Render(" ("+skill.Tool+")"),
		),
		lipgloss.NewStyle().Foreground(styles.TextSecondary).Render(desc),
	))
}

func (m Model) loadingView() string {
	return lipgloss.Place(40, 10, lipgloss.Center, lipgloss.Center,
		styles.HeaderStyle.Render("Loading..."))
}

func (m Model) helpView() string {
	items := []string{
		"Keyboard Shortcuts",
		"",
		"Navigation",
		"  ↑/↓ or j/k    Navigate list",
		"  g/G           Jump to top/bottom",
		"  t/m/s         Switch tabs (Tools/MCPs/Skills)",
		"",
		"Actions",
		"  Space         Toggle selection (confirm with Y)",
		"                  Tools tab: all MCPs of that tool",
		"                  MCPs tab: single server",
		"                  Skills tab: rename SKILL.md on/off",
		"  a             Toggle ALL listed MCP servers",
		"  u             Undo last change (restores backup)",
		"  r             Refresh scan",
		"",
		"Search",
		"  /             Start filtering",
		"  type          Filter list live",
		"  backspace     Delete a character",
		"  esc           Clear and close search",
		"",
		"Safety",
		"  Every write is backed up to ~/.toolkitbox/backups/",
		"  Commented configs are never rewritten",
		"  ⚠ drift marks servers defined differently across tools",
		"",
		"Other",
		"  ? or esc      Close this help",
		"  q / ctrl+c    Quit",
	}
	return styles.DialogBox.Width(64).Render(
		lipgloss.JoinVertical(lipgloss.Center,
			styles.DialogTitle.Render("Help"),
			styles.DialogContent.Render(strings.Join(items, "\n")),
		),
	)
}

func (m Model) confirmView() string {
	buttons := lipgloss.JoinHorizontal(lipgloss.Center,
		styles.ButtonActive.Render(" Y "),
		styles.ButtonNormal.Render(" N "),
	)
	note := ""
	if m.pending.kind == confirmUndo {
		note = styles.DialogContent.Render(
			lipgloss.NewStyle().Foreground(styles.TextMuted).Width(60).
				Render("Restores the most recent backup from ~/.toolkitbox/backups/"),
		)
	}
	parts := []string{
		styles.DialogTitle.Render("Confirm"),
		styles.DialogContent.Render(m.pending.label),
	}
	if note != "" {
		parts = append(parts, note)
	}
	parts = append(parts, buttons)
	return styles.DialogBox.Width(50).Render(lipgloss.JoinVertical(lipgloss.Center, parts...))
}
