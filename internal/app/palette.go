package app

// Command palette: OpenCode's palette namespace, ported to BubbleTea.
//
// OpenCode registers every action once as a named command and
// flattens getCommandEntries({namespace:"palette"}) into a filterable
// list with slash aliases and keybinding display; dispatchCommand runs
// the pick. The registry in command.go already supports the query
// side (commandsForTab). This file is the dialog: `:` opens a
// filterable list over the same table that dispatches, so the palette
// can never offer what dispatch cannot run. Filter reuses the app's
// substring + fuzzy matching; keys mirror the search layer (type to
// filter, up/down to move, enter to run, esc to close).

import (
	"fmt"
	"sort"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

// labelText prefers the human title, falling back to the command name.
func labelText(e paletteEntry) string {
	if e.cmd.title != "" {
		return e.cmd.title
	}
	return e.cmd.name
}

// ensurePaletteInput lazily builds the palette text field (New() does
// it eagerly; headless test models come through here instead).
func (m *Model) ensurePaletteInput() {
	if m.paletteInputInit {
		return
	}
	input := textinput.New()
	input.Prompt = ": "
	input.Placeholder = "command…"
	input.SetStyles(searchFieldStyles())
	m.paletteInput = input
	m.paletteInputInit = true
}

// openPalette shows the palette over the current tab (modal overlay).
func (m *Model) openPalette() tea.Cmd {
	m.ensurePaletteInput()
	m.showPalette = true
	m.paletteQuery = ""
	m.paletteSel = 0
	m.paletteInput.SetValue("")
	m.openOverlay(overlayPalette)
	return m.paletteInput.Focus()
}

// closePalette dismisses without running.
func (m *Model) closePalette() {
	m.showPalette = false
	m.paletteInput.Blur()
}

// paletteEntry is one listed command with its display keys.
type paletteEntry struct {
	cmd  command
	keys string
}

// paletteKeys joins the base-layer keys bound to a command.
func paletteKeys(name string) string {
	var keys []string
	for _, b := range baseBindings {
		if b.cmd == name {
			keys = append(keys, b.key)
		}
	}
	return strings.Join(keys, " ")
}

// paletteEntries lists the tab's commands filtered by the query:
// substring first, fuzzy fallback — the same two-stage match as list
// filtering, over name + title + description.
func (m Model) paletteEntries() []paletteEntry {
	q := strings.ToLower(strings.TrimSpace(m.paletteQuery))
	all := commandsForTab(m.activeTab)
	out := make([]paletteEntry, 0, len(all))
	for _, c := range all {
		if q == "" || strings.Contains(strings.ToLower(c.name+" "+c.title+" "+c.desc), q) ||
			fuzzyContains(strings.ToLower(c.name+" "+c.title), q) {
			out = append(out, paletteEntry{cmd: c, keys: paletteKeys(c.name)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].cmd.name < out[j].cmd.name })
	return out
}

// paletteKey handles keys while the palette owns input. Editing goes
// to the text field (L2 component fallback); navigation and submit
// are palette bindings.
func (m Model) paletteKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	entries := m.paletteEntries()
	switch key {
	case "esc", "escape":
		m.closePalette()
		// Pop the tracked frame so the stack stays balanced.
		for i := len(m.overlays) - 1; i >= 0; i-- {
			if m.overlays[i].kind == overlayPalette {
				m.overlays = append(m.overlays[:i], m.overlays[i+1:]...)
				break
			}
		}
		return m, nil
	case "up", "ctrl+p":
		if len(entries) > 0 {
			m.paletteSel = (m.paletteSel - 1 + len(entries)) % len(entries)
		}
		return m, nil
	case "down", "ctrl+n":
		if len(entries) > 0 {
			m.paletteSel = (m.paletteSel + 1) % len(entries)
		}
		return m, nil
	case "enter":
		if len(entries) == 0 {
			m.closePalette()
			return m, nil
		}
		if m.paletteSel < 0 || m.paletteSel >= len(entries) {
			m.paletteSel = 0
		}
		pick := entries[m.paletteSel].cmd
		m.closePalette()
		// Balance the stack: closePalette leaves the frame pop to
		// the shared closer for plain overlays, but the palette
		// closes here, so pop its frame directly.
		for i := len(m.overlays) - 1; i >= 0; i-- {
			if m.overlays[i].kind == overlayPalette {
				m.restoreFrame(m.overlays[i])
				m.overlays = append(m.overlays[:i], m.overlays[i+1:]...)
				break
			}
		}
		if fn, ok := appCommands[pick.name]; ok {
			return m, fn.run(&m)
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.paletteInput, cmd = m.paletteInput.Update(msg)
	m.paletteQuery = m.paletteInput.Value()
	m.paletteSel = 0
	return m, cmd
}

// paletteView renders the floating list: prompt + matches with the
// cursor row highlighted and bound keys right-aligned.
func (m Model) paletteView() string {
	entries := m.paletteEntries()
	w := m.width - 8
	if w > 64 {
		w = 64
	}
	if w < 30 {
		w = 30
	}
	maxRows := m.height - 12
	if maxRows < 3 {
		maxRows = 3
	}
	if maxRows > 12 {
		maxRows = 12
	}
	if m.paletteSel >= len(entries) {
		m.paletteSel = 0
	}
	lines := []string{styles.DialogTitle.Render("Command palette")}
	lines = append(lines, m.paletteInput.View())
	start := 0
	if m.paletteSel >= maxRows {
		start = m.paletteSel - maxRows + 1
	}
	if start > len(entries)-maxRows {
		start = len(entries) - maxRows
	}
	if start < 0 {
		start = 0
	}
	end := start + maxRows
	if end > len(entries) {
		end = len(entries)
	}
	shown := entries[start:end]
	if start > 0 {
		lines = append(lines, styles.PanelMeta.Render(fmt.Sprintf("  ↑ %d more above", start)))
	}
	for j, e := range shown {
		i := start + j
		label := truncatePlain(labelText(e), w-12)
		keys := truncatePlain(e.keys, 10)
		// Pad in plain cells, then style: measuring styled strings
		// would count ANSI escapes as width and chop the row.
		gap := w - lipgloss.Width(label) - lipgloss.Width(keys)
		if gap < 1 {
			gap = 1
		}
		if i == m.paletteSel {
			lines = append(lines, styles.SelRow.Render(label+strings.Repeat(" ", gap)+keys))
		} else {
			lines = append(lines, styles.RowDetail.Render(label)+
				strings.Repeat(" ", gap)+styles.PanelMeta.Render(keys))
		}
	}
	if end < len(entries) {
		lines = append(lines, styles.PanelMeta.Render(fmt.Sprintf("  ↓ %d more below", len(entries)-end)))
	}
	if len(entries) == 0 {
		lines = append(lines, styles.EmptyHint.Render("no matching command"))
	}
	lines = append(lines, styles.PanelMeta.Render("enter run · esc close"))
	return styles.DialogBox.Render(strings.Join(lines, "\n"))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [16]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
