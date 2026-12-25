package app

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

// formatSyncChangeLines groups per-server changes by tool for the preview
// overlay: "claude  +github  ~fs  -old". maxTools=0 means show all lines
// (full diff); width<=4 disables truncation.
func formatSyncChangeLines(changes []scanner.SyncChange, width, maxTools int) []string {
	if len(changes) == 0 {
		return nil
	}
	order := []string{}
	byTool := map[string][]scanner.SyncChange{}
	for _, c := range changes {
		if _, ok := byTool[c.Tool]; !ok {
			order = append(order, c.Tool)
		}
		byTool[c.Tool] = append(byTool[c.Tool], c)
	}
	var lines []string
	for _, tool := range order {
		if maxTools > 0 && len(lines) >= maxTools {
			break
		}
		var parts []string
		for _, c := range byTool[tool] {
			mark := "+"
			switch c.Action {
			case "update":
				mark = "~"
			case "remove":
				mark = "-"
			}
			parts = append(parts, mark+c.Name)
		}
		line := tool + "  " + strings.Join(parts, "  ")
		if width > 4 {
			line = truncatePlain(line, width)
		}
		lines = append(lines, line)
	}
	if maxTools > 0 && len(order) > len(lines) {
		lines = append(lines, fmt.Sprintf("… +%d more tools (press d for full diff)", len(order)-len(lines)))
	}
	return lines
}

// markKey is the stable identity for an MCP server across rescans.
// Scope and source path are part of it so a global row and a project or
// local row with the same name can be marked independently.
func markKey(s config.MCPServer) string { return s.Key() }

func (m Model) markCount() int {
	n := 0
	for _, v := range m.marks {
		if v {
			n++
		}
	}
	return n
}

func (m *Model) toggleMark() {
	if m.marks == nil {
		m.marks = map[string]bool{}
	}
	refs := m.filteredMCPRefs()
	if m.activeTab != TabMCPs || len(refs) == 0 || m.sel[TabMCPs] >= len(refs) {
		m.statusMsg = "Marks are for MCP rows (switch with m, x to mark)"
		return
	}
	srv := m.sc.MCPServers()[refs[m.sel[TabMCPs]].idx]
	k := markKey(srv)
	if m.marks[k] {
		delete(m.marks, k)
		m.statusMsg = "Unmarked " + srv.Name
	} else {
		m.marks[k] = true
		m.statusMsg = fmt.Sprintf("Marked %s (%d marked · a applies to marks)", srv.Name, m.markCount())
	}
}

func (m *Model) clearMarks() {
	m.marks = map[string]bool{}
}

// markedRefs resolves live marks to current snapshot refs (skips
// servers that vanished since marking).
func (m Model) markedRefs() []ref {
	if m.markCount() == 0 {
		return nil
	}
	servers := m.sc.MCPServers()
	idx := map[string]int{}
	for i := range servers {
		idx[markKey(servers[i])] = i
	}
	var out []ref
	for k := range m.marks {
		if i, ok := idx[k]; ok {
			out = append(out, ref{idx: i})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := servers[out[i].idx], servers[out[j].idx]
		if a.Tool != b.Tool {
			return a.Tool < b.Tool
		}
		return a.Name < b.Name
	})
	return out
}

// syncView is the canonical-sync diff overlay: per-tool change counts,
// undo note, and apply/cancel wayfinding. Built from syncDryRun so S
// previews instead of only status-lining.
func (m Model) syncView() string {
	profile := m.sc.LastSyncProfile()
	titleText := "Canonical sync (" + m.sc.CanonicalScope() + ") · preview · all servers"
	if profile != "" {
		titleText = "Canonical sync (" + m.sc.CanonicalScope() + ") · preview · profile: " + profile
	}
	title := styles.DialogTitle.Render(titleText)
	var body string
	switch {
	case m.syncErr != "":
		body = styles.StatusErr.Render("✘ " + truncatePlain(m.syncErr, 64))
	default:
		total := 0
		for _, c := range m.syncRes {
			total += c
		}
		if total == 0 {
			body = styles.DialogContent.Render("Nothing to do · all tools match canonical.")
		} else {
			keys := make([]string, 0, len(m.syncRes))
			for k := range m.syncRes {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			rows := make([]string, 0, len(keys)+2)
			extra := 0
			for _, k := range keys {
				n := m.syncRes[k]
				if n == 0 {
					continue
				}
				if len(rows) >= 5 {
					extra++
					continue
				}
				rows = append(rows, fmt.Sprintf("• %s: %d server%s", k, n, plural(n)))
			}
			if extra > 0 {
				rows = append(rows, fmt.Sprintf("… +%d more tools", extra))
			}
			rows = append(rows, "", fmt.Sprintf("%d server%s would change", total, plural(total)))
			body = styles.DialogContent.Render(strings.Join(rows, "\n"))
			lines := m.syncLines
			mode := "compact"
			if m.syncFull {
				lines = formatSyncChangeLines(m.sc.LastSyncChanges(), overlayBodyWidth(m), 0)
				mode = "full"
			}
			if len(lines) > 0 {
				// Bound the preview to the terminal height; details stay
				// available via the full diff toggle and audit.
				maxLines := m.height - 19
				if maxLines < 4 {
					maxLines = 4
				}
				if len(lines) > maxLines {
					more := len(lines) - maxLines
					lines = append(append([]string(nil), lines[:maxLines]...), fmt.Sprintf("… %d more change lines · d toggles full diff", more))
				}
				body += "\n\n" + styles.SectionHead.Render("Changes ("+mode+")") + "\n" + styles.PanelMeta.Render(strings.Join(lines, "\n"))
			}
		}
	}
	if notes := m.sc.LastSyncNotes(); len(notes) > 0 {
		body += "\n\n" + styles.StatusWarn.Render(strings.Join(notes, "\n"))
	}
	if skipped := m.sc.LastSyncSkipped(); len(skipped) > 0 {
		keys := make([]string, 0, len(skipped))
		for k := range skipped {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		rows := make([]string, 0, len(keys))
		for _, k := range keys {
			rows = append(rows, fmt.Sprintf("skipped %s: %s", k, skipped[k]))
		}
		body += "\n" + styles.PanelMeta.Render(strings.Join(rows, "\n"))
	}
	hint := styles.EmptyHint.Render(truncatePlain("ctrl+s apply · d full diff · esc cancel · one undoable backup-backed step", overlayBodyWidth(m)))
	return styles.DialogBox.Render(title + "\n\n" + body + "\n\n" + hint)
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
