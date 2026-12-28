package app

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

const (
	tabToolsLabel  = "AI Coding Tools"
	tabMCPsLabel   = "MCP Servers"
	tabSkillsLabel = "Skills"
	tabAgentsLabel = "Agents"
	tabErrorsLabel = "Errors"
	tabAuditLabel  = "Audit Findings"
)

// chromeHeight: header + nav + filter + top rule + section title —
// the lines above the table header. The filter bar is now always
// visible (persistent wayfinding, not a modal line), so chrome is
// stable and mouse clicks never shift. Sidebar mode (width>=110)
// folds nav into the left column, saving one vertical line.
func (m Model) chromeHeight() int {
	if m.sidebarMode() {
		// header + filter + rule (nav lives inside the panel)
		return 3
	}
	return 5
}

// sidebarMode reports wide-terminal IDE layout: persistent left nav
// instead of top tabs. Threshold 110 keeps 80-col terminals on the
// classic layout while most modern terminals get the sidebar.
func (m Model) sidebarMode() bool {
	return m.width >= 110
}

// panelRows is the number of text lines in the list block:
// title + table window + blank fill. Rules, status and footer take
// the rest: header(1)+nav?(1)+filter(1)+2 rules+status(1)+footer(1).
func (m Model) panelRows() int {
	chrome := m.chromeHeight()
	rows := m.height - chrome - 2
	if m.sidebarMode() {
		rows = m.height - chrome - 3
		if rows < 1 {
			return 1
		}
		return rows
	}
	if rows < 1 {
		return 1
	}
	return rows
}

func (m Model) innerWidth() int {
	// No panel boxes anymore: one gutter column on the left, content
	// fills the rest. Tables size their columns from this budget.
	w := m.width - 2 // left gutter + right edge
	if w < 10 {
		return 10
	}
	return w
}

func (m Model) View() tea.View {
	if m.width <= 0 {
		m.width = 80
	}
	if m.height <= 0 {
		m.height = 24
	}

	var content string
	switch {
	case m.loading && len(m.sc.Tools()) == 0:
		content = m.centered(m.loadingView())
	case m.showPalette:
		content = m.centered(m.paletteView())
	case m.showDetail:
		content = m.centered(m.detailView())
	case m.showMarket || m.marketLoading:
		content = m.centered(m.marketView())
	case m.showCatalog:
		content = m.centered(m.catalogView())
	case m.showInstall:
		content = m.centered(m.installView())
	case m.showServerEdit:
		content = m.centered(m.serverEditView())
	case m.showServerImport:
		content = m.centered(m.serverImportView())
	case m.showPresets:
		content = m.centered(m.presetsView())
	case m.showSync:
		content = m.centered(m.syncView())
	case m.showProfiles:
		content = m.centered(m.profilesView())
	case m.showLog:
		content = m.centered(m.logView())
	case m.showToolFilter:
		content = m.centered(m.toolFilterView())
	case m.showRemoteSkills:
		content = m.centered(m.remoteSkillsView())
	case m.showPlugins:
		content = m.centered(m.pluginsView())
	case m.showSettings:
		content = m.centered(m.settingsView())
	case m.showAI:
		content = m.centered(m.aiView())
	case m.showWelcome:
		content = m.centered(m.welcomeView())
	case m.showHelp:
		content = m.centered(m.helpView())
	case m.showConfirm:
		content = m.centered(m.confirmView())
	default:
		lines := []string{m.renderHeader()}
		if !m.sidebarMode() {
			lines = append(lines, m.renderTabs())
		}
		lines = append(lines, m.renderFilterBar(), m.renderRule(), m.renderActivePanel(), m.renderRule(), m.renderStatusLine(), m.renderFooter())
		body := strings.Join(lines, "\n")
		content = styles.AppStyle.Width(m.width).Render(body)
	}

	// v2: terminal modes are declarative View fields, not program
	// options/commands. TTY input handling is automatic.
	v := tea.NewView(content)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func (m Model) centered(content string) string {
	return styles.AppStyle.Render(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content))
}

// padTwoZone places a right-aligned zone on the same line as left,
// filling the middle with spaces. Total width is exactly w CELLS:
// measured with lipgloss.Width, not rune count, because Warp and other
// terminals render some glyphs (· │ ─ ◆ …) at widths rune math misses —
// rune math overflows the line, wraps, and scrambles the sections.
func padTwoZone(leftStyled, leftPlain, rightStyled, rightPlain string, w int) string {
	lw := lipgloss.Width(leftPlain)
	rw := lipgloss.Width(rightPlain)
	avail := w - lw - 1
	if avail < 0 {
		return truncateCells(leftPlain, w)
	}
	if rw > avail {
		rightPlain = truncateCells(rightPlain, avail)
		rightStyled = styles.HeaderTotals.Render(rightPlain)
		rw = lipgloss.Width(rightPlain)
	}
	gap := w - lw - rw
	if gap < 0 {
		gap = 0
	}
	return leftStyled + strings.Repeat(" ", gap) + rightStyled
}

// truncateCells shortens s to at most w CELLS, ending with … when cut.
// Cell-aware: wide glyphs count their display width so the result never
// overflows the terminal and wraps (the Warp scramble).
func truncateCells(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	if w == 1 {
		return "…"
	}
	var b strings.Builder
	used := 0
	for _, r := range s {
		cw := lipgloss.Width(string(r))
		if cw < 1 {
			cw = 1
		}
		if used+cw > w-1 {
			break
		}
		b.WriteRune(r)
		used += cw
	}
	return b.String() + "…"
}

func truncatePlain(s string, w int) string {
	return truncateCells(s, w)
}

func padRight(s string, w int) string {
	n := lipgloss.Width(s)
	if n >= w {
		return s
	}
	return s + strings.Repeat(" ", w-n)
}

// padFull pads a styled chrome line with plain spaces to exactly w
// visual cells so header/tabs/status/footer are full-bleed: trailing
// spaces stay transparent so the terminal paints one uniform surface.
func padFull(s string, w int) string {
	vw := lipgloss.Width(s)
	if vw >= w {
		return s
	}
	return s + strings.Repeat(" ", w-vw)
}

func padOrTruncate(s string, w int) string {
	if lipgloss.Width(s) > w {
		if w <= 1 {
			rs := []rune(s)
			return string(rs[:w])
		}
		return truncateCells(s, w)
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
	tools := fmt.Sprintf("%d/%d", installed, len(m.sc.Tools()))
	mcp := fmt.Sprintf("%d/%d", m.sc.EnabledMCPServers(), len(m.sc.MCPServers()))
	skills := fmt.Sprintf("%d", len(m.sc.Skills()))
	agents := fmt.Sprintf("%d", len(m.sc.Agents()))
	// Numbers read bright; fractions glow green when complete and
	// drift would glow amber — color carries state, not decoration.
	toolsNum := styles.HeaderNum.Render(tools)
	if installed == len(m.sc.Tools()) && installed > 0 {
		toolsNum = styles.HeaderGood.Render(tools)
	}
	mcpNum := styles.HeaderNum.Render(mcp)
	if m.sc.EnabledMCPServers() == len(m.sc.MCPServers()) && len(m.sc.MCPServers()) > 0 {
		mcpNum = styles.HeaderGood.Render(mcp)
	}
	totals := tools + " tools · " + mcp + " mcp · " + skills + " skills · " + agents + " agents"
	right := toolsNum + styles.HeaderTotals.Render(" tools · ") +
		mcpNum + styles.HeaderTotals.Render(" mcp · ") +
		styles.HeaderNum.Render(skills) + styles.HeaderTotals.Render(" skills · ") +
		styles.HeaderNum.Render(agents) + styles.HeaderTotals.Render(" agents")
	leftPlain := " ◆ toolkitbox "
	return padFull(padTwoZone(
		styles.LogoBadge.Render(leftPlain), leftPlain,
		right, totals,
		m.width,
	), m.width)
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
		{"Audit", len(m.auditFindings()), m.activeTab == TabAudit},
	}
	parts := make([]string, 0, len(tabs))
	for _, t := range tabs {
		if t.active {
			// Active tab: bright label + accent count, no block.
			// Borderless navigation reads as tabs, not buttons.
			parts = append(parts,
				styles.TabActive.Render(" "+t.label+" ")+
					styles.TabActiveCount.Render(fmt.Sprintf("%d ", t.count)))
		} else {
			// Inactive tabs split name/count brightness so the bar
			// reads as navigation, not one gray block.
			parts = append(parts,
				styles.TabInactive.Render(" "+t.label+" ")+
					styles.TabCount.Render(fmt.Sprintf("%d ", t.count)))
		}
	}
	return padFull(" "+strings.Join(parts, " "), m.width)
}

// renderFilterBar is always visible: while searching it hosts the
// live text field; idle it shows the query (or hint) + match counts.
// Persistent wayfinding beats a modal line that shifts layout.
func (m Model) renderFilterBar() string {
	count := fmt.Sprintf("%d/%d", len(m.currentRefs()), m.unfilteredTotal())
	if m.searching {
		return m.renderSearchLine()
	}
	q := strings.TrimSpace(m.searchQuery)
	hint := "/ type to filter"
	if q != "" {
		hint = "/" + truncatePlain(q, 28)
	}
	left := " " + styles.PanelMeta.Render("Filter ") + styles.DialogContent.Render(hint)
	right := count
	if n := m.markCount(); n > 0 && m.activeTab == TabMCPs {
		right += fmt.Sprintf(" · %d marked (a applies)", n)
	}
	w := m.width
	gap := w - lipgloss.Width(left) - lipgloss.Width(right) - 1
	if gap < 1 {
		gap = 1
	}
	line := left + strings.Repeat(" ", gap) + styles.SearchCount.Render(right)
	return padFull(line, w)
}

func (m Model) renderSearchLine() string {
	count := fmt.Sprintf("%d/%d", len(m.currentRefs()), m.unfilteredTotal())
	// Render the text field on a copy: width depends on the count label
	// and the field must not mutate model state from View().
	inp := m.searchInput
	// SetWidth sizes the text area only: the rendered field adds
	// the 2-rune prompt plus the cursor cell on top.
	avail := m.width - 2 - lipgloss.Width(count) - 1 - 3
	if avail < 10 {
		avail = 10
	}
	inp.SetWidth(avail)
	field := inp.View()
	// The field's cursor sequences can make width engines disagree
	// by a column or two: shrink the gap until the assembled line
	// provably fits, so the AppStyle Width never word-wraps it.
	gap := m.width - 2 - lipgloss.Width(field) - lipgloss.Width(count)
	for gap > 1 {
		line := " " + field + strings.Repeat(" ", gap) + count
		if lipgloss.Width(line) <= m.width {
			break
		}
		gap--
	}
	if gap < 1 {
		gap = 1
	}
	return " " + styles.SearchBar.Render(field+strings.Repeat(" ", gap)) +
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
	case TabAudit:
		return len(m.auditFindings())
	default:
		return 0
	}
}

// renderRule is the full-width hairline dividing chrome from content.
// Borderless sections read as one surface; rules do the separating.
func (m Model) renderRule() string {
	return styles.Rule.Render(strings.Repeat("─", m.width))
}

// fitLine left-gutters a styled content line and pads it to exactly the
// block width so selection bars and rules span edge to edge.
func fitLine(s string, blockW int) string {
	vw := lipgloss.Width(s)
	avail := blockW - 1 - vw
	if avail < 0 {
		return " " + s
	}
	return " " + s + strings.Repeat(" ", avail)
}

func (m Model) renderActivePanel() string {
	// Sidebar IDE layout: nav | list | detail. Narrow keeps the
	// classic single-column list (+ detail when room).
	if m.sidebarMode() {
		return m.renderSidebarPanel()
	}
	listW := m.width
	detailW := 0
	if m.sidePane() {
		listW = m.width * 62 / 100
		if listW < 50 {
			listW = 50
		}
		detailW = m.width - listW - 3
		if detailW < 30 {
			listW, detailW = m.width, 0
		}
	}
	lm := m
	lm.width = listW
	list := lm.renderListOnly()
	if detailW <= 0 {
		return list
	}
	sep := make([]string, 0, m.panelRows())
	for range m.panelRows() {
		sep = append(sep, styles.Rule.Render(" │ "))
	}
	detail := m.renderSidePanel(detailW)
	return lipgloss.JoinHorizontal(lipgloss.Top, list, strings.Join(sep, "\n"), detail)
}

// renderSidebarPanel draws nav | list | detail in one row. Widths:
// nav 22, detail ~38% when sidePane, list gets the rest. Every
// column is padded to panelRows so the rules above/below stay exact.
func (m Model) renderSidebarPanel() string {
	navW := 22
	detailW := 0
	if m.sidePane() {
		detailW = m.width * 36 / 100
		if detailW < 32 {
			detailW = 32
		}
		if detailW > 52 {
			detailW = 52
		}
	}
	listW := m.width - navW - 3
	if detailW > 0 {
		listW -= detailW + 3
	}
	if listW < 40 {
		// Fall back gracefully: squeeze detail first, then nav.
		if detailW > 0 {
			detailW = 0
			listW = m.width - navW - 3
		}
		if listW < 40 {
			return m.renderListOnly()
		}
	}
	nm := m
	nm.width = navW
	nav := nm.renderSidebar(navW)
	lm := m
	lm.width = listW
	list := lm.renderListOnly()
	sep := make([]string, 0, m.panelRows())
	for range m.panelRows() {
		sep = append(sep, styles.Rule.Render(" │ "))
	}
	sepStr := strings.Join(sep, "\n")
	if detailW <= 0 {
		return lipgloss.JoinHorizontal(lipgloss.Top, nav, sepStr, list)
	}
	detail := m.renderSidePanel(detailW)
	return lipgloss.JoinHorizontal(lipgloss.Top, nav, sepStr, list, sepStr, detail)
}

// renderSidebar is the persistent section nav: icon + label + count,
// active row highlighted, drift/error badges inline. Numbers 1-5
// jump directly (see command.go).
func (m Model) renderSidebar(w int) string {
	type item struct {
		tab   Tab
		key   string
		label string
		count int
		badge string
	}
	drift := 0
	for _, s := range m.sc.MCPServers() {
		if s.Drift {
			drift++
		}
	}
	auditErrs, auditWarns, _ := m.auditCounts()
	items := []item{
		{TabTools, "1", "Tools", len(m.sc.Tools()), ""},
		{TabMCPs, "2", "MCPs", len(m.sc.MCPServers()), ""},
		{TabSkills, "3", "Skills", len(m.sc.Skills()), ""},
		{TabAgents, "4", "Agents", len(m.sc.Agents()), ""},
		{TabErrors, "5", "Errors", len(m.sc.Errors()), ""},
		{TabAudit, "6", "Audit", len(m.auditFindings()), ""},
	}
	if drift > 0 {
		items[1].badge = fmt.Sprintf("!%d", drift)
	}
	if n := auditErrs + auditWarns; n > 0 {
		items[5].badge = fmt.Sprintf("!%d", n)
	}
	rows := []string{fitLine("", w), fitLine(styles.PanelTitle.Render("Sections"), w), fitLine("", w)}
	for _, it := range items {
		label := fmt.Sprintf("%s %s", it.key, it.label)
		count := fmt.Sprintf("%d", it.count)
		if it.badge != "" {
			count += " " + it.badge
		}
		plain := label + " " + count
		// Cell-width pad first (ANSI escapes break width): Warp renders
		// some glyphs wider than their rune count, so rune math wraps.
		inner := w - 2
		gap := inner - lipgloss.Width(label) - lipgloss.Width(count)
		if gap < 1 {
			gap = 1
		}
		row := label + strings.Repeat(" ", gap) + count
		_ = plain
		if it.tab == m.activeTab {
			rows = append(rows, fitLine(styles.SelRow.Render(padOrTruncate(row, inner-2)), w))
		} else if (it.tab == TabErrors && it.count > 0) || (it.tab == TabAudit && auditErrs > 0) {
			rows = append(rows, fitLine(styles.BadgeError.Render(padOrTruncate(row, inner)), w))
		} else {
			rows = append(rows, fitLine(styles.RowDetail.Render(padOrTruncate(row, inner)), w))
		}
	}
	// Contextual two-line wayfinding pinned near the bottom, matching the
	// active section instead of repeating MCP-only hints everywhere.
	for len(rows) < m.panelRows()-2 {
		rows = append(rows, fitLine("", w))
	}
	hint1, hint2 := m.sidebarHints()
	if n := m.markCount(); n > 0 && m.activeTab == TabMCPs {
		hint1 = fmt.Sprintf("%d marked · a apply", n)
	}
	inner := w - 2
	rows = append(rows, fitLine(styles.PanelMeta.Render(padOrTruncate(hint1, inner)), w))
	rows = append(rows, fitLine(styles.PanelMeta.Render(padOrTruncate(hint2, inner)), w))
	for len(rows) < m.panelRows() {
		rows = append(rows, fitLine("", w))
	}
	return strings.Join(rows[:m.panelRows()], "\n")
}

// sidebarHints returns two concise context lines for the sidebar footer,
// tailored to the active section (no irrelevant mark/sync hints).
func (m Model) sidebarHints() (string, string) {
	switch m.activeTab {
	case TabTools:
		return "enter opens MCPs", "K catalog · S sync"
	case TabMCPs:
		return "x mark · a apply", "S sync · H health"
	case TabSkills:
		return "B browse · K catalog", "S sync · U update"
	case TabAgents:
		return "space toggles", "r reload · : cmds"
	case TabErrors:
		return "e opens file", "read-only · ? keys"
	case TabAudit:
		return "ctrl+h probes all", "read-only · ? keys"
	default:
		return ": commands", "? keys · q quit"
	}
}

// sidePane reports whether the terminal fits the live detail pane.
// Lowered from 130×34 → 100×24 so most real terminals get
// master-detail instead of an inspect-only workflow.
func (m Model) sidePane() bool {
	return m.width >= 100 && m.height >= 24
}

// renderSidePanel draws the borderless detail column for the current
// selection at the given total width: title line, detail lines, blank
// fill, and a wayfinding hint pinned to the bottom row.
func (m Model) renderSidePanel(w int) string {
	innerW := w - 2 // left gutter + right edge
	if innerW < 10 {
		innerW = 10
	}
	titleLine := padTwoZone(
		styles.PanelTitle.Render("Details"), "Details",
		styles.PanelMeta.Render("i for full"), "i for full",
		innerW,
	)
	// One blank row after every panel title creates a consistent header
	// band across sidebar, list, and details before content starts.
	rows := []string{fitLine("", w), fitLine(titleLine, w), fitLine("", w)}
	lines := m.detailLines(innerW)
	maxLines := m.panelRows() - 3
	if maxLines < 1 {
		maxLines = 1
	}
	overflow := 0
	if len(lines) > maxLines {
		// Reserve the last panel row for the overflow affordance; otherwise
		// the final rows[:panelRows()] trim silently drops it.
		if maxLines > 1 {
			maxLines--
		}
		overflow = len(lines) - maxLines
		lines = lines[:maxLines]
	}
	for _, ln := range lines {
		rows = append(rows, fitLine(ln, w))
	}
	if overflow > 0 {
		rows = append(rows, fitLine(styles.PanelMeta.Render(fmt.Sprintf("… +%d more (i or click)", overflow)), w))
	}
	for len(rows) < m.panelRows() {
		rows = append(rows, fitLine("", w))
	}
	rows = rows[:m.panelRows()]
	// When the selection's details are shorter than the pane, pin a
	// wayfinding hint to the bottom row instead of trailing blanks —
	// the pane never reads as dead space.
	if len(lines)+3 < m.panelRows() && overflow == 0 {
		hintText := "i details · space toggle"
		switch m.activeTab {
		case TabAudit:
			hintText = "i details · read-only"
		case TabErrors:
			hintText = "i details · e edit"
		}
		hint := truncatePlain(hintText, innerW)
		rows[m.panelRows()-1] = fitLine(styles.PanelMeta.Render(hint), w)
	}
	return strings.Join(rows, "\n")
}

func (m Model) renderListOnly() string {
	switch m.activeTab {
	case TabTools:
		return m.renderListPanel(tabToolsLabel, m.filteredToolRefs(), TabTools)
	case TabMCPs:
		return m.renderListPanel(tabMCPsLabel, m.filteredMCPRefs(), TabMCPs)
	case TabSkills:
		return m.renderListPanel(tabSkillsLabel, m.filteredSkillRefs(), TabSkills)
	case TabAgents:
		return m.renderListPanel(tabAgentsLabel, m.filteredAgentRefs(), TabAgents)
	case TabErrors:
		return m.renderListPanel(tabErrorsLabel, m.filteredErrorRefs(), TabErrors)
	case TabAudit:
		return m.renderListPanel(tabAuditLabel, m.filteredAuditRefs(), TabAudit)
	default:
		return m.renderListPanel(tabSkillsLabel, m.filteredSkillRefs(), TabSkills)
	}
}

// renderListPanel draws the borderless section: a title line with scroll
// metadata, then the visible window rendered as a real table (column
// headers + truncation + selection highlight from bubbles/table), blank
// fill below. No boxes: the hairline rules above and below do the
// framing, so short lists leave clean surface, not empty cards.
func (m Model) renderListPanel(title string, refs []ref, tab Tab) string {
	blockW := m.width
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
	rows = append(rows, fitLine("", blockW), fitLine(titleLine, blockW), fitLine("", blockW))

	if total == 0 {
		msg, hint := m.emptyStateText(tab)
		wrapW := innerW - 4
		if wrapW < 12 {
			wrapW = 12
		}
		for _, ln := range wrapText(msg, wrapW) {
			rows = append(rows, fitLine(m.centeredInWidth(styles.EmptyTitle.Render(truncatePlain(ln, wrapW)), innerW), blockW))
		}
		if hint != "" {
			for _, ln := range wrapText(hint, wrapW) {
				rows = append(rows, fitLine(m.centeredInWidth(styles.EmptyHint.Render(truncatePlain(ln, wrapW)), innerW), blockW))
			}
		}
	} else {
		// The table stays blurred: our sel[]/scroll[] remain the single
		// source of truth (toggles, detail, clicks) and the table only
		// renders the visible window — so its keymap can never fight
		// the app's (space toggles, it never pages down).
		tbl := table.New(
			table.WithColumns(m.tableCols(tab, innerW)),
			table.WithFocused(false),
		)
		tbl.SetStyles(tableStyles())
		tbl.SetWidth(innerW)
		// -3 for the top breathing row, title, and gap below it; table
		// height includes its header row.
		tableH := m.panelRows() - 3
		if tableH < 1 {
			tableH = 1
		}
		tbl.SetHeight(tableH)
		tbl.SetRows(m.tableRows(tab, refs, start, end))
		tbl.SetCursor(m.sel[tab] - start)
		for _, r := range strings.Split(tbl.View(), "\n") {
			rows = append(rows, fitLine(r, blockW))
		}
	}

	for len(rows) < m.panelRows() {
		rows = append(rows, fitLine("", blockW))
	}
	rows = rows[:m.panelRows()]

	return strings.Join(rows, "\n")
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
	case TabAudit:
		errs, warns, infos := m.auditCounts()
		var parts []string
		if errs > 0 {
			parts = append(parts, fmt.Sprintf("%d error%s", errs, plural(errs)))
		}
		if warns > 0 {
			parts = append(parts, fmt.Sprintf("%d warning%s", warns, plural(warns)))
		}
		if infos > 0 {
			parts = append(parts, fmt.Sprintf("%d info", infos))
		}
		return strings.Join(parts, " · ")
	default:
		return ""
	}
}

func (m Model) centeredInWidth(s string, w int) string {
	// Visual width, not rune count: styled strings carry ANSI runs
	// and wide glyphs (emoji) that rune math mismeasures.
	gap := (w - lipgloss.Width(s)) / 2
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
		return "No coding tools detected", "try `toolkitbox --demo` or `toolkitbox doctor` · then `toolkitbox agent setup --agent claude`"
	case TabMCPs:
		return "No MCP servers configured", "press n add · I import JSON · N presets · K catalogs (MCP Registry, Docker, GitHub, skills.sh)"
	case TabSkills:
		return "No skills installed", "press K for catalogs, B for skills.sh · `toolkitbox agent setup --agent claude` installs the bundled skill"
	case TabAgents:
		return "No custom agents defined", "agent markdown files appear here (claude, opencode, gemini, copilot, kilo)"
	case TabErrors:
		return "No scan errors", "every config parsed · toggles stay backed up automatically"
	case TabAudit:
		return "No audit findings", "no drift, plaintext secrets or scan errors · ctrl+h probes every server (health + budget)"
	default:
		return "No skills installed", "skill folders with SKILL.md appear here"
	}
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
	// Transient toast first (OpenCode toast priority), then sticky
	// messages, spinners, undo hint, idle context.
	if text, isErr := m.toastText(); text != "" {
		msg := truncatePlain(text, m.width-4)
		if isErr {
			return padFull(prefix+styles.StatusErr.Render("✘ "+msg), m.width)
		}
		return padFull(prefix+styles.StatusOk.Render("✔ "+msg), m.width)
	}
	switch {
	case m.errorMsg != "":
		msg := truncatePlain(m.errorMsg, m.width-4)
		return padFull(prefix+styles.StatusErr.Render("✘ "+msg), m.width)
	case m.statusMsg != "":
		msg := truncatePlain(m.statusMsg, m.width-4)
		return padFull(prefix+styles.StatusOk.Render("✔ "+msg), m.width)
	case m.refreshing || m.loading:
		msg := truncatePlain(m.spin.View()+" Rescanning configs…", m.width-4)
		return padFull(prefix+styles.StatusHint.Render(msg), m.width)
	case m.healthPending:
		target := m.healthTarget
		if target == "" {
			target = "server"
		}
		msg := truncatePlain(m.spin.View()+" Checking "+target+"…", m.width-4)
		return padFull(prefix+styles.StatusHint.Render(msg), m.width)
	case m.marketLoading:
		msg := truncatePlain(m.spin.View()+" Searching skills.sh…", m.width-4)
		return padFull(prefix+styles.StatusHint.Render(msg), m.width)
	}
	if desc, ok := m.sc.HistoryTopDesc(); ok {
		msg := truncatePlain("↶ "+desc+" · u to undo", m.width-4)
		return padFull(prefix+styles.StatusHint.Render(msg), m.width)
	}
	// Idle but informative: persistent context segments (left) + undo
	// depth (right). The line is never blank, so panel math stays exact
	// and the user always sees live state at a glance.
	left, right := m.statusContext()
	leftStyled := m.styleStatusLeft(left)
	return padFull(" "+padTwoZone(
		leftStyled, left,
		styles.StatusHint.Render(right), right,
		m.width-1,
	), m.width)
}

// styleStatusLeft colors the idle status context semantically: healthy
// fractions glow green, drift warns amber, errors read red. Plain text
// still comes from statusContext (tests + width accounting use it).
func (m Model) styleStatusLeft(left string) string {
	segStyle := func(seg string) string {
		switch {
		case strings.Contains(seg, "drift") && !strings.Contains(seg, "0 drift"):
			return styles.StatusWarn.Render(seg)
		case strings.Contains(seg, "error"):
			if strings.HasPrefix(seg, "0 ") || strings.HasPrefix(seg, "no errors") {
				return styles.StatusOk.Render(seg)
			}
			return styles.StatusErr.Render(seg)
		case strings.Contains(seg, "no errors"):
			return styles.StatusOk.Render(seg)
		default:
			if frac, ok := leadingFraction(seg); ok {
				rest := strings.TrimPrefix(seg, frac)
				if completeFraction(frac) {
					return styles.StatusOk.Render(frac) + styles.StatusHint.Render(rest)
				}
				return styles.HeaderNum.Render(frac) + styles.StatusHint.Render(rest)
			}
			return styles.StatusHint.Render(seg)
		}
	}
	parts := strings.Split(left, " · ")
	styled := make([]string, 0, len(parts))
	for _, p := range parts {
		styled = append(styled, segStyle(p))
	}
	return strings.Join(styled, styles.StatusHint.Render(" · "))
}

// leadingFraction splits "16/16 on" into ("16/16", true).
func leadingFraction(seg string) (string, bool) {
	fields := strings.Fields(seg)
	if len(fields) == 0 || !strings.Contains(fields[0], "/") {
		return "", false
	}
	var a, b int
	if _, err := fmt.Sscanf(fields[0], "%d/%d", &a, &b); err != nil {
		return "", false
	}
	return fields[0], true
}

// completeFraction reports whether "16/16" is fully enabled (and
// non-empty, so "0/0" stays neutral instead of celebrating nothing).
func completeFraction(frac string) bool {
	var a, b int
	if _, err := fmt.Sscanf(frac, "%d/%d", &a, &b); err != nil {
		return false
	}
	return b > 0 && a == b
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
		if n := m.auditSecretCount(); n > 0 {
			left += fmt.Sprintf(" · %d secret%s", n, plural(n))
		}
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
			left = fmt.Sprintf("%d error%s · e opens in $EDITOR", n, plural(n))
		} else {
			left = "no errors · all configs parse"
		}
	case TabAudit:
		left = m.auditSummary()
	}
	if m.searchQuery != "" {
		left += fmt.Sprintf(" · /%s", truncatePlain(m.searchQuery, 18))
	}
	if scope := m.sc.CanonicalScope(); scope != "" {
		if m.width >= 100 {
			left += " · canonical:" + scope
			if p := m.sc.ActiveProfileName(); p != "" {
				left += " · profile:" + p
			}
		} else if scope == "project" {
			left += " · [project]"
		}
	}
	if n, r := m.sc.HistoryLen(), m.sc.RedoLen(); n > 0 && r > 0 {
		right = fmt.Sprintf("u undo (%d) · ^r redo (%d)", n, r)
	} else if n > 0 {
		right = fmt.Sprintf("u undo (%d)", n)
	} else if r > 0 {
		right = fmt.Sprintf("^r redo (%d)", r)
	} else {
		right = "↶ clean"
	}
	return left, right
}

func (m Model) renderFooter() string {
	// The help bubble owns truncation: it drops trailing hints with an
	// ellipsis instead of our old manual width accounting. The key
	// registry stays the single source of truth — bindings are built
	// from keyHintsFor, never matched (the app handles all keys).
	raw := keyHintsFor(m.activeTab, m.width)
	bindings := make([]key.Binding, 0, len(raw))
	for _, kd := range raw {
		bindings = append(bindings, key.NewBinding(
			key.WithKeys(kd.Keys),
			key.WithHelp(kd.Keys, kd.Desc),
		))
	}
	hm := m.helpM
	hm.SetWidth(m.width - 1)
	return padFull(" "+hm.ShortHelpView(bindings), m.width)
}

func (m Model) loadingView() string {
	return lipgloss.JoinVertical(lipgloss.Center,
		styles.AppTitle.Render(m.spin.View()+" Scanning tools…"),
		styles.EmptyHint.Render("reading configs across your AI coding tools"),
	)
}

// helpText builds the raw help content from the key registry (no
// dialog chrome): the viewport + helpView add scrolling and frame.
func (m Model) helpText() string {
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
	// split to balance column height, but only when the joined block
	// actually fits the viewport width (otherwise the right column clips).
	if m.width >= 120 && len(sectionsText) > 1 {
		mid := len(sectionsText) / 2
		left := strings.Join(sectionsText[:mid], "\n\n")
		right := strings.Join(sectionsText[mid:], "\n\n")
		two := lipgloss.JoinHorizontal(lipgloss.Top, left, "    ", right)
		if lipgloss.Width(two) <= m.helpContentWidth() {
			return two
		}
	}

	return strings.Join(sectionsText, "\n\n")
}

// helpContentWidth caps the help viewport: single column is ~70 cols
// wide, two columns need ~120.
func (m Model) helpContentWidth() int {
	w := m.width - 6
	if w < 40 {
		w = 40
	}
	if w > 140 {
		w = 140
	}
	return w
}

func (m Model) helpViewportSize() (int, int) {
	maxLines := m.height - 10
	if maxLines < 5 {
		maxLines = 5
	}
	return m.helpContentWidth(), maxLines
}

func (m *Model) syncHelpViewport() {
	w, h := m.helpViewportSize()
	m.helpVP.SetWidth(w)
	m.helpVP.SetHeight(h)
}

// openHelp loads the help text into the scrollable viewport.
func (m *Model) openHelp() {
	m.helpVP.SetWidth(m.helpContentWidth())
	m.helpVP.SetContent(m.helpText())
	m.helpVP.GotoTop()
	m.syncHelpViewport()
	m.showHelp = true
}

func (m *Model) scrollHelp(key string) bool {
	m.syncHelpViewport()
	switch key {
	case "up", "k":
		m.helpVP.ScrollUp(1)
	case "down", "j":
		m.helpVP.ScrollDown(1)
	case "pgup", "b", "ctrl+b":
		m.helpVP.PageUp()
	case "pgdown", "f", "ctrl+f", " ":
		m.helpVP.PageDown()
	case "g", "home":
		m.helpVP.GotoTop()
	case "G", "end":
		m.helpVP.GotoBottom()
	default:
		return false
	}
	return true
}

func (m Model) welcomeView() string {
	body := []string{
		styles.DialogTitle.Render("Welcome to toolkitbox"),
		styles.DialogContent.Render("No installed agent configs were detected yet."),
		"",
		styles.PanelTitle.Render("Try the sandbox demo"),
		styles.PanelMeta.Render("toolkitbox --demo    explore the full UI with temporary sample configs"),
		styles.PanelMeta.Render("toolkitbox doctor    check settings, scope, and tool detection"),
		"",
		styles.PanelTitle.Render("Set up with your coding agent"),
		styles.PanelMeta.Render("toolkitbox agent prompt                  print the copyable prompt"),
		styles.PanelMeta.Render("toolkitbox agent setup --agent claude    install the bundled skill"),
		"",
		styles.PanelTitle.Render("If you already use a coding agent"),
		styles.PanelMeta.Render("• press n to add an MCP server, I to import JSON, N for presets"),
		styles.PanelMeta.Render("• press K to search MCP Registry, Docker, GitHub, and skills.sh"),
		styles.PanelMeta.Render("• press B to browse skills.sh or s for local skills"),
		styles.PanelMeta.Render("• press ? for all keys, r to rescan after editing configs"),
		"",
		styles.EmptyHint.Render("press any key to continue"),
	}
	return styles.DialogBox.Render(strings.Join(body, "\n"))
}

func (m Model) helpView() string {
	vp := m.helpVP
	if vp.GetContent() == "" {
		// Headless renders (tests) flip showHelp directly.
		cp := m
		cp.openHelp()
		vp = cp.helpVP
	} else {
		cp := m
		cp.syncHelpViewport()
		vp = cp.helpVP
	}
	contentLines := strings.Count(vp.GetContent(), "\n") + 1
	var hintText string
	if contentLines > vp.Height() {
		y := vp.YOffset()
		end := y + vp.Height()
		if end > contentLines {
			end = contentLines
		}
		hintText = fmt.Sprintf("?/esc closes · ↑↓ j/k pgup/pgdn scroll · %d-%d of %d", y+1, end, contentLines)
	} else {
		hintText = "? / esc closes · all keys shown"
	}
	hint := styles.EmptyHint.Render(truncatePlain(hintText, m.helpContentWidth()))
	lines := append(strings.Split(vp.View(), "\n"), "", hint)
	return styles.DialogBox.Render(
		styles.DialogTitle.Render("toolkitbox help") + "\n\n" + strings.Join(lines, "\n"),
	)
}

func (m Model) marketView() string {
	title := styles.DialogTitle.Render("skills.sh marketplace")
	var body string
	switch {
	case m.marketLoading:
		body = styles.DialogContent.Render(m.spin.View() + " Searching for \"" + m.searchQuery + "\"…")
	case m.marketErr != "":
		body = styles.StatusErr.Render("✘ " + truncatePlain(m.marketErr, 60))
	default:
		if len(m.marketItems) == 0 {
			body = styles.DialogContent.Render("No results for \"" + m.marketQuery + "\"")
		} else {
			rows := make([]string, 0, len(m.marketItems)+2)
			// Each item takes up to 2 lines: window around the selection
			// so overflowing results stay reachable with ↑↓ or the wheel.
			maxItems := (m.height - 10) / 2
			if maxItems < 1 {
				maxItems = 1
			}
			if maxItems > 10 {
				maxItems = 10
			}
			start := 0
			if m.marketSel >= maxItems {
				start = m.marketSel - maxItems + 1
			}
			if start > len(m.marketItems)-maxItems {
				start = len(m.marketItems) - maxItems
			}
			if start < 0 {
				start = 0
			}
			end := start + maxItems
			if end > len(m.marketItems) {
				end = len(m.marketItems)
			}
			if start > 0 {
				rows = append(rows, styles.PanelMeta.Render(fmt.Sprintf("  ↑ %d more above", start)))
			}
			for i := start; i < end; i++ {
				it := m.marketItems[i]
				marker := "  "
				if i == m.marketSel {
					marker = "› "
				}
				name := padOrTruncate(it.Name, 26)
				desc := it.Description
				if desc == "" {
					var meta []string
					if it.Source != "" {
						meta = append(meta, it.Source)
					}
					if it.Installs > 0 {
						meta = append(meta, fmt.Sprintf("%d installs", it.Installs))
					}
					desc = strings.Join(meta, " · ")
				}
				desc = truncatePlain(desc, 42)
				line := marker + name + "  " + desc
				if it.InstallCmd != "" {
					line += "\n    " + truncatePlain(it.InstallCmd, 64)
				} else if it.Repo != "" {
					line += "\n    " + truncatePlain(it.Repo, 64)
				}
				rows = append(rows, styles.DialogContent.Render(line))
			}
			if end < len(m.marketItems) {
				rows = append(rows, styles.PanelMeta.Render(fmt.Sprintf("  ↓ %d more below", len(m.marketItems)-end)))
			}
			body = strings.Join(rows, "\n")
		}
	}
	hint := styles.EmptyHint.Render(fmt.Sprintf("%d result(s) · ↑↓/wheel select · enter install · esc closes", len(m.marketItems)))
	return styles.DialogBox.Render(title + "\n\n" + body + "\n\n" + hint)
}

func (m Model) confirmView() string {
	// The dialog is a huh form (y yes · n no · esc cancel) with the
	// app's dialog chrome. Built lazily so headless renders that flip
	// showConfirm directly still show the pending label.
	form := m.confirmForm
	if form == nil {
		cp := m
		cp.openConfirm()
		form = cp.confirmForm
	}
	return styles.DialogBox.Render(form.View())
}
