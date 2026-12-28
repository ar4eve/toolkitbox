package app

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/ar4eve/toolkitbox/internal/ai"
	"github.com/ar4eve/toolkitbox/internal/audit"
	"github.com/ar4eve/toolkitbox/internal/scanner"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

type aiExplainDoneMsg struct {
	answer string
	err    string
}

func (m Model) aiConfig() ai.Config {
	return ai.Resolve(m.prefs.AIProvider, m.prefs.AIBaseURL, m.prefs.AIModel)
}

func aiSetupHint() string {
	return "AI assistant is off. Press esc, open , Settings, and choose AI assistant: Ollama (local) or OpenAI/OpenRouter via environment API key. " +
		"You can also edit ~/.toolkitbox/config.json with ai_provider, ai_base_url, and ai_model."
}

// openAIExplain opens the optional audit explainer. It is strictly user
// triggered; nothing is sent until this command runs.
func (m *Model) openAIExplain() tea.Cmd {
	cfg := m.aiConfig()
	m.aiProvider = ai.ProviderLabel(cfg.Provider, cfg.Model)
	m.aiErr = ""
	m.aiLines = nil
	m.aiScroll = 0
	m.aiLoading = false
	if !ai.Configured(cfg) {
		m.aiErr = aiSetupHint()
		m.openOverlay(overlayAI)
		return nil
	}
	if err := ai.ValidateBaseURL(cfg.BaseURL, cfg.APIKey != ""); err != nil {
		m.aiErr = "AI configuration error: " + err.Error()
		m.openOverlay(overlayAI)
		return nil
	}
	if _, _, keyEnv := ai.Preset(cfg.Provider); cfg.APIKey == "" && (cfg.Provider == ai.ProviderOpenAI || cfg.Provider == ai.ProviderOpenRouter) {
		m.aiErr = "Set " + keyEnv + " in your environment (or TOOLKITBOX_AI_API_KEY) before using " + cfg.Provider + "."
		m.openOverlay(overlayAI)
		return nil
	}
	report := m.buildAuditForAI()
	m.aiLoading = true
	m.openOverlay(overlayAI)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		ans, err := ai.NewClient().Explain(ctx, cfg, report, "")
		if err != nil {
			return aiExplainDoneMsg{err: err.Error()}
		}
		return aiExplainDoneMsg{answer: ans}
	}
}

// buildAuditForAI uses the same static audit report as `toolkitbox audit`
// (no health probing) so no commands or extra network calls run here.
func (m Model) buildAuditForAI() audit.Report {
	snap := m.sc.Snapshot()
	pc, _ := scanner.LoadProbeConsent(m.sc.Home())
	return audit.Build(snap, audit.Options{
		Home:          m.sc.Home(),
		ProjectRoot:   m.sc.ProjectRoot(),
		Canonical:     m.sc.CanonicalServers(),
		CanonicalPath: m.sc.CanonicalPath(),
		ProbeConsent:  pc,
		ProbeWorkers:  m.prefs.ProbeWorkers,
		ToolBudget:    audit.DefaultToolBudget,
	})
}

func (m Model) aiKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		if m.aiScroll > 0 {
			m.aiScroll--
		}
	case "down", "j":
		m.aiScroll++
	case "pgup":
		m.aiScroll -= 6
		if m.aiScroll < 0 {
			m.aiScroll = 0
		}
	case "pgdown":
		m.aiScroll += 6
	case "g":
		m.aiScroll = 0
	case "G":
		m.aiScroll = 1 << 20
	case "esc", "q":
		m.closeTopOverlay()
		return m, nil
	}
	m.clampAIScroll()
	return m, nil
}

func (m *Model) clampAIScroll() {
	_, rows := m.aiWindow()
	maxScroll := len(rows) - m.aiVisibleRows()
	if maxScroll < 0 {
		maxScroll = 0
	}
	if m.aiScroll > maxScroll {
		m.aiScroll = maxScroll
	}
	if m.aiScroll < 0 {
		m.aiScroll = 0
	}
}

func (m Model) aiVisibleRows() int {
	n := m.height - 13
	if n < 3 {
		n = 3
	}
	return n
}

func (m Model) aiWindow() ([]string, []string) {
	bodyW := overlayBodyWidth(m)
	var out []string
	if m.aiErr != "" {
		for _, line := range wrapText(m.aiErr, bodyW) {
			out = append(out, styles.StatusWarn.Render(line))
		}
		return out, out
	}
	if m.aiLoading {
		out = append(out, styles.DialogContent.Render(m.spin.View()+" Asking "+m.aiProvider+"…"))
		return out, out
	}
	for _, line := range strings.Split(strings.Join(m.aiLines, "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			out = append(out, "")
			continue
		}
		for _, wrapped := range wrapText(line, bodyW) {
			out = append(out, styles.DialogContent.Render(wrapped))
		}
	}
	return out, out
}

func (m Model) aiView() string {
	bodyW := overlayBodyWidth(m)
	lines := []string{
		styles.DialogTitle.Render("AI audit explainer"),
		styles.PanelMeta.Render(truncatePlain("provider: "+m.aiProvider+" · sends redacted audit findings only, never env/header values", bodyW)),
		"",
	}
	all, _ := m.aiWindow()
	visible := m.aiVisibleRows()
	start := m.aiScroll
	if start > len(all) {
		start = len(all)
	}
	end := start + visible
	if end > len(all) {
		end = len(all)
	}
	if start > 0 {
		lines = append(lines, styles.PanelMeta.Render("  ↑ more above"))
	}
	lines = append(lines, all[start:end]...)
	if end < len(all) {
		lines = append(lines, styles.PanelMeta.Render("  ↓ more below"))
	}
	lines = append(lines, "", styles.EmptyHint.Render(truncatePlain("↑↓/pgup/pgdn scroll · esc closes", bodyW)))
	return styles.DialogBox.Render(strings.Join(lines, "\n"))
}
