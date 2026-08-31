package app

import (
	"errors"
	"fmt"
	"os"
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
	TabErrors
	TabCount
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
	sel       [TabCount]int
	scroll    [TabCount]int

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

	case tea.MouseMsg:
		if msg.Button == tea.MouseButtonWheelUp {
			m.move(-3)
			return m, nil
		}
		if msg.Button == tea.MouseButtonWheelDown {
			m.move(3)
			return m, nil
		}
		if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
			// map click row to selection (chrome offset +1 border)
			clickRow := msg.Y - m.chromeHeight() - 1
			visible := m.visibleItems()
			if clickRow >= 0 && clickRow < visible {
				m.setSelection(m.scroll[m.activeTab] + clickRow)
			}
		}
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

	case "e":
		if m.activeTab == TabErrors {
			if err := m.openSelectedError(); err != nil {
				m.errorMsg = err.Error()
			}
		} else if m.errorMsg != "" {
			// generic 'e' opens failing config (if path present in errorMsg)
			m.errorMsg = humanizeErr(scanner.ErrCommentedConfig) + " (press e in Errors tab)"
		} else {
			m.statusMsg = "Nothing to edit here (switch to Errors tab with 'E')"
		}

	case "E":
		m.activeTab = TabErrors
		m.sel[TabErrors] = 0
		m.scroll[TabErrors] = 0
		m.clampSelections()

	case "g":
		m.setSelection(0)

	case "G":
		m.setSelection(maxInt(0, m.listLen()-1))

	case "pgup", "ctrl+b":
		m.move(-m.visibleItems())
	case "pgdown", "ctrl+f":
		m.move(m.visibleItems())
	case "home":
		m.setSelection(0)
	case "end":
		m.setSelection(maxInt(0, m.listLen()-1))
	case "ctrl+n":
		m.move(1)
	case "ctrl+p":
		m.move(-1)
	case "enter":
		m.buildPending()
		if m.pending.kind != confirmNone {
			m.showConfirm = true
		}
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

	case "H":
		if m.activeTab == TabMCPs {
			refs := m.filteredMCPRefs()
			if len(refs) == 0 || m.sel[TabMCPs] >= len(refs) {
				m.statusMsg = "No MCP selected"
			} else {
				idx := refs[m.sel[TabMCPs]].idx
				m.statusMsg = "Checking health..."
				h, msg := m.sc.CheckHealth(idx)
				if h == "ok" {
					m.statusMsg = "✓ " + m.sc.MCPServers()[idx].Name + " healthy: " + msg
				} else if h == "fail" {
					m.errorMsg = "✘ " + m.sc.MCPServers()[idx].Name + " unhealthy: " + msg
				} else {
					m.statusMsg = m.sc.MCPServers()[idx].Name + " health unknown: " + msg
				}
			}
		} else {
			m.statusMsg = "Health check: switch to MCPs tab (m) then press H"
		}
	case "S":
		// Sync canonical → tools (dry-run preview then apply)
		res, err := m.sc.SyncCanonical(nil, true)
		if err != nil {
			m.errorMsg = err.Error()
		} else {
			total := 0
			for _, c := range res {
				total += c
			}
			if total == 0 {
				m.statusMsg = "Canonical sync: nothing to do (all tools up to date)"
			} else {
				m.statusMsg = fmt.Sprintf("Canonical sync dry-run: %d servers would change (press Ctrl+S to apply)", total)
			}
		}
	case "ctrl+s":
		res, err := m.sc.SyncCanonical(nil, false)
		if err != nil {
			m.errorMsg = err.Error()
		} else {
			total := 0
			for _, c := range res {
				total += c
			}
			m.statusMsg = fmt.Sprintf("Synced canonical → %d servers", total)
			m.refreshing = true
			return m, scanCmd()
		}
	case "B":
		m.activeTab = TabSkills
		m.searching = true
		m.searchQuery = ""
		m.statusMsg = "Marketplace: type to search skills.sh (enter to open, esc to cancel)"
	case "esc", "escape":
		m.errorMsg = ""
		m.statusMsg = ""
	}

	return m, nil
}

func (m *Model) openSelectedError() error {
	refs := m.filteredErrorRefs()
	if len(refs) == 0 || m.sel[TabErrors] >= len(refs) {
		return fmt.Errorf("no error selected")
	}
	se := m.sc.Errors()[refs[m.sel[TabErrors]].idx]
	path := se.Path
	if path == "" {
		return fmt.Errorf("no path for error: %v", se.Err)
	}
	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = os.Getenv("VISUAL")
	}
	if editor == "" {
		editor = "vi"
	}
	// suspend TUI and open editor (best-effort); Bubble Tea supports tea.Exec
	// but we shell out via suspend: close alt-screen is handled by caller.
	// Simple fallback: just report path.
	_ = editor
	// Use tea.ExecProcess style is not available in v1; fallback to informing user.
	// We attempt to exec directly — this will only work if we exit TUI.
	// For now, set status with full path so user can copy.
	m.statusMsg = "Open: " + path + " (set $EDITOR and press e again with TOOLKITBOX_ALLOW_COMMENT_STRIP=1 workaround)"
	// Try to launch editor by exiting alt-screen via external command
	// Bubble Tea v1 pattern: m.sc? Not; we signal via errorMsg hint.
	return nil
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
	case TabErrors:
		m.statusMsg = "Press 'e' to copy/open error path"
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
	servers := make([]config.MCPServer, 0, len(refs))
	for _, r := range refs {
		srv := m.sc.MCPServers()[r.idx]
		if srv.Enabled == enable {
			continue
		}
		servers = append(servers, srv)
	}
	if len(servers) == 0 {
		return 0, nil
	}
	return m.sc.ApplyBulkToggle(servers, enable)
}

func humanizeErr(err error) string {
	if errors.Is(err, scanner.ErrCommentedConfig) {
		return "Config has comments; press 'e' to open in $EDITOR or set TOOLKITBOX_ALLOW_COMMENT_STRIP=1 to strip (unsafe)."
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
