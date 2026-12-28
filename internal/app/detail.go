package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/ar4eve/toolkitbox/internal/audit"
	"github.com/ar4eve/toolkitbox/internal/capabilities"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
	"github.com/ar4eve/toolkitbox/internal/secrets"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

// titleLine renders a detail header ("name  (tool)") truncated to w
// CELLS so panels never word-wrap it onto a second line.
func titleLine(name, tool string, w int) string {
	suffix := "  (" + tool + ")"
	if n := lipgloss.Width(name) + lipgloss.Width(suffix); n > w {
		name = truncateCells(name, w-lipgloss.Width(suffix))
	}
	return styles.DialogTitle.Render(name + "  " + styles.PanelMeta.Render("("+tool+")"))
}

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
				// Hard-split overlong words, but keep a few characters on
				// the final line so no single-character orphan is emitted
				// (e.g. ".../.claude.jso" followed by "n").
				r := []rune(word)
				for len(r) > w {
					chunk := w
					if tail := len(r) - w; tail < 3 && w > 3 {
						chunk = w - (3 - tail)
					}
					lines = append(lines, string(r[:chunk]))
					r = r[chunk:]
				}
				word = string(r)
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

// displayPath shortens a path under home to ~/. This keeps long config and
// skill paths on one line instead of wrapping into unreadable fragments.
func displayPath(home, path string) string {
	if home == "" || path == "" {
		return path
	}
	if path == home {
		return "~"
	}
	sep := string(filepath.Separator)
	if strings.HasPrefix(path, home+sep) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}

// kv formats a detail row: quiet key, bright full-width wrapped value.
func kv(key, val string, w int) []string {
	prefix := key + ": "
	firstW := w - len([]rune(prefix))
	if firstW < 8 {
		return []string{styles.DetailKey.Render(key)}
	}
	// The first line shares its width with the prefix; continuation
	// lines get the full width minus the indent. (v2 panels
	// word-wrap overflow, so every emitted line must fit.)
	wrapped := wrapKV(val, firstW, w-len([]rune(prefix)))
	indent := strings.Repeat(" ", len([]rune(prefix)))
	out := make([]string, 0, len(wrapped))
	for i, line := range wrapped {
		if i == 0 {
			out = append(out, styles.DetailKey.Render(prefix)+styles.DialogContent.Render(line))
		} else {
			out = append(out, indent+styles.DialogContent.Render(line))
		}
	}
	return out
}

// kvStatus is kv with the value colored by statusVal: enable-state
// reads green/muted instead of uniform bright. Multi-line values fall
// back to plain kv so width budgets always hold.
func kvStatus(key, val string, w int) []string {
	if len([]rune(val)) > w-len([]rune(key))-2 {
		return kv(key, val, w)
	}
	return []string{styles.DetailKey.Render(key+": ") + statusVal(val)}
}

// rule draws a full-width hairline between detail sections.
func rule(w int) string {
	if w < 1 {
		return ""
	}
	return styles.Rule.Render(strings.Repeat("─", w))
}

// statusVal colors well-known status words semantically while leaving
// the rest of the value bright.
func statusVal(val string) string {
	switch {
	case val == "installed" || val == "on" || strings.HasSuffix(val, "· ✓ live"):
		return styles.StatusOk.Render(val)
	case val == "not installed" || val == "off" || strings.HasPrefix(val, "off ("):
		return styles.PanelMeta.Render(val)
	case strings.Contains(val, "✘ unhealthy") || strings.Contains(val, "✘ fail"):
		return styles.StatusErr.Render(val)
	default:
		return styles.DialogContent.Render(val)
	}
}

// splitChunk picks a hard-split width that never leaves a 1-2 character
// orphan on the final line when the token can be split more evenly.
func splitChunk(remaining, w int) int {
	chunk := w
	if tail := remaining - w; tail < 3 && w > 3 {
		chunk = w - (3 - tail)
	}
	return chunk
}

// wrapKV word-wraps s so the first line fits firstW runes and
// continuation lines fit restW. Long words hard-split. Unlike
// re-wrapping already-split text, it never injects spaces into
// unsplittable tokens like file paths.
func wrapKV(s string, firstW, restW int) []string {
	if firstW <= 0 {
		firstW = 1
	}
	if restW <= 0 {
		restW = 1
	}
	var lines []string
	for _, para := range strings.Split(s, "\n") {
		if strings.TrimSpace(para) == "" {
			lines = append(lines, "")
			continue
		}
		var cur []string
		curLen, limit := 0, firstW
		flush := func() {
			if curLen > 0 {
				lines = append(lines, strings.Join(cur, " "))
				cur, curLen = nil, 0
			}
			limit = restW
		}
		for _, word := range strings.Fields(para) {
			for len([]rune(word)) > limit && curLen == 0 {
				r := []rune(word)
				chunk := splitChunk(len(r), limit)
				lines = append(lines, string(r[:chunk]))
				word = string(r[chunk:])
				limit = restW
			}
			wl := len([]rune(word))
			switch {
			case curLen == 0 && wl <= limit:
				cur, curLen = []string{word}, wl
			case curLen == 0:
				lines = append(lines, word)
				limit = restW
			case curLen+1+wl <= limit:
				cur = append(cur, word)
				curLen += 1 + wl
			default:
				flush()
				for len([]rune(word)) > limit {
					r := []rune(word)
					chunk := splitChunk(len(r), limit)
					lines = append(lines, string(r[:chunk]))
					word = string(r[chunk:])
				}
				cur, curLen = []string{word}, len([]rune(word))
			}
		}
		flush()
	}
	if len(lines) == 0 {
		return []string{""}
	}
	return lines
}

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
	case TabAudit:
		refs := m.filteredAuditRefs()
		if len(refs) == 0 || m.sel[TabAudit] >= len(refs) {
			return []string{"Nothing selected"}
		}
		return detailAudit(m, refs[m.sel[TabAudit]].idx, w)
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
	on, drift, proj, local := 0, 0, 0, 0
	for _, s := range t.MCPServers {
		if s.Enabled {
			on++
		}
		if s.Drift {
			drift++
		}
		switch s.Scope {
		case "project":
			proj++
		case "local":
			local++
		}
	}
	lines := []string{titleLine(t.DisplayName, t.Name, w)}
	lines = append(lines, kvStatus("Status", status, w)...)
	lines = append(lines, rule(w))
	format := ""
	if def := config.FindToolByName(t.Name); def != nil {
		format = string(def.Format)
	}
	cfg := displayPath(m.sc.Home(), t.ConfigPath)
	lines = append(lines, kv("Config", cfg, w)...)
	if format != "" {
		lines = append(lines, kv("Format", format, w)...)
	}
	lines = append(lines, kv("Servers",
		fmt.Sprintf("%d on · %d off · %d drift", on, len(t.MCPServers)-on, drift), w)...)
	if local > 0 || proj > 0 {
		var scopes []string
		if local > 0 {
			scopes = append(scopes, fmt.Sprintf("%d local", local))
		}
		if proj > 0 {
			scopes = append(scopes, fmt.Sprintf("%d project", proj))
		}
		lines = append(lines, kv("Scope", strings.Join(scopes, " · ")+" scoped", w)...)
	}
	loaded := 0
	type serverLoad struct {
		name  string
		tools int
	}
	var loads []serverLoad
	for _, s := range t.MCPServers {
		if res := m.sc.CachedProbe(s); res.Tools > 0 {
			loaded += res.Tools
			loads = append(loads, serverLoad{name: s.Name, tools: res.Tools})
		}
	}
	if loaded > 0 {
		label := fmt.Sprintf("%d tool definitions loaded (budget %d)", loaded, audit.DefaultToolBudget)
		if loaded > audit.DefaultToolBudget {
			label += " · over budget"
		}
		lines = append(lines, kv("Loaded", label, w)...)
		sort.Slice(loads, func(i, j int) bool {
			if loads[i].tools != loads[j].tools {
				return loads[i].tools > loads[j].tools
			}
			return loads[i].name < loads[j].name
		})
		var parts []string
		for i, l := range loads {
			if i >= 6 {
				parts = append(parts, fmt.Sprintf("+%d more below", len(loads)-6))
				break
			}
			parts = append(parts, fmt.Sprintf("%s %d", l.name, l.tools))
		}
		lines = append(lines, kv("By server", strings.Join(parts, " · "), w)...)
	}
	lines = append(lines, kv("Skills", fmt.Sprintf("%d", len(t.Skills)), w)...)
	lines = append(lines, kv("Agents", fmt.Sprintf("%d", len(t.Agents)), w)...)
	if n := m.toolErrCount(t.Name); n > 0 {
		lines = append(lines, kv("Errors",
			fmt.Sprintf("%d · press E for the Errors tab", n), w)...)
	}
	if t.HasConfigDrift {
		lines = append(lines, kv("Drift",
			"this tool's definitions differ from other tools (canonical sync: S)", w)...)
	}
	// Per-server roster: every definition with its own state dot, so
	// the pane shows composition instead of trailing blank space.
	if len(t.MCPServers) > 0 {
		lines = append(lines, "", styles.SectionHead.Render("Servers"))
		names := make([]struct {
			name string
			on   bool
		}, 0, len(t.MCPServers))
		for _, s := range t.MCPServers {
			names = append(names, struct {
				name string
				on   bool
			}{s.Name, s.Enabled})
		}
		sort.Slice(names, func(i, j int) bool { return names[i].name < names[j].name })
		for _, s := range names {
			dot := styles.DotOff.Render("○")
			state, statePlain := styles.PanelMeta.Render("off"), "off"
			if s.on {
				dot = styles.DotOn.Render("●")
				state, statePlain = styles.StatusOk.Render("on"), "on"
			}
			// Budget runes before styling: dot + spaces + state.
			nameW := w - 2 - 2 - len([]rune(statePlain))
			name := s.name
			if len([]rune(name)) > nameW {
				name = truncatePlain(name, nameW)
			}
			lines = append(lines, dot+" "+styles.DialogContent.Render(name)+"  "+state)
		}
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
	case "auth":
		status += " · oauth required"
	}
	lines := []string{titleLine(s.Name, s.Tool, w)}
	lines = append(lines, kvStatus("Status", status, w)...)
	lines = append(lines, rule(w))
	lines = append(lines, kv("Scope", s.Scope+" · "+displayPath(m.sc.Home(), s.SourcePath), w)...)
	if m.serverHasSecret(s) {
		lines = append(lines, kv("Secret", "plaintext credential detected · use ${VAR} and rotate; see Audit tab", w)...)
	}
	cap := capabilities.Analyze(s)
	if len(cap.Capabilities) > 0 {
		lines = append(lines, kv("Capabilities", strings.Join(cap.Capabilities, " · "), w)...)
	}
	if len(cap.PathRefs) > 0 {
		lines = append(lines, kv("Paths referenced", strings.Join(cap.PathRefs, ", "), w)...)
	}
	for _, warning := range cap.Warnings {
		lines = append(lines, kv("Capability note", warning, w)...)
	}
	if res := m.sc.CachedProbe(s); res.Tools > 0 && res.Status == "ok" {
		line := fmt.Sprintf("%d definitions", res.Tools)
		if est := res.EstimatedTokens(); est > 0 {
			line += fmt.Sprintf(" · ~%d est. tokens (%d schema bytes)", est, res.ToolSchemaBytes)
		}
		if res.LatencyMS > 0 {
			line += fmt.Sprintf(" · %d ms", res.LatencyMS)
		}
		lines = append(lines, kv("Tools", line, w)...)
	}
	if names := m.sc.CachedToolNames(s); len(names) > 0 {
		lines = append(lines, kv("Tool list", strings.Join(names, ", "), w)...)
	}
	if res := m.sc.CachedProbe(s); res.Status == "ok" || res.Status == "auth" {
		if res.ProtocolVersion != "" {
			lines = append(lines, kv("Protocol", res.ProtocolVersion, w)...)
		}
		if len(res.Extensions) > 0 {
			lines = append(lines, kv("Extensions", strings.Join(res.Extensions, ", "), w)...)
		}
		if strings.TrimSpace(res.Instructions) != "" {
			lines = append(lines, kv("Instructions", strings.TrimSpace(res.Instructions), w)...)
		}
		if len(res.RemoteSkills) > 0 {
			lines = append(lines, "", styles.SectionHead.Render("Remote skills (skills over MCP)"))
			for _, rs := range res.RemoteSkills {
				label := rs.Name
				if rs.Description != "" {
					label += " · " + rs.Description
				}
				lines = append(lines, kv("●", label, w)...)
			}
			lines = append(lines, styles.PanelMeta.Render("read-only · import explicitly: toolkitbox skills import-remote "+s.Name+" <skill>"))
		}
	}
	if checked := m.sc.HealthCheckedAt(s); !checked.IsZero() {
		lines = append(lines, kv("Checked", checked.Format("2006-01-02 15:04:05"), w)...)
	}
	if s.Drift {
		lines = append(lines, kv("Drift", "press c to adopt this definition as canonical", w)...)
	}
	if cs, err := m.sc.CanonicalServer(s.Name); err == nil && cs != nil {
		if diffs := scanner.DiffServerFields(s, *cs); len(diffs) > 0 {
			lines = append(lines, kv("Canonical diff", strings.Join(diffs, "; "), w)...)
		}
	}
	if len(s.Tools) > 0 {
		lines = append(lines, kv("Tool allow", strings.Join(s.Tools, ", "), w)...)
	}
	if len(s.ExcludeTools) > 0 {
		lines = append(lines, kv("Tool deny", strings.Join(s.ExcludeTools, ", "), w)...)
	}
	if s.Command != "" {
		run := strings.Join(append([]string{s.Command}, secrets.SanitizeArgs(s.Args)...), " ")
		lines = append(lines, kv("Run", run, w)...)
	}
	if s.URL != "" {
		lines = append(lines, kv("URL", secrets.SanitizeURL(s.URL), w)...)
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
		// Plaintext credentials stay masked. The full value remains one
		// editor away in the config file; env var references are shown
		// as-is because seeing the indirection is useful.
		if secrets.LooksLikeSecret(k, v) {
			lines = append(lines, kv("Env "+k, secrets.Mask(v), w)...)
			continue
		}
		lines = append(lines, kv("Env "+k, v, w)...)
	}
	if s.Drift {
		lines = append(lines, kv("Drift",
			"defined differently across tools · S previews canonical sync", w)...)
		// Per-tool breakdown: every definition side by side so the
		// difference is visible without opening each config file.
		lines = append(lines, "", styles.SectionHead.Render("Definitions by tool"))
		for _, t := range m.sc.Tools() {
			for _, d := range t.MCPServers {
				if d.Name != s.Name {
					continue
				}
				state := "on"
				if !d.Enabled {
					state = "off"
				}
				what := secrets.SanitizeURL(d.URL)
				if d.Command != "" {
					what = strings.Join(append([]string{d.Command}, secrets.SanitizeArgs(d.Args)...), " ")
				}
				var extra []string
				if len(d.Env) > 0 {
					extra = append(extra, fmt.Sprintf("%d env", len(d.Env)))
				}
				if len(d.Headers) > 0 {
					extra = append(extra, fmt.Sprintf("%d headers", len(d.Headers)))
				}
				if d.Scope == "project" {
					extra = append(extra, "project")
				}
				if len(extra) > 0 {
					what += " (" + strings.Join(extra, ", ") + ")"
				}
				lines = append(lines, kv(t.DisplayName+" "+state, what, w)...)
			}
		}
	}
	if s.HealthMsg != "" {
		lines = append(lines, kv("Health", s.HealthMsg, w)...)
	}
	if s.Health == "" {
		lines = append(lines, kv("Health", "unknown · press H to probe", w)...)
	}
	return lines
}

func detailSkill(m Model, idx, w int) []string {
	s := m.sc.Skills()[idx]
	status := "off (SKILL.md.disabled)"
	if s.Enabled {
		status = "on"
	}
	lines := []string{titleLine(s.Name, s.Tool, w)}
	lines = append(lines, kvStatus("Status", status, w)...)
	lines = append(lines, rule(w))
	lines = append(lines, kv("Path", displayPath(m.sc.Home(), s.Path), w)...)
	if s.Description != "" {
		lines = append(lines, kv("About", s.Description, w)...)
	} else {
		lines = append(lines, kv("About", "no description in SKILL.md frontmatter", w)...)
	}
	if raw, err := os.ReadFile(s.Path); err == nil {
		report := scanner.AnalyzeSkillTrust(string(raw))
		lines = append(lines, kv("Trust", report.Level+" · "+report.Summary(), w)...)
		if len(report.ToolPermissions) > 0 {
			lines = append(lines, kv("Tools declared", strings.Join(report.ToolPermissions, ", "), w)...)
		}
		for i, f := range report.Findings {
			if i >= 3 {
				lines = append(lines, kv("", fmt.Sprintf("+%d more trust signals (inspect in audit)", len(report.Findings)-3), w)...)
				break
			}
			loc := ""
			if f.Line > 0 {
				loc = fmt.Sprintf(" (line %d)", f.Line)
			}
			lines = append(lines, kv("Trust note", fmt.Sprintf("[%s] %s: %s%s", f.Severity, f.Category, f.Message, loc), w)...)
		}
	}
	if origin, err := scanner.LoadRemoteSkillOrigin(s.Path); err == nil {
		lines = append(lines, kv("Origin", origin.Tool+"/"+origin.Server+" · "+origin.URI, w)...)
		digest := origin.Digest
		if len(digest) > 12 {
			digest = digest[:12] + "…"
		}
		lines = append(lines, kv("Imported", origin.ImportedAt+" · sha256 "+digest+" · trust "+origin.TrustLevel, w)...)
		lines = append(lines, kv("Update", "toolkitbox skills check-remote "+s.Name, w)...)
	}
	lines = append(lines, kv("Toggle", "space renames SKILL.md ↔ SKILL.md.disabled (reversible)", w)...)
	lines = append(lines, skillPreview(s.Path, w)...)
	return lines
}

func detailAgent(m Model, idx, w int) []string {
	a := m.sc.Agents()[idx]
	status := "off (*.md.disabled)"
	if a.Enabled {
		status = "on"
	}
	lines := []string{titleLine(a.Name, a.Tool, w)}
	lines = append(lines, kvStatus("Status", status, w)...)
	lines = append(lines, rule(w))
	lines = append(lines, kv("File", displayPath(m.sc.Home(), a.Path), w)...)
	if a.Description != "" {
		lines = append(lines, kv("About", a.Description, w)...)
	} else {
		lines = append(lines, kv("About", "no description in frontmatter", w)...)
	}
	lines = append(lines, kv("Toggle", "space renames *.md ↔ *.md.disabled (reversible, rescans file presence)", w)...)
	lines = append(lines, skillPreview(a.Path, w)...)
	return lines
}

func detailError(m Model, idx, w int) []string {
	se := m.sc.Errors()[idx]
	errStr := se.Err.Error()
	if errStr == "" {
		errStr = "unknown error"
	}
	lines := []string{titleLine("Error", se.Tool, w)}
	lines = append(lines, rule(w))
	lines = append(lines, kv("Path", displayPath(m.sc.Home(), se.Path), w)...)
	lines = append(lines, kv("Error", errStr, w)...)
	lines = append(lines, kv("Fix", "e opens this path in $EDITOR, then r rescans", w)...)
	return lines
}

// skillPreview renders the first screenful of a skill/agent markdown
// file with glamour (frontmatter stripped, failures silent). The side
// pane slices overflow; the inspect overlay scrolls the full preview.
func skillPreview(path string, w int) []string {
	// Render the whole markdown body; the side pane slices it, while the
	// inspect overlay scrolls through every line.
	prev := scanner.RenderMarkdownPreview(path, w, 0, styles.IsDark())
	if prev == "" {
		return nil
	}
	return append([]string{styles.SectionHead.Render("Preview")}, strings.Split(prev, "\n")...)
}

// inspectWidth is the overlay content width, shared by openInspect
// (content build) and detailView (render) so wrap points agree.
func (m Model) inspectWidth() int {
	w := m.width - 10
	if w < 40 {
		w = 40
	}
	if w > 100 {
		w = 100
	}
	return w
}

const minInspectHeight = 5

func (m Model) inspectViewportSize() (int, int) {
	maxLines := m.height - 8
	if maxLines < minInspectHeight {
		maxLines = minInspectHeight
	}
	contentLines := strings.Count(m.inspectVP.GetContent(), "\n") + 1
	height := maxLines
	if contentLines < height {
		height = contentLines
	}
	if height < minInspectHeight {
		height = minInspectHeight
	}
	return m.inspectWidth() - 4, height
}

// syncInspectViewport keeps the stored viewport's width/height in step with
// the terminal so keyboard and wheel scrolling clamp against the real page
// size, not the viewport's zero-value height.
func (m *Model) syncInspectViewport() {
	w, h := m.inspectViewportSize()
	m.inspectVP.SetWidth(w)
	m.inspectVP.SetHeight(h)
}

func (m *Model) reflowInspect() {
	if !m.showDetail {
		return
	}
	y := m.inspectVP.YOffset()
	m.inspectVP.SetContent(strings.Join(m.detailLines(m.inspectWidth()-4), "\n"))
	m.syncInspectViewport()
	m.inspectVP.SetYOffset(y)
}

// openInspect loads the selected row's full details into the scrollable
// viewport and rewinds to the top.
func (m *Model) openInspect() {
	m.inspectVP.SetWidth(m.inspectWidth() - 4)
	m.inspectVP.SetContent(strings.Join(m.detailLines(m.inspectWidth()-4), "\n"))
	m.inspectVP.GotoTop()
	m.syncInspectViewport()
}

func (m *Model) scrollInspect(key string) bool {
	m.syncInspectViewport()
	switch key {
	case "up", "k":
		m.inspectVP.ScrollUp(1)
	case "down", "j":
		m.inspectVP.ScrollDown(1)
	case "pgup", "b", "ctrl+b":
		m.inspectVP.PageUp()
	case "pgdown", "f", "ctrl+f", " ":
		m.inspectVP.PageDown()
	case "g", "home":
		m.inspectVP.GotoTop()
	case "G", "end":
		m.inspectVP.GotoBottom()
	default:
		return false
	}
	return true
}

// detailView renders the inspect overlay: full details of the selected
// row in a scrollable viewport (keyboard and mouse), centered, capped to
// the terminal height.
func (m Model) detailView() string {
	w := m.inspectWidth()
	vp := m.inspectVP
	if vp.GetContent() == "" {
		// Content loads in openInspect on the `i` key; headless
		// renders (tests) flip showDetail directly, so build it
		// lazily here instead of showing a blank overlay.
		cp := m
		cp.openInspect()
		vp = cp.inspectVP
	} else {
		cp := m
		cp.syncInspectViewport()
		vp = cp.inspectVP
	}
	contentLines := strings.Count(vp.GetContent(), "\n") + 1
	y := vp.YOffset()
	var hint string
	if contentLines > vp.Height() {
		end := y + vp.Height()
		if end > contentLines {
			end = contentLines
		}
		hint = fmt.Sprintf("i/esc closes · ↑↓ j/k pgup/pgdn scroll · %d-%d of %d", y+1, end, contentLines)
	} else {
		hint = "i / esc closes · full list shown"
	}
	lines := append(strings.Split(vp.View(), "\n"), "", styles.EmptyHint.Render(truncatePlain(hint, w-4)))
	return styles.DialogBox.Render(strings.Join(lines, "\n"))
}
