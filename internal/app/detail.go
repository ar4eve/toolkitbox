package app

import (
	"fmt"
	"sort"
	"strings"

	"github.com/toolkitbox/toolkitbox/internal/config"
	"github.com/toolkitbox/toolkitbox/internal/ui/styles"
)

// wrapText word-wraps s to lines of at most w runes. Long words are
// hard-split. Empty input yields one empty line.
func wrapText(s string, w int) []string {
	if w <= 0 {
		return []string{""}
	}
	var lines []string
	for _, para := range strings.Split(s, "\n") {
		if strings.TrimSpace(para) == "" {
			lines = append(lines, "")
			continue
		}
		var cur []string
		curLen := 0
		for _, word := range strings.Fields(para) {
			wl := len([]rune(word))
			switch {
			case curLen == 0 && wl <= w:
				cur = []string{word}
				curLen = wl
			case curLen+1+wl <= w:
				cur = append(cur, word)
				curLen += 1 + wl
			default:
				if curLen > 0 {
					lines = append(lines, strings.Join(cur, " "))
				}
				// hard-split overlong words
				for len([]rune(word)) > w {
					r := []rune(word)
					lines = append(lines, string(r[:w]))
					word = string(r[w:])
				}
				cur = []string{word}
				curLen = len([]rune(word))
			}
		}
		if curLen > 0 {
			lines = append(lines, strings.Join(cur, " "))
		}
	}
	if len(lines) == 0 {
		return []string{""}
	}
	return lines
}

// kv formats a detail row: dim key, full-width wrapped value.
func kv(key, val string, w int) []string {
	prefix := key + ": "
	firstW := w - len([]rune(prefix))
	if firstW < 8 {
		return []string{styles.FooterKey.Render(key)}
	}
	wrapped := wrapText(val, w)
	out := make([]string, 0, len(wrapped))
	for i, line := range wrapped {
		if i == 0 {
			out = append(out, styles.FooterKey.Render(prefix)+styles.DialogContent.Render(line))
		} else {
			out = append(out, strings.Repeat(" ", len([]rune(prefix)))+styles.DialogContent.Render(line))
		}
	}
	return out
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// detailLines builds the inspect body for the current selection.
// All lines are plain-text widths ≤ w (styles applied inline).
func (m Model) detailLines(w int) []string {
	switch m.activeTab {
	case TabTools:
		refs := m.filteredToolRefs()
		if len(refs) == 0 || m.sel[TabTools] >= len(refs) {
			return []string{"Nothing selected"}
		}
		return detailTool(m, refs[m.sel[TabTools]].idx, w)
	case TabMCPs:
		refs := m.filteredMCPRefs()
		if len(refs) == 0 || m.sel[TabMCPs] >= len(refs) {
			return []string{"Nothing selected"}
		}
		return detailMCP(m, refs[m.sel[TabMCPs]].idx, w)
	case TabSkills:
		refs := m.filteredSkillRefs()
		if len(refs) == 0 || m.sel[TabSkills] >= len(refs) {
			return []string{"Nothing selected"}
		}
		return detailSkill(m, refs[m.sel[TabSkills]].idx, w)
	case TabAgents:
		refs := m.filteredAgentRefs()
		if len(refs) == 0 || m.sel[TabAgents] >= len(refs) {
			return []string{"Nothing selected"}
		}
		return detailAgent(m, refs[m.sel[TabAgents]].idx, w)
	case TabErrors:
		refs := m.filteredErrorRefs()
		if len(refs) == 0 || m.sel[TabErrors] >= len(refs) {
			return []string{"Nothing selected"}
		}
		return detailError(m, refs[m.sel[TabErrors]].idx, w)
	default:
		return []string{"Nothing selected"}
	}
}

func detailTool(m Model, idx, w int) []string {
	t := m.sc.Tools()[idx]
	status := "not installed"
	if t.Installed {
		status = "installed"
	}
	on, drift, proj := 0, 0, 0
	for _, s := range t.MCPServers {
		if s.Enabled {
			on++
		}
		if s.Drift {
			drift++
		}
		if s.Scope == "project" {
			proj++
		}
	}
	lines := []string{styles.DialogTitle.Render(t.DisplayName)}
	lines = append(lines, kv("Status", status, w)...)
	format := ""
	if def := config.FindToolByName(t.Name); def != nil {
		format = string(def.Format)
	}
	cfg := t.ConfigPath
	if format != "" {
		cfg += " (" + format + ")"
	}
	lines = append(lines, kv("Config", cfg, w)...)
	lines = append(lines, kv("Servers",
		fmt.Sprintf("%d total · %d on · %d off · %d drift · %d project-scoped",
			len(t.MCPServers), on, len(t.MCPServers)-on, drift, proj), w)...)
	lines = append(lines, kv("Skills", fmt.Sprintf("%d", len(t.Skills)), w)...)
	lines = append(lines, kv("Agents", fmt.Sprintf("%d", len(t.Agents)), w)...)
	if n := m.toolErrCount(t.Name); n > 0 {
		lines = append(lines, kv("Errors",
			fmt.Sprintf("%d — press E for the Errors tab", n), w)...)
	}
	if t.HasConfigDrift {
		lines = append(lines, kv("Drift",
			"this tool's definitions differ from other tools (canonical sync: S)", w)...)
	}
	return lines
}

func detailMCP(m Model, idx, w int) []string {
	s := m.sc.MCPServers()[idx]
	status := "off"
	if s.Enabled {
		status = "on"
	}
	switch s.Health {
	case "ok":
		status += " · ✓ live"
	case "fail":
		status += " · ✘ unhealthy"
	}
	lines := []string{styles.DialogTitle.Render(s.Name + "  " + styles.PanelMeta.Render("("+s.Tool+")"))}
	lines = append(lines, kv("Status", status, w)...)
	lines = append(lines, kv("Scope", s.Scope+" · "+s.SourcePath, w)...)
	if s.Command != "" {
		lines = append(lines, kv("Run", strings.Join(append([]string{s.Command}, s.Args...), " "), w)...)
	}
	if s.URL != "" {
		lines = append(lines, kv("URL", s.URL, w)...)
	}
	if len(s.Headers) > 0 {
		// Header values are secrets (Bearer/API keys): show key names
		// with masked values. Full values stay one $EDITOR away.
		keys := make([]string, 0, len(s.Headers))
		for k := range s.Headers {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		masked := make([]string, 0, len(keys))
		for _, k := range keys {
			masked = append(masked, k+"=••••••••")
		}
		lines = append(lines, kv("Headers", strings.Join(masked, "  "), w)...)
	}
	envKeys := make([]string, 0, len(s.Env))
	for k := range s.Env {
		envKeys = append(envKeys, k)
	}
	sort.Strings(envKeys)
	for _, k := range envKeys {
		v := s.Env[k]
		if len([]rune(v)) > 60 {
			v = string([]rune(v)[:57]) + "…"
		}
		lines = append(lines, kv("Env "+k, v, w)...)
	}
	if s.Drift {
		lines = append(lines, kv("Drift",
			"defined differently across tools — S previews canonical sync", w)...)
	}
	if s.HealthMsg != "" {
		lines = append(lines, kv("Health", s.HealthMsg, w)...)
	}
	if s.Health == "" {
		lines = append(lines, kv("Health", "unknown — press H to probe", w)...)
	}
	return lines
}

func detailSkill(m Model, idx, w int) []string {
	s := m.sc.Skills()[idx]
	status := "off (SKILL.md.disabled)"
	if s.Enabled {
		status = "on"
	}
	lines := []string{styles.DialogTitle.Render(s.Name + "  " + styles.PanelMeta.Render("("+s.Tool+")"))}
	lines = append(lines, kv("Status", status, w)...)
	lines = append(lines, kv("Path", s.Path, w)...)
	if s.Description != "" {
		lines = append(lines, kv("About", s.Description, w)...)
	} else {
		lines = append(lines, kv("About", "no description in SKILL.md frontmatter", w)...)
	}
	lines = append(lines, kv("Toggle", "space renames SKILL.md ↔ SKILL.md.disabled (reversible)", w)...)
	return lines
}

func detailAgent(m Model, idx, w int) []string {
	a := m.sc.Agents()[idx]
	status := "off (*.md.disabled)"
	if a.Enabled {
		status = "on"
	}
	lines := []string{styles.DialogTitle.Render(a.Name + "  " + styles.PanelMeta.Render("("+a.Tool+")"))}
	lines = append(lines, kv("Status", status, w)...)
	lines = append(lines, kv("File", a.Path, w)...)
	if a.Description != "" {
		lines = append(lines, kv("About", a.Description, w)...)
	} else {
		lines = append(lines, kv("About", "no description in frontmatter", w)...)
	}
	lines = append(lines, kv("Toggle", "space renames *.md ↔ *.md.disabled (reversible, rescans file presence)", w)...)
	return lines
}

func detailError(m Model, idx, w int) []string {
	se := m.sc.Errors()[idx]
	errStr := se.Err.Error()
	if errStr == "" {
		errStr = "unknown error"
	}
	lines := []string{styles.DialogTitle.Render("Error  " + styles.PanelMeta.Render("("+se.Tool+")"))}
	lines = append(lines, kv("Path", se.Path, w)...)
	lines = append(lines, kv("Error", errStr, w)...)
	lines = append(lines, kv("Fix", "e opens this path in $EDITOR, then r rescans", w)...)
	return lines
}

// detailView renders the inspect overlay: full details of the selected
// row, centered, capped to the terminal height with an overflow note.
func (m Model) detailView() string {
	w := m.width - 10
	if w < 40 {
		w = 40
	}
	if w > 100 {
		w = 100
	}
	lines := m.detailLines(w - 4)
	maxLines := m.height - 8
	if maxLines < 5 {
		maxLines = 5
	}
	overflow := 0
	if len(lines) > maxLines {
		overflow = len(lines) - maxLines
		lines = lines[:maxLines]
	}
	if overflow > 0 {
		lines = append(lines, styles.PanelMeta.Render(fmt.Sprintf("… +%d more lines (widen terminal)", overflow)))
	}
	lines = append(lines, "", styles.EmptyHint.Render("i / esc closes · space toggles · H health-checks (MCPs)"))
	return styles.DialogBox.Render(strings.Join(lines, "\n"))
}
