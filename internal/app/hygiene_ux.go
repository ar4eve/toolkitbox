package app

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/ar4eve/toolkitbox/internal/scanner"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

const maxOverlayBody = 84

func overlayBodyWidth(m Model) int {
	w := m.width - 10
	if w < 36 {
		w = 36
	}
	if w > maxOverlayBody {
		w = maxOverlayBody
	}
	return w
}

func (m *Model) ensureProfileInput() {
	if m.profileInputInit {
		return
	}
	input := textinput.New()
	input.Prompt = "name: "
	input.Placeholder = "profile name"
	input.SetStyles(searchFieldStyles())
	m.profileInput = input
	m.profileInputInit = true
}

func (m *Model) ensureToolFilterInputs() {
	if m.toolFilterInit {
		return
	}
	makeInput := func(placeholder string) textinput.Model {
		in := textinput.New()
		in.Prompt = "› "
		in.Placeholder = placeholder
		in.SetStyles(searchFieldStyles())
		return in
	}
	m.toolFilterAllow = makeInput("blank = all tools")
	m.toolFilterDeny = makeInput("blank = none excluded")
	m.toolFilterInit = true
}

func (m *Model) openProfiles() {
	m.ensureProfileInput()
	m.showProfiles = true
	m.profileSel = 0
	m.profileCreating = false
	m.profileErr = ""
	m.profileInput.SetValue("")
	m.openOverlay(overlayProfiles)
}

func (m Model) profileEntries() ([]scanner.ProfileInfo, string, error) {
	return m.sc.CanonicalProfiles()
}

func (m Model) profileSourceNames() []string {
	refs := m.markedRefs()
	if len(refs) == 0 {
		refs = m.filteredMCPRefs()
	}
	servers := m.sc.MCPServers()
	seen := map[string]bool{}
	var names []string
	for _, r := range refs {
		if r.idx < 0 || r.idx >= len(servers) {
			continue
		}
		n := servers[r.idx].Name
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		names = append(names, n)
	}
	return names
}

func (m Model) profilesKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	entries, _, err := m.profileEntries()
	if err != nil {
		m.profileErr = err.Error()
	}
	if m.profileCreating {
		switch key {
		case "esc", "escape":
			m.profileCreating = false
			m.profileInput.Blur()
			return m, nil
		case "enter":
			name := strings.TrimSpace(m.profileInput.Value())
			servers := m.profileSourceNames()
			if len(servers) == 0 {
				m.profileErr = "No MCP servers marked or listed to add"
				return m, nil
			}
			if err := m.sc.SetProfile(name, "", servers); err != nil {
				m.profileErr = err.Error()
				return m, nil
			}
			m.profileCreating = false
			m.profileInput.Blur()
			m.profileErr = ""
			m.statusMsg = fmt.Sprintf("Saved profile %s (%d servers) · P manage · S sync preview", name, len(servers))
			return m, nil
		default:
			var cmd tea.Cmd
			m.profileInput, cmd = m.profileInput.Update(msg)
			return m, cmd
		}
	}

	total := len(entries) + 1
	if m.profileSel >= total {
		m.profileSel = total - 1
	}
	if m.profileSel < 0 {
		m.profileSel = 0
	}
	switch key {
	case "up", "k":
		m.profileSel = (m.profileSel - 1 + total) % total
	case "down", "j":
		m.profileSel = (m.profileSel + 1) % total
	case "n":
		if len(m.profileSourceNames()) == 0 {
			m.profileErr = "No MCP servers marked or listed to build a profile from"
			return m, nil
		}
		m.profileCreating = true
		m.profileErr = ""
		m.profileInput.SetValue("")
		m.profileInput.Focus()
		return m, nil
	case "d":
		if m.profileSel == 0 {
			m.profileErr = "Cannot delete the all-servers view"
			return m, nil
		}
		name := entries[m.profileSel-1].Name
		m.closeTopOverlay()
		m.pending = pendingAction{
			kind:        confirmProfileDelete,
			profileName: name,
			label:       "Delete profile " + name + "?",
			desc:        "edits canonical.json only; servers stay · y yes · n no · esc cancel",
		}
		m.openOverlay(overlayConfirm)
		return m, nil
	case "enter":
		if m.profileSel == 0 {
			if err := m.sc.UseProfile(""); err != nil {
				m.profileErr = err.Error()
				return m, nil
			}
			m.closeTopOverlay()
			m.statusMsg = "Profiles: using all canonical servers"
			return m, nil
		}
		name := entries[m.profileSel-1].Name
		if err := m.sc.UseProfile(name); err != nil {
			m.profileErr = err.Error()
			return m, nil
		}
		m.closeTopOverlay()
		m.statusMsg = "Active profile: " + name + " · S previews sync"
	}
	return m, nil
}

func (m Model) profilesView() string {
	entries, active, err := m.profileEntries()
	bodyW := overlayBodyWidth(m)
	title := styles.DialogTitle.Render("Profiles — tool budgets")
	activeLine := "active: all canonical servers"
	if active != "" {
		activeLine = "active: " + active
	}
	if err != nil {
		activeLine = "canonical.json: " + err.Error()
	}
	lines := []string{styles.PanelMeta.Render(truncatePlain(activeLine, bodyW)), ""}
	addRow := func(idx int, label, desc string) {
		marker := "  "
		if idx == m.profileSel {
			marker = "› "
		}
		line := marker + label
		if desc != "" {
			line += "  " + desc
		}
		line = truncatePlain(line, bodyW)
		if idx == m.profileSel {
			lines = append(lines, styles.SelRow.Render(line))
		} else {
			lines = append(lines, styles.DialogContent.Render(line))
		}
	}
	total := len(entries) + 1
	maxRows := m.height - 15
	if maxRows < 3 {
		maxRows = 3
	}
	if maxRows > 12 {
		maxRows = 12
	}
	start := 0
	if m.profileSel >= maxRows {
		start = m.profileSel - maxRows + 1
	}
	end := start + maxRows
	if end > total {
		end = total
	}
	for idx := start; idx < end; idx++ {
		if idx == 0 {
			addRow(0, padOrTruncate("all servers", 18), "sync every canonical server")
			continue
		}
		p := entries[idx-1]
		label := padOrTruncate(p.Name, 18)
		desc := fmt.Sprintf("%d server%s", len(p.Servers), plural(len(p.Servers)))
		if len(p.Tools) > 0 {
			desc += " · tools: " + strings.Join(p.Tools, ",")
		}
		if p.Description != "" {
			desc += " · " + p.Description
		}
		if p.Active {
			desc += " · active"
		}
		addRow(idx, label, desc)
	}
	if end < total {
		lines = append(lines, styles.PanelMeta.Render(fmt.Sprintf("… +%d more", total-end)))
	}
	if m.profileCreating {
		src := m.profileSourceNames()
		lines = append(lines, "",
			styles.PanelMeta.Render("New profile name (enter saves, esc cancels):"),
			truncatePlain(m.profileInput.View(), bodyW),
			styles.PanelMeta.Render(truncatePlain("servers: "+strings.Join(src, ", "), bodyW)))
	}
	if m.profileErr != "" {
		lines = append(lines, "", styles.StatusErr.Render(truncatePlain("✘ "+m.profileErr, bodyW)))
	}
	hint := "↑↓ select · enter activate · n new from marked/listed MCPs · d delete · esc closes"
	if m.profileCreating {
		hint = "type profile name · enter save · esc cancel"
	}
	lines = append(lines, "", styles.EmptyHint.Render(truncatePlain(hint, bodyW)))
	return styles.DialogBox.Render(title + "\n\n" + strings.Join(lines, "\n"))
}

// --- command log ---

func (m *Model) openLog() {
	m.showLog = true
	m.logScroll = 0
	m.openOverlay(overlayLog)
}

func (m *Model) clampLogScroll() {
	visible := m.height - 13
	if visible < 3 {
		visible = 3
	}
	if visible > 12 {
		visible = 12
	}
	maxScroll := len(m.sc.ActionLog()) - visible
	if maxScroll < 0 {
		maxScroll = 0
	}
	if m.logScroll > maxScroll {
		m.logScroll = maxScroll
	}
	if m.logScroll < 0 {
		m.logScroll = 0
	}
}

func (m Model) logView() string {
	bodyW := overlayBodyWidth(m)
	title := styles.DialogTitle.Render("Command log")
	entries := m.sc.ActionLog()
	if len(entries) == 0 {
		hint := styles.EmptyHint.Render(truncatePlain("no actions yet — toggles, syncs, undo/redo appear here · esc closes", bodyW))
		return styles.DialogBox.Render(title + "\n\n" + styles.DialogContent.Render("No actions recorded yet.") + "\n\n" + hint)
	}
	visible := m.height - 13
	if visible < 3 {
		visible = 3
	}
	if visible > 12 {
		visible = 12
	}
	scroll := m.logScroll
	maxScroll := len(entries) - visible
	if maxScroll < 0 {
		maxScroll = 0
	}
	if scroll > maxScroll {
		scroll = maxScroll
	}
	rows := make([]string, 0, visible)
	for i := len(entries) - 1 - scroll; i >= 0 && len(rows) < visible; i-- {
		e := entries[i]
		action := strings.ToUpper(e.Action)
		switch e.Action {
		case "undo":
			action = styles.StatusWarn.Render(action)
		case "redo":
			action = styles.StatusOk.Render(action)
		default:
			action = styles.StatusHint.Render(action)
		}
		prefix := fmt.Sprintf("%s  %-5s  ", e.Time.Format("15:04:05"), action)
		desc := truncatePlain(e.Desc, bodyW-22)
		rows = append(rows, styles.DialogContent.Render(prefix+desc))
	}
	hint := fmt.Sprintf("%d action(s) · ↑↓/pg scroll · g/G top/bottom · esc closes", len(entries))
	return styles.DialogBox.Render(title + "\n\n" + strings.Join(rows, "\n") + "\n\n" + styles.EmptyHint.Render(truncatePlain(hint, bodyW)))
}

// --- per-server tool filter editor ---

func (m *Model) openToolFilter() {
	if m.activeTab != TabMCPs {
		m.statusMsg = "Tool filters: switch to MCPs (m) first"
		return
	}
	refs := m.filteredMCPRefs()
	if len(refs) == 0 || m.sel[TabMCPs] >= len(refs) {
		m.statusMsg = "No MCP server selected"
		return
	}
	srv := m.sc.MCPServers()[refs[m.sel[TabMCPs]].idx]
	allow, deny := append([]string(nil), srv.Tools...), append([]string(nil), srv.ExcludeTools...)
	if cs, err := m.sc.CanonicalServer(srv.Name); err == nil && cs != nil {
		allow, deny = append([]string(nil), cs.Tools...), append([]string(nil), cs.ExcludeTools...)
	}
	m.ensureToolFilterInputs()
	m.toolFilterServer = srv
	m.toolFilterAllow.SetValue(strings.Join(allow, ", "))
	m.toolFilterDeny.SetValue(strings.Join(deny, ", "))
	m.toolFilterAllow.SetWidth(overlayBodyWidth(*m) - 4)
	m.toolFilterDeny.SetWidth(overlayBodyWidth(*m) - 4)
	m.toolFilterFocus = 0
	m.toolFilterAllow.Focus()
	m.toolFilterDeny.Blur()
	m.toolFilterErr = ""
	m.openOverlay(overlayToolFilter)
}

func splitToolList(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n'
	})
	var out []string
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func (m Model) toolFilterKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "tab", "shift+tab", "up", "down":
		if m.toolFilterFocus == 0 {
			m.toolFilterFocus = 1
			m.toolFilterAllow.Blur()
			m.toolFilterDeny.Focus()
		} else {
			m.toolFilterFocus = 0
			m.toolFilterDeny.Blur()
			m.toolFilterAllow.Focus()
		}
		return m, nil
	case "enter":
		allow := splitToolList(m.toolFilterAllow.Value())
		deny := splitToolList(m.toolFilterDeny.Value())
		if err := m.sc.SetServerToolFilter(m.toolFilterServer.Name, allow, deny); err != nil {
			m.toolFilterErr = err.Error()
			return m, nil
		}
		name := m.toolFilterServer.Name
		m.closeTopOverlay()
		m.statusMsg = "Saved tool filter for " + name + " in canonical.json · S syncs (Gemini/Qwen/Codex/Crush/Copilot)"
		return m, nil
	}
	var cmd tea.Cmd
	if m.toolFilterFocus == 0 {
		m.toolFilterAllow, cmd = m.toolFilterAllow.Update(msg)
	} else {
		m.toolFilterDeny, cmd = m.toolFilterDeny.Update(msg)
	}
	return m, cmd
}

func (m Model) toolFilterView() string {
	bodyW := overlayBodyWidth(m)
	srv := m.toolFilterServer
	title := styles.DialogTitle.Render("Tool filter — " + srv.Name + " (" + srv.Tool + ")")
	lines := []string{
		styles.PanelMeta.Render("Allowlist (comma separated; blank = all tools):"),
		truncatePlain(m.toolFilterAllow.View(), bodyW),
		"",
		styles.PanelMeta.Render("Denylist (comma separated; must not overlap the allowlist):"),
		truncatePlain(m.toolFilterDeny.View(), bodyW),
	}
	if m.toolFilterErr != "" {
		lines = append(lines, "", styles.StatusErr.Render(truncatePlain("✘ "+m.toolFilterErr, bodyW)))
	}
	lines = append(lines, "",
		styles.PanelMeta.Render(truncatePlain("Stored in canonical.json; sync writes includeTools/excludeTools (Gemini/Qwen), enabled_tools/disabled_tools (Codex/Crush), tools (Copilot allow only); other clients keep the server unchanged.", bodyW)),
		"",
		styles.EmptyHint.Render("tab switches fields · enter saves · esc cancels"))
	return styles.DialogBox.Render(title + "\n\n" + strings.Join(lines, "\n"))
}
