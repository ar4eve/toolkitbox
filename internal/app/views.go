package app

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/toolkitbox/toolkitbox/internal/ui/styles"
)

const (
	tabToolsLabel  = "AI Coding Tools"
	tabMCPsLabel   = "MCP Servers"
	tabSkillsLabel = "Skills"
	tabAgentsLabel = "Agents"
	tabErrorsLabel = "Errors"
)

// chromeHeight: header + tabs + status + footer, plus the search line
// while a search is active.
func (m Model) chromeHeight() int {
	c := 4
	if m.searching {
		c++
	}
	return c
}

// panelRows is the number of text lines inside the list panel borders.
func (m Model) panelRows() int {
	rows := m.height - m.chromeHeight() - 2
	if rows < 1 {
		return 1
	}
	return rows
}

func (m Model) innerWidth() int {
	w := m.width - 4 // panel borders + horizontal padding
	if w < 10 {
		return 10
	}
	return w
}

func (m Model) View() string {
	if m.width <= 0 {
		m.width = 80
	}
	if m.height <= 0 {
		m.height = 24
	}

	switch {
	case m.loading && len(m.sc.Tools()) == 0:
		return m.centered(m.loadingView())
	case m.showHelp:
		return m.centered(m.helpView())
	case m.showConfirm:
		return m.centered(m.confirmView())
	case m.showDetail:
		return m.centered(m.detailView())
	case m.showMarket || m.marketLoading:
		return m.centered(m.marketView())
	}

	lines := []string{m.renderHeader(), m.renderTabs()}
	if m.searching {
		lines = append(lines, m.renderSearchLine())
	}
	lines = append(lines, m.renderActivePanel(), m.renderStatusLine(), m.renderFooter())
	body := strings.Join(lines, "\n")
	return styles.AppStyle.Width(m.width).Render(body)
}

func (m Model) centered(content string) string {
	return styles.AppStyle.Render(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content))
}

// padTwoZone places a right-aligned zone on the same line as left,
// filling the middle with spaces. Total width is returned exactly w.
func padTwoZone(leftStyled, leftPlain, rightStyled, rightPlain string, w int) string {
	lw := utf8.RuneCountInString(leftPlain)
	rw := utf8.RuneCountInString(rightPlain)
	avail := w - lw - 1
	if avail < 0 {
		return truncatePlain(leftPlain, w)
	}
	if rw > avail {
		rightPlain = truncatePlain(rightPlain, avail)
		rightStyled = styles.HeaderTotals.Render(rightPlain)
		rw = utf8.RuneCountInString(rightPlain)
	}
	gap := w - lw - rw
	if gap < 0 {
		gap = 0
	}
	return leftStyled + strings.Repeat(" ", gap) + rightStyled
}

func truncatePlain(s string, w int) string {
	if w <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= w {
		return s
	}
	if w == 1 {
		return "…"
	}
	return string(runes[:w-1]) + "…"
}

func padRight(s string, w int) string {
	n := utf8.RuneCountInString(s)
	if n >= w {
		return s
	}
	return s + strings.Repeat(" ", w-n)
}

func padOrTruncate(s string, w int) string {
	runes := []rune(s)
	if len(runes) > w {
		if w <= 1 {
			return string(runes[:w])
		}
		return string(runes[:w-1]) + "…"
	}
	return padRight(s, w)
}

func (m Model) renderHeader() string {
	installed := 0
	for _, t := range m.sc.Tools() {
		if t.Installed {
			installed++
		}
	}
	totals := fmt.Sprintf("%d/%d tools · %d/%d mcp · %d skills · %d agents",
		installed, len(m.sc.Tools()),
		m.sc.EnabledMCPServers(), len(m.sc.MCPServers()),
		len(m.sc.Skills()), len(m.sc.Agents()))
	left := styles.AppTitle.Render("◆ toolkitbox")
	right := styles.HeaderTotals.Render(totals)
	return padTwoZone(left, "◆ toolkitbox", right, totals, m.width)
}

func (m Model) renderTabs() string {
	tabs := []struct {
		label  string
		count  int
		active bool
	}{
		{"Tools", len(m.sc.Tools()), m.activeTab == TabTools},
		{"MCPs", len(m.sc.MCPServers()), m.activeTab == TabMCPs},
		{"Skills", len(m.sc.Skills()), m.activeTab == TabSkills},
		{"Agents", len(m.sc.Agents()), m.activeTab == TabAgents},
		{"Errors", len(m.sc.Errors()), m.activeTab == TabErrors},
	}
	parts := make([]string, 0, len(tabs))
	for _, t := range tabs {
		label := fmt.Sprintf(" %s %d ", t.label, t.count)
		if t.active {
			parts = append(parts, styles.TabActive.Render(label))
		} else {
			parts = append(parts, styles.TabInactive.Render(label))
		}
	}
	return " " + strings.Join(parts, " ")
}

func (m Model) renderSearchLine() string {
	q := truncatePlain(m.searchQuery, m.width-16)
	left := " / " + q + "█"
	count := fmt.Sprintf("%d/%d", len(m.currentRefs()), m.unfilteredTotal())
	// Both styles share the overlay background, so the line reads as one
	// bar with a dim live match count on the right.
	gap := m.width - 2 - utf8.RuneCountInString(left) - utf8.RuneCountInString(count)
	if gap < 1 {
		gap = 1
	}
	return " " + styles.SearchBar.Render(left+strings.Repeat(" ", gap)) +
		styles.SearchCount.Render(count)
}

// unfilteredTotal is the item count of the active tab before filtering.
func (m Model) unfilteredTotal() int {
	switch m.activeTab {
	case TabTools:
		return len(m.sc.Tools())
	case TabMCPs:
		return len(m.sc.MCPServers())
	case TabSkills:
		return len(m.sc.Skills())
	case TabAgents:
		return len(m.sc.Agents())
	case TabErrors:
		return len(m.sc.Errors())
	default:
		return 0
	}
}

// compact reports whether the terminal is too narrow for the right-hand
// detail zone. Below 100 columns rows show name + badges only; full
// details move to the inspect overlay (i). Floor supported: 80×24.
func (m Model) compact() bool {
	return m.width < 100
}

func (m Model) renderActivePanel() string {
	list := m.renderListOnly()
	if !m.sidePane() {
		return list
	}
	// Wide + tall terminals: live master-detail. The list keeps ~62% on
	// the left; the selected item's full details fill the right pane
	// instead of dead space (the `i` overlay remains for small screens).
	listW := m.width * 62 / 100
	if listW < 50 {
		listW = 50
	}
	detailW := m.width - listW
	if detailW < 30 {
		return list
	}
	lm := m
	lm.width = listW
	detail := m.renderSidePanel(detailW)
	return lipgloss.JoinHorizontal(lipgloss.Top, lm.renderListOnly(), detail)
}

// sidePane reports whether the terminal is large enough for the live
// detail pane beside the list.
func (m Model) sidePane() bool {
	return m.width >= 130 && m.height >= 34
}

// renderSidePanel draws the bordered detail pane for the current
// selection at the given total width.
func (m Model) renderSidePanel(w int) string {
	innerW := w - 4
	if innerW < 10 {
		innerW = 10
	}
	titleLine := padTwoZone(
		styles.PanelTitle.Render("Details"), "Details",
		styles.PanelMeta.Render("i for full"), "i for full",
		innerW,
	)
	rows := []string{titleLine}
	lines := m.detailLines(innerW)
	maxLines := m.panelRows() - 1
	if maxLines < 1 {
		maxLines = 1
	}
	overflow := 0
	if len(lines) > maxLines {
		overflow = len(lines) - maxLines
		lines = lines[:maxLines]
	}
	rows = append(rows, lines...)
	if overflow > 0 {
		rows = append(rows, styles.PanelMeta.Render(fmt.Sprintf("… +%d more (i)", overflow)))
	}
	for len(rows) < m.panelRows() {
		rows = append(rows, "")
	}
	rows = rows[:m.panelRows()]
	return styles.Panel.
		Width(w-2).
		Height(m.panelRows()).
		Padding(0, 1).
		Render(strings.Join(rows, "\n"))
}

func (m Model) renderListOnly() string {
	switch m.activeTab {
	case TabTools:
		return m.renderListPanel(tabToolsLabel, m.filteredToolRefs(), TabTools, m.renderToolRow)
	case TabMCPs:
		return m.renderListPanel(tabMCPsLabel, m.filteredMCPRefs(), TabMCPs, m.renderMCPRow)
	case TabSkills:
		return m.renderListPanel(tabSkillsLabel, m.filteredSkillRefs(), TabSkills, m.renderSkillRow)
	case TabAgents:
		return m.renderListPanel(tabAgentsLabel, m.filteredAgentRefs(), TabAgents, m.renderAgentRow)
	case TabErrors:
		return m.renderListPanel(tabErrorsLabel, m.filteredErrorRefs(), TabErrors, m.renderErrorRow)
	default:
		return m.renderListPanel(tabSkillsLabel, m.filteredSkillRefs(), TabSkills, m.renderSkillRow)
	}
}

// renderListPanel draws the bordered panel: a title line with scroll
// metadata, then the visible window of rows.
func (m Model) renderListPanel(title string, refs []ref, tab Tab, rowAt func(ref, bool) string) string {
	innerW := m.innerWidth()
	total := len(refs)
	visible := m.visibleItems()
	start := m.scroll[tab]
	end := start + visible
	if end > total {
		end = total
	}

	meta := "empty"
	if total > 0 {
		if visible >= total {
			meta = fmt.Sprintf("%d total", total)
		} else {
			meta = fmt.Sprintf("%d-%d of %d", start+1, end, total)
		}
		if state := m.tabStateMeta(tab, refs); state != "" {
			meta += " · " + state
		}
	}
	titleLine := padTwoZone(
		styles.PanelTitle.Render(title), title,
		styles.PanelMeta.Render(meta), meta,
		innerW,
	)

	rows := make([]string, 0, m.panelRows())
	rows = append(rows, titleLine)

	if total == 0 {
		msg, hint := m.emptyStateText(tab)
		rows = append(rows, "", m.centeredInWidth(styles.EmptyTitle.Render(msg), innerW))
		if hint != "" {
			rows = append(rows, m.centeredInWidth(styles.EmptyHint.Render(hint), innerW))
		}
	} else {
		for pos := start; pos < end; pos++ {
			rows = append(rows, rowAt(refs[pos], pos == m.sel[tab]))
		}
	}

	for len(rows) < m.panelRows() {
		rows = append(rows, "")
	}
	rows = rows[:m.panelRows()]

	return styles.Panel.
		Width(m.width-2).
		Height(m.panelRows()).
		Padding(0, 1).
		Render(strings.Join(rows, "\n"))
}

// tabStateMeta is the per-tab enable-state summary shown next to the
// scroll position: "9/17 installed", "12 on · 3 off", … Computed over the
// listed (possibly filtered) refs so it always describes what you see.
func (m Model) tabStateMeta(tab Tab, refs []ref) string {
	switch tab {
	case TabTools:
		installed := 0
		for _, r := range refs {
			if m.sc.Tools()[r.idx].Installed {
				installed++
			}
		}
		return fmt.Sprintf("%d/%d installed", installed, len(refs))
	case TabMCPs:
		on := 0
		for _, r := range refs {
			if m.sc.MCPServers()[r.idx].Enabled {
				on++
			}
		}
		return fmt.Sprintf("%d on · %d off", on, len(refs)-on)
	case TabSkills:
		on := 0
		for _, r := range refs {
			if m.sc.Skills()[r.idx].Enabled {
				on++
			}
		}
		return fmt.Sprintf("%d on · %d off", on, len(refs)-on)
	case TabAgents:
		on := 0
		for _, r := range refs {
			if m.sc.Agents()[r.idx].Enabled {
				on++
			}
		}
		return fmt.Sprintf("%d on · %d off", on, len(refs)-on)
	default:
		return ""
	}
}

func (m Model) centeredInWidth(s string, w int) string {
	gap := (w - utf8.RuneCountInString(s)) / 2
	if gap < 0 {
		gap = 0
	}
	return strings.Repeat(" ", gap) + s
}

func (m Model) emptyStateText(tab Tab) (string, string) {
	if m.searchQuery != "" {
		return "No matches", "esc clears the search · try tool:, drift, enabled filters"
	}
	switch tab {
	case TabTools:
		return "No coding tools detected", "tool configs appear here automatically"
	case TabMCPs:
		return "No MCP servers configured", "add servers to a tool config, then press r"
	case TabSkills:
		return "No skills installed", "skill folders with SKILL.md appear here"
	case TabAgents:
		return "No custom agents defined", "agent markdown files appear here (claude, opencode, gemini, copilot, kilo)"
	case TabErrors:
		return "No scan errors 🎉", "every config parsed — toggles stay backed up automatically"
	default:
		return "No skills installed", "skill folders with SKILL.md appear here"
	}
}

// buildRow assembles a full-width row: left zone (pre-styled), gap,
// right zone (plain detail, truncated to fit). Selected rows render as
// one uniformly-highlighted line across the full width.
func buildRow(styledLeft, plainLeft, right string, rightStyle lipgloss.Style, innerW int, selected bool) string {
	lw := utf8.RuneCountInString(plainLeft)
	rw := utf8.RuneCountInString(right)
	avail := innerW - lw - 2
	if avail < 0 {
		plainLeft = truncatePlain(plainLeft, innerW)
		styledLeft = styles.RowName.Render(plainLeft)
		lw = utf8.RuneCountInString(plainLeft)
		right = ""
		rw = 0
		avail = 0
	} else if rw > avail {
		right = truncatePlain(right, avail)
		rw = utf8.RuneCountInString(right)
	}
	gap := innerW - lw - rw
	if selected {
		return styles.SelRow.Render(plainLeft + strings.Repeat(" ", gap) + right)
	}
	return styledLeft + strings.Repeat(" ", gap) + rightStyle.Render(right)
}

func nameColumn(names []string, minW, maxW int) int {
	w := minW
	for _, n := range names {
		if l := utf8.RuneCountInString(n); l > w {
			w = l
		}
	}
	if w > maxW {
		w = maxW
	}
	return w
}

func (m Model) renderToolRow(r ref, selected bool) string {
	tool := m.sc.Tools()[r.idx]

	dot, dotPlain := styles.DotOn.Render("●"), "●"
	nameStyle := styles.RowName
	if !tool.Installed {
		dot, dotPlain = styles.DotOff.Render("·"), "·"
		nameStyle = styles.RowNameDim
	}

	name := padOrTruncate(tool.DisplayName, m.toolNameCol())
	plainLeft := dotPlain + " " + name
	styledLeft := dot + " " + nameStyle.Render(name)

	if tool.HasConfigDrift {
		styledLeft += "  " + styles.BadgeDrift.Render("⚠ drift")
		plainLeft += "  ⚠ drift"
	}
	if errCount := m.toolErrCount(tool.Name); errCount > 0 {
		badge := fmt.Sprintf("✘ %d", errCount)
		styledLeft += "  " + styles.BadgeError.Render(badge)
		plainLeft += "  " + badge
	}

	rightStyle := styles.RowDetail
	right := fmt.Sprintf("%d/%d mcp · %d skills · %s",
		tool.EnabledMCPCount, len(tool.MCPServers), len(tool.Skills), tool.ConfigPath)
	if m.compact() {
		// Narrow terminals: counts only — the config path is one `i` away.
		right = fmt.Sprintf("%d/%d mcp · %d skills",
			tool.EnabledMCPCount, len(tool.MCPServers), len(tool.Skills))
	}
	if !tool.Installed {
		right = "not installed"
		rightStyle = styles.RowDim
	}

	return buildRow(styledLeft, plainLeft, right, rightStyle, m.innerWidth(), selected)
}

func (m Model) renderMCPRow(r ref, selected bool) string {
	server := m.sc.MCPServers()[r.idx]

	dot := styles.DotOff.Render("○")
	dotPlain := "○"
	if server.Enabled {
		dot = styles.DotOn.Render("●")
		dotPlain = "●"
	}

	name := padOrTruncate(server.Name, m.mcpNameCol())
	plainLeft := dotPlain + " " + name
	styledLeft := dot + " " + styles.RowName.Render(name)

	if server.Drift {
		styledLeft += "  " + styles.BadgeDrift.Render("⚠ drift")
		plainLeft += "  ⚠ drift"
	}
	if server.Health == "ok" {
		styledLeft += "  " + styles.StatusOk.Render("✓ live")
		plainLeft += "  ✓ live"
	} else if server.Health == "fail" {
		styledLeft += "  " + styles.BadgeError.Render("✘ fail")
		plainLeft += "  ✘ fail"
	}

	detail := server.URL
	if server.Command != "" {
		detail = strings.Join(append([]string{server.Command}, server.Args...), " ")
	}
	right := server.Tool
	if server.Scope == "project" {
		right += " · project"
	}
	if detail != "" && !m.compact() {
		// Narrow terminals: tool attribution only — command/URL live
		// in the inspect overlay (i).
		right += " · " + detail
	}

	return buildRow(styledLeft, plainLeft, right, styles.RowDetail, m.innerWidth(), selected)
}

func (m Model) renderSkillRow(r ref, selected bool) string {
	skill := m.sc.Skills()[r.idx]

	dot := styles.DotOff.Render("○")
	dotPlain := "○"
	if skill.Enabled {
		dot = styles.DotOn.Render("●")
		dotPlain = "●"
	}

	name := padOrTruncate(skill.Name, m.skillNameCol())
	plainLeft := dotPlain + " " + name
	styledLeft := dot + " " + styles.RowName.Render(name)

	right := skill.Tool
	if skill.Description != "" && !m.compact() {
		// Narrow terminals: owning tool only — description is one `i` away.
		right += " · " + skill.Description
	} else if !m.compact() {
		right += " · no description"
	}

	return buildRow(styledLeft, plainLeft, right, styles.RowDetail, m.innerWidth(), selected)
}

func (m Model) renderAgentRow(r ref, selected bool) string {
	agent := m.sc.Agents()[r.idx]

	dot := styles.DotOff.Render("○")
	dotPlain := "○"
	if agent.Enabled {
		dot = styles.DotOn.Render("●")
		dotPlain = "●"
	}

	name := padOrTruncate(agent.Name, m.agentNameCol())
	plainLeft := dotPlain + " " + name
	styledLeft := dot + " " + styles.RowName.Render(name)

	right := agent.Tool
	if agent.Description != "" && !m.compact() {
		right += " · " + agent.Description
	} else if !m.compact() {
		right += " · no description"
	}

	return buildRow(styledLeft, plainLeft, right, styles.RowDetail, m.innerWidth(), selected)
}

func (m Model) toolNameCol() int {
	var names []string
	for _, r := range m.filteredToolRefs() {
		names = append(names, m.sc.Tools()[r.idx].DisplayName)
	}
	return nameColumn(names, 12, 22)
}

func (m Model) mcpNameCol() int {
	var names []string
	for _, r := range m.filteredMCPRefs() {
		names = append(names, m.sc.MCPServers()[r.idx].Name)
	}
	return nameColumn(names, 12, 28)
}

func (m Model) skillNameCol() int {
	var names []string
	for _, r := range m.filteredSkillRefs() {
		names = append(names, m.sc.Skills()[r.idx].Name)
	}
	return nameColumn(names, 12, 28)
}

func (m Model) agentNameCol() int {
	var names []string
	for _, r := range m.filteredAgentRefs() {
		names = append(names, m.sc.Agents()[r.idx].Name)
	}
	return nameColumn(names, 12, 28)
}

func (m Model) renderErrorRow(r ref, selected bool) string {
	se := m.sc.Errors()[r.idx]
	plainLeft := "✘ " + padOrTruncate(se.Tool, 12)
	styledLeft := styles.BadgeError.Render(plainLeft)
	errStr := se.Err.Error()
	if errStr == "" {
		errStr = "unknown error"
	}
	right := se.Path + " · " + errStr
	return buildRow(styledLeft, plainLeft, right, styles.RowDetail, m.innerWidth(), selected)
}

func (m Model) toolErrCount(toolName string) int {
	n := 0
	for _, e := range m.sc.Errors() {
		if e.Tool == toolName {
			n++
		}
	}
	return n
}

func (m Model) renderStatusLine() string {
	const prefix = " "
	switch {
	case m.errorMsg != "":
		msg := truncatePlain(m.errorMsg, m.width-4)
		return prefix + styles.StatusErr.Render("✘ "+msg)
	case m.statusMsg != "":
		msg := truncatePlain(m.statusMsg, m.width-4)
		return prefix + styles.StatusOk.Render("✔ "+msg)
	case m.refreshing || m.loading:
		msg := truncatePlain(m.spinFrame()+" Rescanning configs…", m.width-4)
		return prefix + styles.StatusHint.Render(msg)
	case m.healthPending:
		target := m.healthTarget
		if target == "" {
			target = "server"
		}
		msg := truncatePlain(m.spinFrame()+" Checking "+target+"…", m.width-4)
		return prefix + styles.StatusHint.Render(msg)
	case m.marketLoading:
		msg := truncatePlain(m.spinFrame()+" Searching skills.sh…", m.width-4)
		return prefix + styles.StatusHint.Render(msg)
	}
	if desc, ok := m.sc.HistoryTopDesc(); ok {
		msg := truncatePlain("↶ "+desc+" · u to undo", m.width-4)
		return prefix + styles.StatusHint.Render(msg)
	}
	// Idle but informative: persistent context segments (left) + undo
	// depth (right). The line is never blank, so panel math stays exact
	// and the user always sees live state at a glance.
	left, right := m.statusContext()
	return " " + padTwoZone(
		styles.StatusHint.Render(left), left,
		styles.StatusHint.Render(right), right,
		m.width-1,
	)
}

// statusContext returns the idle status-bar segments: per-tab live state
// on the left, undo depth on the right.
func (m Model) statusContext() (left, right string) {
	switch m.activeTab {
	case TabTools:
		installed := 0
		for _, t := range m.sc.Tools() {
			if t.Installed {
				installed++
			}
		}
		left = fmt.Sprintf("%d/%d tools installed", installed, len(m.sc.Tools()))
	case TabMCPs:
		on, drift := 0, 0
		for _, s := range m.sc.MCPServers() {
			if s.Enabled {
				on++
			}
			if s.Drift {
				drift++
			}
		}
		left = fmt.Sprintf("%d/%d on · %d drift", on, len(m.sc.MCPServers()), drift)
	case TabSkills:
		on := 0
		for _, s := range m.sc.Skills() {
			if s.Enabled {
				on++
			}
		}
		left = fmt.Sprintf("%d/%d skills on", on, len(m.sc.Skills()))
	case TabAgents:
		on := 0
		for _, a := range m.sc.Agents() {
			if a.Enabled {
				on++
			}
		}
		left = fmt.Sprintf("%d/%d agents on", on, len(m.sc.Agents()))
	case TabErrors:
		if n := len(m.sc.Errors()); n > 0 {
			left = fmt.Sprintf("%d errors · e opens in $EDITOR", n)
		} else {
			left = "no errors — all configs parse"
		}
	}
	if m.searchQuery != "" {
		left += fmt.Sprintf(" · /%s", truncatePlain(m.searchQuery, 18))
	}
	if n := m.sc.HistoryLen(); n > 0 {
		right = fmt.Sprintf("u undo (%d)", n)
	} else {
		right = "↶ clean"
	}
	return left, right
}

func (m Model) renderFooter() string {
	raw := keyHintsFor(m.activeTab, m.width)
	hints := make([]struct{ key, label string }, 0, len(raw))
	for _, kd := range raw {
		hints = append(hints, struct{ key, label string }{kd.Keys, kd.Desc})
	}
	var b strings.Builder
	b.WriteString(" ")
	used := 1
	for i, h := range hints {
		plain := h.key + " " + h.label
		sep := 0
		if i > 0 {
			sep = 3 // " · "
		}
		if used+sep+len([]rune(plain)) > m.width {
			break
		}
		if i > 0 {
			b.WriteString(styles.FooterLabel.Render(" · "))
		}
		b.WriteString(styles.FooterKey.Render(h.key))
		b.WriteString(styles.FooterLabel.Render(" " + h.label))
		used += sep + len([]rune(plain))
	}
	return b.String()
}

func (m Model) loadingView() string {
	return lipgloss.JoinVertical(lipgloss.Center,
		styles.AppTitle.Render(m.spinFrame()+" Scanning tools…"),
		styles.EmptyHint.Render("reading configs across your AI coding tools"),
	)
}

func (m Model) helpView() string {
	// single-source: group registry by Section, preserve order
	sectionOrder := []string{"Navigation", "Actions", "Search", "Safety", "Other"}
	grouped := map[string][][2]string{}
	for _, kd := range keyRegistry {
		grouped[kd.Section] = append(grouped[kd.Section], [2]string{kd.Keys, kd.Desc})
	}
	sections := make([]struct {
		title string
		rows  [][2]string
	}, 0, len(sectionOrder))
	for _, sec := range sectionOrder {
		if rows, ok := grouped[sec]; ok {
			sections = append(sections, struct {
				title string
				rows  [][2]string
			}{sec, rows})
		}
	}

	var sectionsText []string
	for _, sec := range sections {
		var b strings.Builder
		b.WriteString(styles.PanelTitle.Render(sec.title) + "\n")
		for _, row := range sec.rows {
			if row[0] != "" {
				b.WriteString(styles.FooterKey.Render(padRight(row[0], 18)))
			} else {
				b.WriteString(strings.Repeat(" ", 18))
			}
			b.WriteString(styles.DialogContent.Render(row[1]))
			b.WriteString("\n")
		}
		sectionsText = append(sectionsText, strings.TrimRight(b.String(), "\n"))
	}

	// Wide terminals (≥120): two-column help via JoinHorizontal, sections
	// split to balance column height. Narrow: single scrolling column.
	if m.width >= 120 && len(sectionsText) > 1 {
		mid := len(sectionsText) / 2
		left := strings.Join(sectionsText[:mid], "\n\n")
		right := strings.Join(sectionsText[mid:], "\n\n")
		cols := lipgloss.JoinHorizontal(lipgloss.Top, left, "    ", right)
		return styles.DialogBox.Render(
			styles.DialogTitle.Render("toolkitbox — help") + "\n\n" + cols,
		)
	}

	return styles.DialogBox.Render(
		styles.DialogTitle.Render("toolkitbox — help") + "\n\n" + strings.Join(sectionsText, "\n\n"),
	)
}

func (m Model) marketView() string {
	title := styles.DialogTitle.Render("skills.sh marketplace")
	var body string
	switch {
	case m.marketLoading:
		body = styles.DialogContent.Render(m.spinFrame() + " Searching for \"" + m.searchQuery + "\"…")
	case m.marketErr != "":
		body = styles.StatusErr.Render("✘ " + truncatePlain(m.marketErr, 60))
	default:
		if len(m.marketItems) == 0 {
			body = styles.DialogContent.Render("No results for \"" + m.marketQuery + "\"")
		} else {
			rows := make([]string, 0, len(m.marketItems))
			for i, it := range m.marketItems {
				if i >= 10 {
					break
				}
				name := padOrTruncate(it.Name, 28)
				desc := truncatePlain(it.Description, 44)
				line := name + "  " + desc
				if it.InstallCmd != "" {
					line += "\n    " + truncatePlain(it.InstallCmd, 64)
				} else if it.Repo != "" {
					line += "\n    " + truncatePlain(it.Repo, 64)
				}
				rows = append(rows, styles.DialogContent.Render(line))
			}
			body = strings.Join(rows, "\n")
		}
	}
	hint := styles.EmptyHint.Render(fmt.Sprintf("%d result(s) · any key closes · install cmd shown per skill", len(m.marketItems)))
	return styles.DialogBox.Render(title + "\n\n" + body + "\n\n" + hint)
}

func (m Model) confirmView() string {
	buttons := lipgloss.JoinHorizontal(lipgloss.Center,
		styles.ButtonActive.Render(" y "),
		" ",
		styles.ButtonNormal.Render(" n "),
	)
	parts := []string{
		styles.DialogTitle.Render("Confirm"),
		"",
		styles.DialogContent.Render(m.pending.label),
	}
	if m.pending.kind == confirmUndo {
		parts = append(parts, "",
			styles.StatusHint.Render("restores the most recent backup from ~/.toolkitbox/backups/"))
	}
	parts = append(parts, "", buttons)
	return styles.DialogBox.Render(lipgloss.JoinVertical(lipgloss.Center, parts...))
}
