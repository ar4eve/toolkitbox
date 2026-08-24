package app

import (
	"errors"
	"strconv"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/toolkitbox/toolkitbox/internal/config"
	"github.com/toolkitbox/toolkitbox/internal/scanner"
	"github.com/toolkitbox/toolkitbox/internal/ui/styles"
)

type Tab int

const (
	TabTools Tab = iota
	TabMCPs
	TabSkills
)

type ref struct{ idx int }

type confirmKind int

const (
	confirmNone confirmKind = iota
	confirmMCP
	confirmSkill
	confirmToolWide
	confirmUndo
)

type pendingAction struct {
	kind     confirmKind
	mcp      ref
	skill    config.Skill
	tool     string
	enable   bool
	label    string
	undoDesc string
}

type Model struct {
	sc *scanner.Scanner

	activeTab Tab
	sel       [3]int
	scroll    [3]int

	searchQuery string
	searching   bool

	loading     bool
	refreshing  bool
	showHelp    bool
	showConfirm bool
	pending     pendingAction

	statusMsg string
	errorMsg  string

	width  int
	height int
}

type scanDoneMsg struct{ sc *scanner.Scanner }
type scanErrMsg struct{ err error }

func New() Model {
	styles.Init()
	m := Model{
		sc:      scanner.New(),
		loading: true,
		width:   80,
		height:  24,
	}
	return m
}

func (m Model) Init() tea.Cmd {
	return scanCmd()
}

func scanCmd() tea.Cmd {
	return func() tea.Msg {
		sc := scanner.New()
		if err := sc.ScanAll(); err != nil {
			return scanErrMsg{err}
		}
		return scanDoneMsg{sc}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case scanDoneMsg:
		m.sc = msg.sc
		m.loading = false
		m.refreshing = false
		m.clampSelections()
		return m, nil

	case scanErrMsg:
		m.loading = false
		m.refreshing = false
		m.errorMsg = "Scan failed: " + msg.err.Error()
		return m, nil

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.clampScroll()
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if m.searching {
		switch key {
		case "esc", "escape":
			m.searching = false
			m.searchQuery = ""
			m.clampSelections()
		case "backspace":
			if r := []rune(m.searchQuery); len(r) > 0 {
				m.searchQuery = string(r[:len(r)-1])
			}
			m.clampSelections()
		case "ctrl+c":
			return m, tea.Quit
		default:
			if msg.Type == tea.KeyRunes {
				m.searchQuery += string(msg.Runes)
				m.clampSelections()
			}
		}
		return m, nil
	}

	if m.showHelp {
		m.showHelp = false
		return m, nil
	}

	if m.showConfirm {
		switch key {
		case "y", "Y":
			return m.execPending()
		case "n", "N", "esc", "escape", " ", "q":
			m.showConfirm = false
			m.pending = pendingAction{}
		}
		return m, nil
	}

	switch key {
	case "ctrl+c", "q":
		return m, tea.Quit

	case "?":
		m.showHelp = true

	case "/":
		m.searching = true
		m.searchQuery = ""

	case "r":
		m.refreshing = true
		return m, scanCmd()

	case "t":
		m.activeTab = TabTools
		m.sel[TabTools] = 0
		m.scroll[TabTools] = 0
		m.clampSelections()

	case "m":
		m.activeTab = TabMCPs
		m.sel[TabMCPs] = 0
		m.scroll[TabMCPs] = 0
		m.clampSelections()

	case "s":
		m.activeTab = TabSkills
		m.sel[TabSkills] = 0
		m.scroll[TabSkills] = 0
		m.clampSelections()

	case "g":
		m.setSelection(0)

	case "G":
		m.setSelection(maxInt(0, m.listLen()-1))

	case "up", "k":
		m.move(-1)

	case "down", "j":
		m.move(1)

	case " ", "space":
		m.buildPending()
		if m.pending.kind != confirmNone {
			m.showConfirm = true
		} else {
			m.statusMsg = "Nothing to toggle here"
		}

	case "a":
		if m.activeTab == TabMCPs {
			m.buildToggleAll()
		}

	case "u":
		if desc, ok := m.sc.HistoryTopDesc(); ok {
			m.pending = pendingAction{kind: confirmUndo, label: desc, undoDesc: desc}
			m.showConfirm = true
		} else {
			m.statusMsg = "Nothing to undo yet"
		}

	case "esc", "escape":
		m.errorMsg = ""
		m.statusMsg = ""
	}

	return m, nil
}

func (m *Model) buildPending() {
	switch m.activeTab {
	case TabTools:
		refs := m.filteredToolRefs()
		if len(refs) == 0 || m.sel[TabTools] >= len(refs) {
			return
		}
		tool := m.sc.Tools()[refs[m.sel[TabTools]].idx]
		if !tool.Installed || len(tool.MCPServers) == 0 {
			m.statusMsg = tool.DisplayName + " has no MCP servers to toggle"
			return
		}
		anyDisabled := false
		for _, srv := range tool.MCPServers {
			if !srv.Enabled {
				anyDisabled = true
				break
			}
		}
		verb := "Disable ALL"
		if anyDisabled {
			verb = "Enable ALL"
		}
		m.pending = pendingAction{
			kind:   confirmToolWide,
			tool:   tool.Name,
			enable: anyDisabled,
			label:  verb + " MCP servers for " + tool.DisplayName + "?",
		}

	case TabMCPs:
		refs := m.filteredMCPRefs()
		if len(refs) == 0 || m.sel[TabMCPs] >= len(refs) {
			return
		}
		server := m.sc.MCPServers()[refs[m.sel[TabMCPs]].idx]
		verb := "Disable"
		if !server.Enabled {
			verb = "Enable"
		}
		m.pending = pendingAction{
			kind:   confirmMCP,
			mcp:    refs[m.sel[TabMCPs]],
			enable: !server.Enabled,
			label:  verb + " MCP server " + server.Name + " (" + server.Tool + ")?",
		}

	case TabSkills:
		refs := m.filteredSkillRefs()
		if len(refs) == 0 || m.sel[TabSkills] >= len(refs) {
			return
		}
		skill := m.sc.Skills()[refs[m.sel[TabSkills]].idx]
		verb := "Disable"
		if !skill.Enabled {
			verb = "Enable"
		}
		m.pending = pendingAction{
			kind:   confirmSkill,
			skill:  skill,
			enable: !skill.Enabled,
			label:  verb + " skill " + skill.Name + " (" + skill.Tool + ")?",
		}
	}
}

func (m *Model) buildToggleAll() {
	refs := m.filteredMCPRefs()
	if len(refs) == 0 {
		m.statusMsg = "No MCP servers listed"
		return
	}
	anyDisabled := false
	for _, r := range refs {
		if !m.sc.MCPServers()[r.idx].Enabled {
			anyDisabled = true
			break
		}
	}
	verb := "Disable ALL"
	if anyDisabled {
		verb = "Enable ALL"
	}
	m.pending = pendingAction{
		kind:   confirmToolWide,
		tool:   "__all__",
		enable: anyDisabled,
		label:  verb + " listed MCP servers?",
	}
}

func (m Model) execPending() (tea.Model, tea.Cmd) {
	act := m.pending
	m.showConfirm = false
	m.pending = pendingAction{}

	switch act.kind {
	case confirmMCP:
		server := m.sc.MCPServers()[act.mcp.idx]
		if err := m.sc.ApplyMCPToggle(server.Tool, server.Name, act.enable); err != nil {
			m.errorMsg = humanizeErr(err)
		} else {
			m.statusMsg = doneMessage(act.enable, server.Name+" ("+server.Tool+")")
		}

	case confirmSkill:
		if err := m.sc.ApplySkillToggle(act.skill, act.enable); err != nil {
			m.errorMsg = humanizeErr(err)
		} else {
			m.statusMsg = doneMessage(act.enable, "skill "+act.skill.Name+" ("+act.skill.Tool+")")
		}

	case confirmToolWide:
		var changed int
		var err error
		if act.tool == "__all__" {
			changed, err = m.toggleAllListed(act.enable)
		} else {
			changed, err = m.sc.ApplyToolWideToggle(act.tool, act.enable)
		}
		if err != nil {
			m.errorMsg = humanizeErr(err)
		}
		if changed > 0 {
			m.statusMsg = "Updated " + pluralServers(changed)
		} else if err == nil {
			m.statusMsg = "No changes needed"
		}

	case confirmUndo:
		desc, err := m.sc.UndoLast()
		if err != nil {
			m.errorMsg = "Undo failed: " + err.Error()
		} else {
			m.statusMsg = "Undid: " + desc
			m.refreshing = true
			return m, scanCmd()
		}
	}
	return m, nil
}

func (m *Model) toggleAllListed(enable bool) (int, error) {
	refs := m.filteredMCPRefs()
	changed := 0
	var firstErr error
	for _, r := range refs {
		server := m.sc.MCPServers()[r.idx]
		if server.Enabled == enable {
			continue
		}
		if err := m.sc.ApplyMCPToggle(server.Tool, server.Name, enable); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		changed++
	}
	return changed, firstErr
}

func humanizeErr(err error) string {
	if errors.Is(err, scanner.ErrCommentedConfig) {
		return "Config has comments; toolkitbox won't rewrite it. Edit manually or remove comments."
	}
	if errors.Is(err, scanner.ErrServerNotFound) {
		return "Server entry missing in config file; refresh and retry."
	}
	return err.Error()
}

func doneMessage(enabled bool, target string) string {
	if enabled {
		return "Enabled " + target
	}
	return "Disabled " + target
}

func pluralServers(n int) string {
	if n == 1 {
		return "1 server"
	}
	return strconv.Itoa(n) + " servers"
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
