package app

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/ar4eve/toolkitbox/internal/ai"
	"github.com/ar4eve/toolkitbox/internal/settings"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

const (
	settingTheme = iota
	settingAppearance
	settingAI
	settingProbeWorkers
	settingBackupRetention
	settingRowCount
)

func (m *Model) openSettings() {
	if st, err := settings.Load(m.sc.Home()); err == nil {
		m.prefs = settings.Normalize(st)
	} else {
		m.errorMsg = "settings load failed: " + err.Error()
	}
	m.settingsSel = 0
	m.openOverlay(overlaySettings)
}

// applyAppearance resolves the saved appearance into the palette.
func (m *Model) applyAppearance() {
	switch m.prefs.Mode {
	case "dark":
		styles.SetDark(true)
		m.pinBG = true
	case "light":
		styles.SetDark(false)
		m.pinBG = true
	default:
		m.pinBG = !m.prefs.FollowBackground()
		styles.SetDark(m.terminalDark)
	}
	m.refreshComponentStyles()
}

func (m *Model) saveSettings() {
	if err := settings.Save(m.sc.Home(), m.prefs); err != nil {
		m.errorMsg = "settings save failed: " + err.Error()
		return
	}
	m.statusMsg = "Settings saved"
}

func (m Model) appearanceLabel() string {
	switch m.prefs.Mode {
	case "dark":
		return "Dark (pinned)"
	case "light":
		return "Light (pinned)"
	default:
		if !m.prefs.FollowBackground() {
			return "Auto (pinned)"
		}
		return "Auto (follow terminal)"
	}
}

func (m *Model) cycleTheme(delta int) {
	names := styles.ThemeNames()
	cur := 0
	for i, n := range names {
		if n == styles.ThemeName() {
			cur = i
			break
		}
	}
	cur = (cur + delta + len(names)) % len(names)
	if styles.SetTheme(names[cur]) {
		m.prefs.Theme = names[cur]
	}
}

func (m *Model) cycleAppearance(delta int) {
	order := []string{"auto", "dark", "light"}
	cur := 0
	for i, n := range order {
		if n == m.prefs.Mode {
			cur = i
			break
		}
	}
	cur = (cur + delta + len(order)) % len(order)
	m.prefs.Mode = order[cur]
	if m.prefs.Mode == "auto" {
		m.prefs.FollowBG = nil
	}
	m.applyAppearance()
}

func (m *Model) cycleAIProvider(delta int) {
	order := []string{ai.ProviderOff, ai.ProviderOllama, ai.ProviderOpenAI, ai.ProviderOpenRouter}
	cur := 0
	for i, n := range order {
		if n == m.prefs.AIProvider {
			cur = i
			break
		}
	}
	cur = (cur + delta + len(order)) % len(order)
	m.prefs.AIProvider = order[cur]
	m.prefs.AIBaseURL = ""
	m.prefs.AIModel = ""
}

func (m *Model) adjustSetting(delta int) {
	switch m.settingsSel {
	case settingTheme:
		m.cycleTheme(delta)
	case settingAppearance:
		m.cycleAppearance(delta)
	case settingAI:
		m.cycleAIProvider(delta)
	case settingProbeWorkers:
		m.prefs.ProbeWorkers += delta
		if m.prefs.ProbeWorkers < 1 {
			m.prefs.ProbeWorkers = 1
		}
		if m.prefs.ProbeWorkers > 16 {
			m.prefs.ProbeWorkers = 16
		}
		m.probeWorkers = m.prefs.ProbeWorkers
	case settingBackupRetention:
		m.prefs.BackupRetention += delta
		if m.prefs.BackupRetention < 1 {
			m.prefs.BackupRetention = 1
		}
		if m.prefs.BackupRetention > 100 {
			m.prefs.BackupRetention = 100
		}
	default:
		return
	}
	m.saveSettings()
	m.refreshComponentStyles()
}

func (m Model) settingsKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		m.settingsSel = (m.settingsSel - 1 + settingRowCount) % settingRowCount
	case "down", "j":
		m.settingsSel = (m.settingsSel + 1) % settingRowCount
	case "left", "h":
		m.adjustSetting(-1)
	case "right", "l", "enter", "space":
		m.adjustSetting(1)
	case "esc", "q":
		m.closeTopOverlay()
	}
	return m, nil
}

func (m Model) settingsView() string {
	bodyW := overlayBodyWidth(m)
	lines := []string{
		styles.DialogTitle.Render("Settings"),
		styles.PanelMeta.Render(truncatePlain("saved to "+displayPath(m.sc.Home(), settings.Path(m.sc.Home())), bodyW)),
		"",
	}
	rows := []struct{ label, value string }{
		{"Theme", styles.ThemeName()},
		{"Appearance", m.appearanceLabel()},
		{"AI assistant", ai.ProviderLabel(m.prefs.AIProvider, m.prefs.AIModel)},
		{"Probe workers", itoa(m.prefs.ProbeWorkers)},
		{"Backup retention", itoa(m.prefs.BackupRetention)},
	}
	labelW := 18
	for i, row := range rows {
		marker := "  "
		if i == m.settingsSel {
			marker = "› "
		}
		text := marker + padOrTruncate(row.label, labelW) + row.value
		text = truncatePlain(text, bodyW)
		if i == m.settingsSel {
			lines = append(lines, styles.SelRow.Render(" "+strings.TrimPrefix(text, marker)+" "))
		} else {
			lines = append(lines, styles.DialogContent.Render(text))
		}
	}
	lines = append(lines, "", styles.SectionHead.Render("Preview"))
	preview := styles.LogoBadge.Render(" toolkitbox ") + " " +
		styles.StatusOk.Render("ok") + " " + styles.StatusWarn.Render("warn") + " " +
		styles.StatusErr.Render("error") + " " + styles.SelRow.Render(" selected ")
	lines = append(lines, preview)
	lines = append(lines, "", styles.PanelMeta.Render(truncatePlain("Auto follows the terminal background on startup and live probes.", bodyW)))
	lines = append(lines, styles.PanelMeta.Render(truncatePlain("Dark and Light pin the app palette regardless of terminal theme.", bodyW)))
	lines = append(lines, styles.PanelMeta.Render(truncatePlain("AI is optional and only runs on demand; keys come from env, never config.json.", bodyW)))
	lines = append(lines, "", styles.EmptyHint.Render(truncatePlain("↑↓ select · ←/→ or enter changes · esc closes", bodyW)))
	return styles.DialogBox.Render(strings.Join(lines, "\n"))
}
