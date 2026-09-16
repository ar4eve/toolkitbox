package app

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"github.com/toolkitbox/toolkitbox/internal/config"
	"github.com/toolkitbox/toolkitbox/internal/scanner"
	"github.com/toolkitbox/toolkitbox/internal/ui/styles"
)

type Tab int

const (
	TabTools Tab = iota
	TabMCPs
	TabSkills
	TabAgents
	TabErrors
	TabCount
)

type ref struct{ idx int }

type confirmKind int

const (
	confirmNone confirmKind = iota
	confirmMCP
	confirmSkill
	confirmAgent
	confirmToolWide
	confirmUndo
	confirmHealth
)

type pendingAction struct {
	kind     confirmKind
	mcp      ref
	skill    config.Skill
	agent    config.Agent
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
	// searchInput is the bubbles text field behind `/` search and the
	// `B` marketplace query: real cursor movement, unicode, paste and
	// in-place scrolling instead of the old manual rune append.
	searchInput textinput.Model
	// helpM renders the footer from the key registry with graceful
	// truncation (drops trailing hints + ellipsis on narrow screens).
	helpM help.Model
	// inspectVP makes the inspect overlay scrollable: long server
	// definitions scroll with the mouse wheel instead of being cut
	// with a "widen terminal" note. Keys still close the overlay —
	// only wheel messages are forwarded to the viewport.
	inspectVP viewport.Model
	// helpVP makes the help overlay scrollable on short terminals
	// instead of overflowing the screen (same pattern as inspect).
	helpVP viewport.Model
	// confirmForm is the huh confirmation dialog for destructive
	// actions (y yes · n no · esc cancel). confirmYes is heap-bound
	// because the form outlives individual Model copies.
	confirmForm *huh.Form
	confirmYes  *bool

	// Marketplace (skills.sh) transient state. marketMode arms the search
	// box: enter fires an async query, results land in showMarket overlay.
	marketMode    bool
	showMarket    bool
	marketLoading bool
	marketItems   []scanner.MarketplaceItem
	marketErr     string
	marketQuery   string

	loading     bool
	refreshing  bool
	showHelp    bool
	showConfirm bool
	showDetail  bool

	// spin is the bubbles spinner for indeterminate work (rescan,
	// health probe, marketplace query). Ticks only advance while
	// workPending, so a quiescent TUI stops waking up to re-render.
	spin          spinner.Model
	healthPending bool
	healthTarget  string
	pending       pendingAction

	statusMsg string
	errorMsg  string

	width  int
	height int
}

type scanDoneMsg struct{ sc *scanner.Scanner }
type scanErrMsg struct{ err error }
type healthDoneMsg struct {
	tool   string
	name   string
	health string
	msg    string
}
type marketDoneMsg struct {
	query string
	items []scanner.MarketplaceItem
	err   error
}
type editorDoneMsg struct{ err error }

// workPending reports whether background work is in flight. The spinner
// tick loop only continues while this is true, so a quiescent TUI stops
// waking up to re-render.
func (m Model) workPending() bool {
	return m.loading || m.refreshing || m.marketLoading || m.healthPending
}

func spinCmd() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(t time.Time) tea.Msg {
		return spinner.TickMsg{Time: t}
	})
}

// searchFieldStyles maps the palette onto the search text field.
func searchFieldStyles() textinput.Styles {
	return textinput.Styles{
		Focused: textinput.StyleState{
			Prompt: styles.SearchPrompt,
			Text:   styles.DialogContent,
		},
		Blurred: textinput.StyleState{
			Prompt: styles.SearchPrompt,
			Text:   styles.DialogContent,
		},
	}
}

// footerHelpStyles maps the palette onto the footer help bubble.
func footerHelpStyles() help.Styles {
	return help.Styles{
		ShortKey:       styles.FooterKey,
		ShortDesc:      styles.FooterLabel,
		ShortSeparator: styles.FooterLabel,
		Ellipsis:       styles.FooterLabel,
	}
}

// refreshComponentStyles re-applies the palette to stateful components
// after a theme change (tables rebuild their styles on every render,
// so they need nothing here).
func (m *Model) refreshComponentStyles() {
	m.searchInput.SetStyles(searchFieldStyles())
	m.helpM.Styles = footerHelpStyles()
	m.spin.Style = styles.StatusHint
}

func New() Model {
	styles.Init()
	spin := spinner.New(
		spinner.WithSpinner(spinner.Line),
		spinner.WithStyle(styles.StatusHint),
	)
	input := textinput.New()
	input.Prompt = "/ "
	input.Placeholder = "filter…"
	input.SetStyles(searchFieldStyles())
	hm := help.New()
	hm.ShortSeparator = " | "
	hm.Styles = footerHelpStyles()
	m := Model{
		sc:          scanner.New(),
		loading:     true,
		width:       80,
		height:      24,
		spin:        spin,
		searchInput: input,
		helpM:       hm,
		inspectVP:   viewport.New(),
		helpVP:      viewport.New(),
	}
	return m
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(scanCmd(), spinCmd(), tea.RequestBackgroundColor)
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
	case tea.BackgroundColorMsg:
		// Live theme follow: rebuild the palette and refresh the
		// stateful components (tables re-style on every render).
		styles.SetDark(msg.IsDark())
		m.refreshComponentStyles()
		return m, nil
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

	case healthDoneMsg:
		m.sc.SetHealth(msg.tool, msg.name, msg.health, msg.msg)
		m.healthPending = false
		m.healthTarget = ""
		if msg.health == "ok" {
			m.statusMsg = "✓ " + msg.name + " healthy: " + msg.msg
		} else if msg.health == "fail" {
			m.errorMsg = "✘ " + msg.name + " unhealthy: " + msg.msg
		} else {
			m.statusMsg = msg.name + " health unknown: " + msg.msg
		}
		return m, nil

	case marketDoneMsg:
		m.marketLoading = false
		m.marketQuery = msg.query
		if msg.err != nil {
			m.marketErr = msg.err.Error()
			m.marketItems = nil
		} else {
			m.marketErr = ""
			m.marketItems = msg.items
		}
		m.showMarket = true
		return m, nil

	case editorDoneMsg:
		if msg.err != nil {
			m.errorMsg = "Editor exited with error: " + msg.err.Error()
		} else {
			m.statusMsg = "Editor closed — rescanning…"
			m.refreshing = true
			return m, tea.Batch(scanCmd(), spinCmd())
		}
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		if m.workPending() {
			return m, tea.Batch(cmd, spinCmd())
		}
		return m, cmd

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.clampScroll()
		return m, nil

	// v2 splits mouse into per-type messages: wheel scrolls, click
	// selects. Overlays/dialogs own the screen: clicks are ignored
	// there, but the wheel scrolls the inspect viewport.
	case tea.MouseWheelMsg:
		if m.showDetail {
			var cmd tea.Cmd
			m.inspectVP, cmd = m.inspectVP.Update(msg)
			return m, cmd
		}
		if m.showHelp {
			var cmd tea.Cmd
			m.helpVP, cmd = m.helpVP.Update(msg)
			return m, cmd
		}
		if m.loading || m.showHelp || m.showConfirm || m.showMarket || m.marketLoading {
			return m, nil
		}
		if msg.Button == tea.MouseWheelUp {
			m.move(-3)
			return m, nil
		}
		if msg.Button == tea.MouseWheelDown {
			m.move(3)
			return m, nil
		}
		return m, nil

	case tea.MouseClickMsg:
		if m.loading || m.showHelp || m.showConfirm || m.showMarket || m.marketLoading || m.showDetail {
			return m, nil
		}
		if msg.Button == tea.MouseLeft {
			// With the side detail pane open, clicks landing in the
			// right pane select nothing.
			if m.sidePane() && msg.X >= m.width*62/100 {
				return m, nil
			}
			// Absolute Y → row index: above the first data row sit the
			// top chrome (header + tabs [+ search]) plus the panel's
			// border-top and title line — exactly chromeHeight() lines.
			clickRow := msg.Y - m.chromeHeight()
			visible := m.visibleItems()
			if clickRow >= 0 && clickRow < visible {
				m.setSelection(m.scroll[m.activeTab] + clickRow)
			}
		}
		return m, nil

	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}
	if m.showConfirm && m.confirmForm != nil {
		// huh completes over several messages (Accept queues
		// nextField, which queues nextGroup): anything the switch
		// above didn't handle belongs to the active dialog.
		_, cmd := m.confirmForm.Update(msg)
		return m.resolveConfirm(cmd)
	}
	return m, nil
}

// resolveConfirm settles the dialog after a forwarded message:
// aborted or rejected dismisses, completed + confirmed executes.
func (m Model) resolveConfirm(cmd tea.Cmd) (tea.Model, tea.Cmd) {
	switch m.confirmForm.State {
	case huh.StateAborted:
		m.cancelPending()
		return m, nil
	case huh.StateCompleted:
		if m.confirmYes != nil && *m.confirmYes {
			return m.execPending()
		}
		m.cancelPending()
		return m, nil
	}
	return m, cmd
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if m.searching {
		switch key {
		case "esc", "escape":
			m.searching = false
			m.searchQuery = ""
			m.searchInput.SetValue("")
			m.searchInput.Blur()
			m.marketMode = false
			m.clampSelections()
			return m, nil
		case "ctrl+c":
			return m, tea.Quit
		case "enter":
			if m.marketMode {
				q := strings.TrimSpace(m.searchQuery)
				m.marketMode = false
				m.searching = false
				m.searchQuery = ""
				m.searchInput.SetValue("")
				m.searchInput.Blur()
				m.marketLoading = true
				m.showMarket = false
				m.statusMsg = "Searching skills.sh for \"" + q + "\"…"
				return m, searchMarketplaceCmd(q)
			}
			return m, nil
		default:
			// The text field owns all other keys: real cursor
			// movement, unicode, paste, in-place scrolling.
			var cmd tea.Cmd
			m.searchInput, cmd = m.searchInput.Update(msg)
			m.searchQuery = m.searchInput.Value()
			m.clampSelections()
			return m, cmd
		}
	}

	if m.showDetail {
		// The inspect overlay owns all keys; any key dismisses it.
		// ctrl+c still quits so the overlay can never trap the user.
		if key == "ctrl+c" {
			return m, tea.Quit
		}
		m.showDetail = false
		return m, nil
	}

	if m.showMarket {
		m.showMarket = false
		return m, nil
	}

	if m.showHelp {
		m.showHelp = false
		return m, nil
	}

	if m.showConfirm {
		// The huh form owns y/n (and ctrl+c quits). huh has no
		// esc-abort, so esc cancels here to preserve the old
		// contract — a dialog can never trap the user.
		if key == "ctrl+c" {
			return m, tea.Quit
		}
		if key == "esc" || key == "escape" {
			m.cancelPending()
			return m, nil
		}
		if m.confirmForm == nil {
			initCmd := m.openConfirm()
			_, cmd := m.confirmForm.Update(msg)
			if st := m.confirmForm.State; st != huh.StateNormal {
				return m.resolveConfirm(nil)
			}
			return m, tea.Batch(initCmd, cmd)
		}
		_, cmd := m.confirmForm.Update(msg)
		return m.resolveConfirm(cmd)
	}

	switch key {
	case "ctrl+c", "q":
		return m, tea.Quit

	case "?":
		m.openHelp()

	case "/":
		m.searching = true
		m.searchQuery = ""
		m.searchInput.SetValue("")
		m.searchInput.Placeholder = "filter…"
		return m, m.searchInput.Focus()

	case "r":
		m.refreshing = true
		return m, tea.Batch(scanCmd(), spinCmd())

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

	case "A":
		m.activeTab = TabAgents
		m.sel[TabAgents] = 0
		m.scroll[TabAgents] = 0
		m.clampSelections()

	case "e":
		if m.activeTab == TabErrors {
			if cmd, err := m.editorCmd(); err != nil {
				m.errorMsg = err.Error()
			} else if cmd != nil {
				return m, cmd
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

	case "space": // v2 reports space as "space", never " "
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
				srv := m.sc.MCPServers()[refs[m.sel[TabMCPs]].idx]
				// Probing a stdio server executes its command: confirm first.
				label := "Check health of MCP server " + srv.Name + " (" + srv.Tool + ")?"
				if srv.Command != "" {
					label += " Runs: " + strings.Join(append([]string{srv.Command}, srv.Args...), " ")
				}
				m.pending = pendingAction{
					kind:  confirmHealth,
					mcp:   refs[m.sel[TabMCPs]],
					label: label,
				}
				m.showConfirm = true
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
			return m, tea.Batch(scanCmd(), spinCmd())
		}
	case "i":
		// Inspect: full details of the selected row (master-detail).
		// Enter/Space keep their toggle meaning; i is read-only.
		if m.listLen() > 0 {
			m.showDetail = true
			m.openInspect()
		}
	case "B":
		m.activeTab = TabSkills
		m.marketMode = true
		m.searching = true
		m.searchQuery = ""
		m.searchInput.SetValue("")
		m.searchInput.Placeholder = "skills.sh query…"
		m.statusMsg = "Marketplace: type query, Enter searches skills.sh, esc cancels"
		return m, m.searchInput.Focus()
	case "esc", "escape":
		m.errorMsg = ""
		m.statusMsg = ""
	}

	return m, nil
}

// editorCmd builds a tea.ExecProcess command opening the selected error's
// config path in $EDITOR/$VISUAL (fallback vi). Returns (nil, nil) when
// there is nothing to edit (status already set), or (nil, err) on failure.
func (m *Model) editorCmd() (tea.Cmd, error) {
	refs := m.filteredErrorRefs()
	if len(refs) == 0 || m.sel[TabErrors] >= len(refs) {
		m.statusMsg = "No error selected"
		return nil, nil
	}
	se := m.sc.Errors()[refs[m.sel[TabErrors]].idx]
	if se.Path == "" {
		return nil, fmt.Errorf("no path for error: %v", se.Err)
	}
	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = os.Getenv("VISUAL")
	}
	if editor == "" {
		editor = "vi"
	}
	parts := strings.Fields(editor)
	c := exec.Command(parts[0], append(parts[1:], se.Path)...)
	m.statusMsg = "Opening " + se.Path + "…"
	return tea.ExecProcess(c, func(err error) tea.Msg {
		return editorDoneMsg{err}
	}), nil
}

func healthCheckCmd(srv config.MCPServer) tea.Cmd {
	return func() tea.Msg {
		h, msg := scanner.ProbeServer(srv)
		return healthDoneMsg{tool: srv.Tool, name: srv.Name, health: h, msg: msg}
	}
}

func searchMarketplaceCmd(query string) tea.Cmd {
	return func() tea.Msg {
		items, err := scanner.SearchMarketplace(query, 10)
		return marketDoneMsg{query: query, items: items, err: err}
	}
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
	case TabAgents:
		refs := m.filteredAgentRefs()
		if len(refs) == 0 || m.sel[TabAgents] >= len(refs) {
			return
		}
		agent := m.sc.Agents()[refs[m.sel[TabAgents]].idx]
		verb := "Disable"
		if !agent.Enabled {
			verb = "Enable"
		}
		m.pending = pendingAction{
			kind:   confirmAgent,
			agent:  agent,
			enable: !agent.Enabled,
			label:  verb + " agent " + agent.Name + " (" + agent.Tool + ")?",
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

// openConfirm builds the huh confirmation dialog for the pending
// action and inits it (activating the first group so keys work).
// The y/n/esc handling comes from huh's Confirm field; the result
// lands in confirmYes via a heap-bound accessor (the form outlives
// individual Model copies, so &m.field would dangle).
func (m *Model) openConfirm() tea.Cmd {
	m.confirmYes = new(bool)
	desc := "y yes · n no · esc cancel"
	if m.pending.kind == confirmUndo {
		desc = "restores the most recent backup from ~/.toolkitbox/backups/ · y yes · n no · esc cancel"
	}
	m.confirmForm = huh.NewForm(
		huh.NewGroup(
			huh.NewConfirm().
				Title(m.pending.label).
				Description(desc).
				Affirmative("Yes").
				Negative("No").
				Value(m.confirmYes),
		),
	)
	m.showConfirm = true
	return m.confirmForm.Init()
}

// cancelPending dismisses the dialog without acting.
func (m *Model) cancelPending() {
	m.showConfirm = false
	m.pending = pendingAction{}
	m.confirmForm = nil
}

func (m Model) execPending() (tea.Model, tea.Cmd) {
	act := m.pending
	m.showConfirm = false
	m.pending = pendingAction{}
	m.confirmForm = nil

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

	case confirmAgent:
		if err := m.sc.ApplyAgentToggle(act.agent, act.enable); err != nil {
			m.errorMsg = humanizeErr(err)
		} else {
			m.statusMsg = doneMessage(act.enable, "agent "+act.agent.Name+" ("+act.agent.Tool+")")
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

	case confirmHealth:
		server := m.sc.MCPServers()[act.mcp.idx]
		m.healthPending = true
		m.healthTarget = server.Name + " (" + server.Tool + ")"
		m.statusMsg = "Checking " + m.healthTarget + "…"
		return m, tea.Batch(healthCheckCmd(server), spinCmd())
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
