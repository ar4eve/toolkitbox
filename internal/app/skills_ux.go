package app

import (
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

type installAgentOption struct {
	tool string // toolkitbox tool name
	cli  string // vercel-labs/skills agent flag
}

// Mapping from toolkitbox tool names to the skills CLI agent ids
// (docs/agents.md in vercel-labs/skills).
var installAgentOptions = []installAgentOption{
	{"claude", "claude-code"},
	{"opencode", "opencode"},
	{"cursor", "cursor"},
	{"codex", "codex"},
	{"gemini", "gemini-cli"},
	{"cline", "cline"},
	{"windsurf", "windsurf"},
	{"qwen", "qwen-code"},
	{"continue", "continue"},
	{"amazonq", "amazon-q"},
	{"goose", "goose"},
	{"trae", "trae"},
	{"zed", "zed"},
	{"crush", "crush"},
	{"kilo", "kilo"},
	{"roo", "roo"},
	{"copilot", "github-copilot"},
	{"antigravity", "antigravity-cli"},
	{"kiro", "kiro-cli"},
	{"junie", "junie"},
	{"warp", "warp"},
	{"openhands", "openhands"},
	{"amp", "amp"},
	{"hermes", "hermes-agent"},
	{"vibe", "mistral-vibe"},
	{"openclaw", "openclaw"},
}

func skillsCLIAgent(tool string) string {
	for _, o := range installAgentOptions {
		if o.tool == tool {
			return o.cli
		}
	}
	return ""
}

func marketInstallArgs(source, skill string, global bool, agents []string) []string {
	args := []string{"skills", "add", source}
	if skill != "" {
		args = append(args, "--skill", skill)
	}
	if global {
		args = append(args, "-g")
	}
	for _, a := range agents {
		if a != "" {
			args = append(args, "-a", a)
		}
	}
	args = append(args, "-y")
	return args
}

func skillRemoveArgs(name string, global bool, agent string) []string {
	args := []string{"skills", "remove", name}
	if global {
		args = append(args, "-g")
	}
	if agent != "" {
		args = append(args, "-a", agent)
	}
	args = append(args, "-y")
	return args
}

func (m *Model) openInstallOptions(it scanner.MarketplaceItem) tea.Cmd {
	m.closeTopOverlay()
	m.installItem = it
	m.installGlobal = false
	m.installAgents = map[string]bool{}
	m.installSel = 0
	m.installAudit = scanner.SkillAudit{}
	m.installAuditLoading = false
	m.installAuditErr = ""
	m.openOverlay(overlayInstall)
	if !scanner.HasSkillsAuditToken() {
		return nil
	}
	source, skill := it.Source, it.SkillID
	if skill == "" {
		skill = it.Name
	}
	if source == "" || skill == "" {
		return nil
	}
	m.installAuditLoading = true
	return func() tea.Msg {
		a, err := scanner.FetchSkillAudit(source, skill)
		return installAuditMsg{source: source, skill: skill, audit: a, err: err}
	}
}

func (m Model) installSelectedAgents() []string {
	var out []string
	for _, o := range installAgentOptions {
		if m.installAgents[o.cli] {
			out = append(out, o.cli)
		}
	}
	return out
}

func (m Model) installKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	rows := 1 + len(installAgentOptions)
	if m.installSel < 0 {
		m.installSel = 0
	}
	if m.installSel >= rows {
		m.installSel = rows - 1
	}
	switch msg.String() {
	case "up", "k":
		m.installSel = (m.installSel - 1 + rows) % rows
	case "down", "j":
		m.installSel = (m.installSel + 1) % rows
	case " ", "space", "x":
		if m.installSel == 0 {
			m.installGlobal = !m.installGlobal
		} else {
			cli := installAgentOptions[m.installSel-1].cli
			m.installAgents[cli] = !m.installAgents[cli]
		}
	case "g":
		m.installGlobal = !m.installGlobal
	case "enter":
		skill := m.installItem.SkillID
		if skill == "" {
			skill = m.installItem.Name
		}
		if skill == "" || m.installItem.Source == "" {
			return m, nil
		}
		agents := m.installSelectedAgents()
		scope := "project"
		if m.installGlobal {
			scope = "global"
		}
		agentLabel := "auto-detected agents"
		if len(agents) > 0 {
			agentLabel = strings.Join(agents, ", ")
		}
		args := marketInstallArgs(m.installItem.Source, skill, m.installGlobal, agents)
		m.closeTopOverlay()
		m.pending = pendingAction{
			kind:          confirmInstallMarket,
			marketSource:  m.installItem.Source,
			marketSkill:   skill,
			installGlobal: m.installGlobal,
			installAgents: agents,
			label:         fmt.Sprintf("Install %s (%s · %s)?", m.installItem.Name, scope, agentLabel),
			desc:          "runs: npx " + strings.Join(args, " ") + " · y yes · n no · esc cancel",
		}
		m.openOverlay(overlayConfirm)
	}
	return m, nil
}

func (m Model) installView() string {
	bodyW := overlayBodyWidth(m)
	it := m.installItem
	skill := it.SkillID
	if skill == "" {
		skill = it.Name
	}
	title := styles.DialogTitle.Render(truncatePlain("Install skill · "+it.Name, bodyW))
	lines := []string{
		title,
		styles.PanelMeta.Render(truncatePlain(it.Source+"  ·  skill "+skill, bodyW)),
	}
	metaBits := []string{}
	if it.Curated {
		metaBits = append(metaBits, "curated")
	}
	if it.AuditStatus != "" {
		metaBits = append(metaBits, "audit: "+it.AuditStatus)
	}
	if len(metaBits) > 0 {
		lines = append(lines, styles.PanelMeta.Render(truncatePlain(strings.Join(metaBits, " · "), bodyW)))
	}
	switch {
	case m.installAuditLoading:
		lines = append(lines, styles.PanelMeta.Render("Security audit: checking…"))
	case m.installAuditErr != "":
		lines = append(lines, styles.PanelMeta.Render(truncatePlain("Security audit: "+m.installAuditErr, bodyW)))
	case m.installAudit.Status != "":
		auditLine := "Security audit: " + m.installAudit.Status
		if m.installAudit.Summary != "" {
			auditLine += " · " + m.installAudit.Summary
		}
		if len(m.installAudit.Findings) > 0 {
			auditLine += fmt.Sprintf(" · %d finding%s", len(m.installAudit.Findings), plural(len(m.installAudit.Findings)))
		}
		auditLine += " · local trust scan after install"
		lines = append(lines, styles.PanelMeta.Render(truncatePlain(auditLine, bodyW)))
	default:
		if !scanner.HasSkillsAuditToken() {
			lines = append(lines, styles.PanelMeta.Render(truncatePlain("Security audit: unavailable (set SKILLS_SH_TOKEN) · local trust scan after install", bodyW)))
		}
	}
	lines = append(lines, "")
	row := func(idx int, label string) string {
		marker := "  "
		if idx == m.installSel {
			marker = "› "
		}
		line := truncatePlain(marker+label, bodyW)
		if idx == m.installSel {
			return styles.SelRow.Render(line)
		}
		return styles.DialogContent.Render(line)
	}
	scope := "[ ] global (unchecked = project)"
	if m.installGlobal {
		scope = "[x] global (unchecked = project)"
	}
	lines = append(lines, row(0, scope), "")
	lines = append(lines, styles.PanelMeta.Render("Agents (none checked = skills CLI auto-detect):"))
	// Keep the picker bounded on short terminals: show a window around
	// the selected agent with above/below indicators instead of letting
	// the dialog grow taller than the screen.
	maxAgents := m.height - 16
	if maxAgents < 3 {
		maxAgents = 3
	}
	agentCount := len(installAgentOptions)
	selAgent := m.installSel - 1
	if selAgent < 0 {
		selAgent = 0
	}
	startAgent := 0
	if agentCount > maxAgents && selAgent >= maxAgents {
		startAgent = selAgent - maxAgents + 1
	}
	endAgent := startAgent + maxAgents
	if endAgent > agentCount {
		endAgent = agentCount
	}
	if startAgent > 0 {
		lines = append(lines, styles.PanelMeta.Render(fmt.Sprintf("    ↑ %d more above", startAgent)))
	}
	for i := startAgent; i < endAgent; i++ {
		o := installAgentOptions[i]
		mark := "[ ] "
		if m.installAgents[o.cli] {
			mark = "[x] "
		}
		lines = append(lines, row(i+1, mark+o.cli+"  ("+o.tool+")"))
	}
	if endAgent < agentCount {
		lines = append(lines, styles.PanelMeta.Render(fmt.Sprintf("    ↓ %d more below", agentCount-endAgent)))
	}
	args := marketInstallArgs(it.Source, skill, m.installGlobal, m.installSelectedAgents())
	lines = append(lines, "",
		styles.PanelMeta.Render(truncatePlain("command: npx "+strings.Join(args, " "), bodyW)),
		styles.EmptyHint.Render(truncatePlain("↑↓ select · space toggle · g scope · enter install · esc cancel", bodyW)))
	return styles.DialogBox.Render(strings.Join(lines, "\n"))
}

// requestSkillRemove removes the selected skill through the skills CLI.
func (m *Model) requestSkillRemove() {
	if m.sc == nil {
		return
	}
	if m.activeTab != TabSkills {
		m.statusMsg = "Remove skill: switch to Skills (s) first"
		return
	}
	refs := m.filteredSkillRefs()
	if len(refs) == 0 || m.sel[TabSkills] >= len(refs) {
		m.statusMsg = "No skill selected"
		return
	}
	skill := m.sc.Skills()[refs[m.sel[TabSkills]].idx]
	agent := skillsCLIAgent(skill.Tool)
	if agent == "" {
		m.statusMsg = "No skills CLI agent mapping for " + skill.Tool + "; remove the directory manually"
		return
	}
	global := true
	if root := config.FindProjectRoot(""); root != "" && strings.HasPrefix(skill.Path, root+string(os.PathSeparator)) {
		global = false
	}
	args := skillRemoveArgs(skill.Name, global, agent)
	scope := "project"
	if global {
		scope = "global"
	}
	m.pending = pendingAction{
		kind:          confirmSkillRemove,
		marketSkill:   skill.Name,
		installGlobal: global,
		installAgents: []string{agent},
		label:         fmt.Sprintf("Remove %s skill %s (%s)?", scope, skill.Name, skill.Tool),
		desc:          "runs: npx " + strings.Join(args, " ") + " · y yes · n no · esc cancel",
	}
	m.openOverlay(overlayConfirm)
}

func (m *Model) requestSkillsUpdate() {
	if m.sc == nil {
		return
	}
	m.pending = pendingAction{
		kind:  confirmSkillsUpdate,
		label: "Update installed skills?",
		desc:  "runs: npx skills update -y (project + global installs) · y yes · n no · esc cancel",
	}
	m.openOverlay(overlayConfirm)
}
