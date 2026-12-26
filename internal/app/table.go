package app

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/table"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

// Tables are presentational: our sel[]/scroll[] stay authoritative (they
// drive toggles, detail, clicks) and the table renders the visible window
// with real columns. This replaces the old two-zone rows, the compact()
// branch, and all manual truncation — narrow terminals simply drop the
// detail column instead of switching row modes.

// tableStyles maps our palette onto the table component. Cells stay
// transparent (no background) so the terminal owns the surface —
// Warp / themed / blurred terminals render uniformly with no black
// boxes behind text. Only the Selected row owns a solid background.
func tableStyles() table.Styles {
	return table.Styles{
		Header:   styles.TableHeader,
		Cell:     styles.RowDetail.Padding(0).UnsetBackground().UnsetForeground(),
		Selected: styles.SelRow,
	}
}

// tableCols returns real columns for tab at inner width w.
func (m Model) tableCols(tab Tab, w int) []table.Column {
	switch tab {
	case TabTools:
		fixed, detail := 3+9+8, true
		if w < 100 {
			detail = false // narrow: counts only, config path is one `i` away
		}
		nameW := w - fixed
		if detail {
			nameW -= w / 3
		}
		if nameW < 8 {
			nameW = 8
		}
		cols := []table.Column{{Title: "", Width: 3}, {Title: "TOOL", Width: nameW}, {Title: "MCP", Width: 9}, {Title: "SKILLS", Width: 8}}
		if detail {
			cols = append(cols, table.Column{Title: "DETAIL", Width: w - 3 - nameW - 9 - 8})
		}
		return cols
	case TabMCPs:
		detail := w >= 100 // narrow: tool attribution only, command/URL in `i`
		nameW := w - 3 - 14
		if detail {
			detailW := (w - 3 - 14) / 2
			nameW -= detailW
		}
		if nameW < 8 {
			nameW = 8
		}
		cols := []table.Column{{Title: "", Width: 3}, {Title: "SERVER", Width: nameW}, {Title: "TOOL", Width: 14}}
		if detail {
			cols = append(cols, table.Column{Title: "COMMAND / URL", Width: w - 3 - nameW - 14})
		}
		return cols
	case TabSkills:
		return m.nameDescCols("Skill", w)
	case TabAgents:
		return m.nameDescCols("Agent", w)
	case TabErrors:
		itemW := 18
		if w < 100 {
			itemW = 12
		}
		return []table.Column{{Title: "ITEM", Width: itemW}, {Title: "PROBLEM", Width: w - itemW}}
	case TabAudit:
		if w < 100 {
			return []table.Column{
				{Title: "SEVERITY", Width: 9},
				{Title: "KIND", Width: 13},
				{Title: "DETAIL", Width: w - 9 - 13},
			}
		}
		return []table.Column{
			{Title: "SEVERITY", Width: 9},
			{Title: "KIND", Width: 13},
			{Title: "TARGET", Width: 22},
			{Title: "DETAIL", Width: w - 9 - 13 - 22},
		}
	default:
		return m.nameDescCols("Skill", w)
	}
}

// nameDescCols is the shared status/name/tool/description layout for
// the Skills and Agents tabs.
func (m Model) nameDescCols(title string, w int) []table.Column {
	title = strings.ToUpper(title)
	desc := w >= 100 // narrow: owning tool only, description is one `i` away
	nameW := w - 3 - 14
	if desc {
		nameW = (w - 3 - 14) / 2
	}
	if nameW < 8 {
		nameW = 8
	}
	cols := []table.Column{{Title: "", Width: 3}, {Title: title, Width: nameW}, {Title: "TOOL", Width: 14}}
	if desc {
		cols = append(cols, table.Column{Title: "DESCRIPTION", Width: w - 3 - nameW - 14})
	}
	return cols
}

// tableRows builds the visible window [start,end) as cells. The selected
// row uses plain cells so the Selected style inverts the whole line
// cleanly (matching the old full-width highlight).
func (m Model) tableRows(tab Tab, refs []ref, start, end int) []table.Row {
	rows := make([]table.Row, 0, end-start)
	for pos := start; pos < end; pos++ {
		rows = append(rows, m.rowCells(tab, refs[pos], pos == m.sel[tab]))
	}
	return rows
}

func (m Model) rowCells(tab Tab, r ref, selected bool) table.Row {
	switch tab {
	case TabTools:
		return m.toolCells(r, selected)
	case TabMCPs:
		return m.mcpCells(r, selected)
	case TabSkills:
		return m.skillCells(r, selected)
	case TabAgents:
		return m.agentCells(r, selected)
	case TabErrors:
		return m.errorCells(r, selected)
	case TabAudit:
		return m.auditCells(r, selected)
	default:
		return m.skillCells(r, selected)
	}
}

// statusCell renders the ●/○/· state dot. Selected rows get the plain
// glyph so inversion stays uniform.
func statusCell(on bool, off string, selected bool) string {
	if selected {
		if on {
			return "●"
		}
		return off
	}
	if on {
		return styles.DotOn.Render("●")
	}
	return styles.DotOff.Render(off)
}

// flagBadges appends drift/live/fail badges to a name cell, with plain
// variants for the selected row.
func flagBadges(styled, plain *string, badges ...string) {
	for _, b := range badges {
		switch b {
		case "drift":
			*styled += "  " + styles.BadgeDrift.Render("⚠ drift")
			*plain += "  ⚠ drift"
		case "live":
			*styled += "  " + styles.StatusOk.Render("✓ live")
			*plain += "  ✓ live"
		case "fail":
			*styled += "  " + styles.BadgeError.Render("✘ fail")
			*plain += "  ✘ fail"
		case "auth":
			*styled += "  " + styles.PanelMeta.Render("oauth")
			*plain += "  oauth"
		case "secret":
			*styled += "  " + styles.BadgeError.Render("! secret")
			*plain += "  ! secret"
		case "filter":
			*styled += "  " + styles.PanelMeta.Render("filter")
			*plain += "  filter"
		case "remote":
			*styled += "  " + styles.PanelMeta.Render("remote")
			*plain += "  remote"
		case "apps":
			*styled += "  " + styles.PanelMeta.Render("apps")
			*plain += "  apps"
		case "tasks":
			*styled += "  " + styles.PanelMeta.Render("tasks")
			*plain += "  tasks"
		}
	}
}

func (m Model) toolCells(r ref, selected bool) table.Row {
	tool := m.sc.Tools()[r.idx]
	showDetail := m.innerWidth() >= 100

	dot := statusCell(tool.Installed, "·", selected)
	name := tool.DisplayName
	plain := name
	if tool.HasConfigDrift {
		flagBadges(&name, &plain, "drift")
	}
	if errCount := m.toolErrCount(tool.Name); errCount > 0 {
		badge := fmt.Sprintf("✘ %d", errCount)
		if selected {
			plain += "  " + badge
		} else {
			name += "  " + styles.BadgeError.Render(badge)
			plain += "  " + badge
		}
	}
	if !selected && !tool.Installed {
		name = styles.RowNameDim.Render(plain)
	} else if !selected {
		name = styles.RowName.Render(name)
	} else {
		name = plain
	}

	counts := fmt.Sprintf("%d/%d", tool.EnabledMCPCount, len(tool.MCPServers))
	skills := fmt.Sprintf("%d", len(tool.Skills))
	cells := table.Row{dot, name, counts, skills}
	if showDetail {
		detail := tool.ConfigPath
		if !tool.Installed {
			detail = "not installed"
		}
		cells = append(cells, detail)
	}
	if !selected {
		// Secondary columns stay muted so the primary name keeps
		// near-white hierarchy (k9s/btop convention).
		cells[2] = styles.RowDetail.Render(counts)
		cells[3] = styles.RowDetail.Render(skills)
		if showDetail {
			cells[4] = styles.RowDetail.Render(cells[4])
		}
	}
	return cells
}

func (m Model) mcpCells(r ref, selected bool) table.Row {
	server := m.sc.MCPServers()[r.idx]
	showDetail := m.innerWidth() >= 100

	dot := statusCell(server.Enabled, "○", selected)
	// Bulk mark prefix: ASCII "+ " keeps a constant 2-cell width on
	// every terminal (Warp renders ▣/emoji glyphs double-wide, which
	// broke column math and wrapped lines). Survives selection
	// inversion via plain text.
	mark := "  "
	if m.marks != nil && m.marks[markKey(server)] {
		if selected {
			mark = "+ "
		} else {
			mark = styles.StatusWarn.Render("+ ")
		}
	}
	name := server.Name
	plain := name
	var badges []string
	if server.Drift {
		badges = append(badges, "drift")
	}
	switch server.Health {
	case "ok":
		badges = append(badges, "live")
	case "fail":
		badges = append(badges, "fail")
	case "auth":
		badges = append(badges, "auth")
	}
	if m.serverHasSecret(server) {
		badges = append(badges, "secret")
	}
	if len(server.Tools) > 0 || len(server.ExcludeTools) > 0 {
		badges = append(badges, "filter")
	}
	if res := m.sc.CachedProbe(server); res.Status == "ok" {
		if len(res.RemoteSkills) > 0 {
			badges = append(badges, "remote")
		}
		for _, ext := range res.Extensions {
			e := strings.ToLower(ext)
			switch {
			case strings.Contains(e, "/ui") || strings.Contains(e, "mcp-apps"):
				badges = append(badges, "apps")
			case strings.Contains(e, "tasks"):
				badges = append(badges, "tasks")
			}
		}
	}
	flagBadges(&name, &plain, badges...)
	if selected {
		name = mark + plain
	} else {
		name = mark + styles.RowName.Render(name)
		// mark prefix already styled; plain needs the glyph too.
		if m.marks != nil && m.marks[markKey(server)] {
			plain = "+ " + plain
		} else {
			plain = "  " + plain
		}
	}

	tool := server.Tool
	switch server.Scope {
	case "project":
		tool += "·project"
	case "local":
		tool += "·local"
	}
	cells := table.Row{dot, name, tool}
	if showDetail {
		detail := server.URL
		if server.Command != "" {
			detail = strings.Join(append([]string{server.Command}, server.Args...), " ")
		}
		cells = append(cells, detail)
	}
	if !selected {
		cells[2] = styles.RowDetail.Render(tool)
		if showDetail {
			cells[3] = styles.RowDetail.Render(cells[3])
		}
	}
	return cells
}

func (m Model) skillCells(r ref, selected bool) table.Row {
	skill := m.sc.Skills()[r.idx]
	return m.describedCells(skill.Name, skill.Tool, skill.Description, skill.Enabled, selected)
}

func (m Model) agentCells(r ref, selected bool) table.Row {
	agent := m.sc.Agents()[r.idx]
	return m.describedCells(agent.Name, agent.Tool, agent.Description, agent.Enabled, selected)
}

// describedCells is the shared Skills/Agents row: status, name, tool,
// description (dropped on narrow terminals).
func (m Model) describedCells(name, tool, desc string, on, selected bool) table.Row {
	showDesc := m.innerWidth() >= 100
	dot := statusCell(on, "○", selected)
	if selected {
		cells := table.Row{dot, name, tool}
		if showDesc {
			if desc == "" {
				desc = "no description"
			}
			cells = append(cells, desc)
		}
		return cells
	}
	cells := table.Row{dot, styles.RowName.Render(name), tool}
	if showDesc {
		if desc == "" {
			desc = "no description"
		}
		cells = append(cells, desc)
	}
	cells[2] = styles.RowDetail.Render(tool)
	if showDesc {
		cells[3] = styles.RowDetail.Render(cells[3])
	}
	return cells
}

func (m Model) errorCells(r ref, selected bool) table.Row {
	se := m.sc.Errors()[r.idx]
	errStr := se.Err.Error()
	if errStr == "" {
		errStr = "unknown error"
	}
	item := "✘ " + se.Tool
	if !selected {
		item = styles.BadgeError.Render(item)
	}
	return table.Row{item, errStr + " · " + se.Path}
}
