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
	"github.com/ar4eve/toolkitbox/internal/audit"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
	"github.com/ar4eve/toolkitbox/internal/settings"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

type Tab int

const (
	TabTools Tab = iota
	TabMCPs
	TabSkills
	TabAgents
	TabErrors
	TabAudit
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
	confirmRedo
	confirmHealth
	confirmHealthAll
	confirmInstallMarket
	confirmProfileDelete
	confirmServerDelete
	confirmSecretFix
	confirmSkillRemove
	confirmSkillsUpdate
	confirmProjectInit
	confirmClientSecretFix
)

type pendingAction struct {
	kind          confirmKind
	mcp           ref
	skill         config.Skill
	agent         config.Agent
	tool          string
	enable        bool
	label         string
	undoDesc      string
	desc          string
	marketSource  string
	marketSkill   string
	profileName   string
	serverName    string
	secretSource  string
	secretKey     string
	envVar        string
	installGlobal bool
	installAgents []string
	healthServers []config.MCPServer
	secretClient  bool
	secretServer  config.MCPServer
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
	marketMode         bool
	showMarket         bool
	marketLoading      bool
	marketItems        []scanner.MarketplaceItem
	marketErr          string
	marketQuery        string
	marketSel          int
	catalogInput       textinput.Model
	catalogInputInit   bool
	showCatalog        bool
	catalogSource      string
	catalogQuery       string
	catalogSearched    string
	catalogResults     []scanner.CatalogResult
	catalogItems       []scanner.CatalogItem
	catalogLoading     bool
	catalogSel         int
	catalogOffline     bool
	catalogSort        string
	catalogKind        string
	catalogInstallable bool
	catalogRecent      []scanner.CatalogRecentSearch

	loading             bool
	refreshing          bool
	showHelp            bool
	showWelcome         bool
	welcomeChecked      bool
	demo                bool
	showRemoteSkills    bool
	remoteSkillServer   config.MCPServer
	remoteSkillSel      int
	remoteSkillName     string
	remoteSkillContent  string
	remoteSkillURI      string
	remoteSkillTrust    *scanner.SkillTrustReport
	remoteSkillLoading  bool
	remoteSkillFetchErr string
	showPlugins         bool
	pluginSel           int
	showSettings        bool
	settingsSel         int
	showAI              bool
	aiLines             []string
	aiErr               string
	aiLoading           bool
	aiScroll            int
	aiProvider          string
	prefs               settings.Settings
	terminalDark        bool
	showConfirm         bool
	showDetail          bool
	// overlays is the dialog stack (see dialog.go): open/close go
	// through openOverlay/closeTopOverlay, which save and restore
	// focus. The show* flags stay the storage (View + tests).
	overlays []overlayFrame

	// spin is the bubbles spinner for indeterminate work (rescan,
	// health probe, marketplace query). Ticks only advance while
	// workPending, so a quiescent TUI stops waking up to re-render.
	spin          spinner.Model
	healthPending bool
	healthTarget  string
	pending       pendingAction

	statusMsg string
	errorMsg  string

	// marks is the bulk-selection set for MCPs (keyed by tool+chr(0)+name
	// so it survives rescans). `x` toggles the cursor row, `a` acts on
	// marks when non-empty else on the listed filter.
	marks map[string]bool

	// sync preview: S builds a dry-run diff overlay instead of only a
	// status line. showSync owns the screen; syncRes holds per-tool
	// change counts and syncLines the human diff.
	showSync  bool
	syncFull  bool
	syncRes   map[string]int
	syncLines []string
	syncErr   string

	// Settings and baseline integration.
	pinBG        bool
	probeWorkers int
	probeConsent *scanner.ProbeConsent
	regressions  []audit.Finding
	auditMemo    *auditMemo

	// Profiles overlay (tool budgets stored in canonical.json).
	showProfiles      bool
	profileSel        int
	profileCreating   bool
	profileErr        string
	profileInput      textinput.Model
	profileInputInit  bool
	profileEditing    bool
	profileEditOrig   string
	profileEditFields []textinput.Model
	profileEditFocus  int

	// Server import overlay (paste one-line mcpServers JSON into the editor).
	showServerImport  bool
	serverImportInput textinput.Model
	serverImportErr   string
	serverImportInit  bool

	// Curated preset browser (pinned npx packages).
	showPresets bool
	presetSel   int

	// Command log overlay (apply / undo / redo history).
	showLog   bool
	logScroll int

	// Per-server tool filter editor (allow/deny lists in canonical.json).
	showToolFilter   bool
	toolFilterServer config.MCPServer
	toolFilterAllow  textinput.Model
	toolFilterDeny   textinput.Model
	toolFilterFocus  int
	toolFilterSel    int
	toolFilterKnown  []string
	toolFilterErr    string
	toolFilterInit   bool

	// Server add/edit overlay (writes canonical.json).
	showServerEdit     bool
	serverFields       []textinput.Model
	serverFieldLabels  []string
	serverEditFocus    int
	serverEditOriginal string
	serverEditErr      string
	serverTestResult   string
	serverTestPending  bool

	// Marketplace install target picker (scope + agent directories).
	showInstall         bool
	installItem         scanner.MarketplaceItem
	installAudit        scanner.SkillAudit
	installAuditLoading bool
	installAuditErr     string
	installGlobal       bool
	installAgents       map[string]bool
	installSel          int

	// toast is the transient overlay (see toast.go): variant-tagged
	// feedback with a TTL. statusMsg/errorMsg stay the storage.
	toast    *toast
	toastSeq int

	// palette is the OpenCode-style command palette (see palette.go):
	// one filterable list over the command registry.
	showPalette      bool
	paletteQuery     string
	paletteSel       int
	paletteInput     textinput.Model
	paletteInputInit bool

	width  int
	height int
}

type scanDoneMsg struct{ sc *scanner.Scanner }
type scanErrMsg struct{ err error }
type healthDoneMsg struct {
	tool       string
	name       string
	scope      string
	sourcePath string
	health     string
	msg        string
	tools      int
	names      []string
	res        scanner.ProbeResult
}
type healthAllDoneMsg struct {
	servers []config.MCPServer
	results []scanner.ProbeResult
}
type marketDoneMsg struct {
	query string
	items []scanner.MarketplaceItem
	err   error
}
type editorDoneMsg struct{ err error }
type installAuditMsg struct {
	source string
	skill  string
	audit  scanner.SkillAudit
	err    error
}
type installDoneMsg struct {
	err     error
	label   string
	snapDir string
	desc    string
}

// workPending reports whether background work is in flight. The spinner
// tick loop only continues while this is true, so a quiescent TUI stops
// waking up to re-render.
func (m Model) workPending() bool {
	return m.loading || m.refreshing || m.marketLoading || m.catalogLoading || m.healthPending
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
	if m.paletteInputInit {
		m.paletteInput.SetStyles(searchFieldStyles())
	}
	if m.catalogInputInit {
		m.catalogInput.SetStyles(searchFieldStyles())
	}
	if m.profileInputInit {
		m.profileInput.SetStyles(searchFieldStyles())
	}
	if m.toolFilterInit {
		m.toolFilterAllow.SetStyles(searchFieldStyles())
		m.toolFilterDeny.SetStyles(searchFieldStyles())
	}
	if m.serverImportInit {
		m.serverImportInput.SetStyles(searchFieldStyles())
	}
	for i := range m.profileEditFields {
		m.profileEditFields[i].SetStyles(searchFieldStyles())
	}
	for i := range m.serverFields {
		m.serverFields[i].SetStyles(searchFieldStyles())
	}
	m.helpM.Styles = footerHelpStyles()
	m.spin.Style = styles.StatusHint
}

func New() Model {
	return newModel(config.UserHome(), false)
}

// NewDemo starts the TUI against a disposable fixture home.
func NewDemo(home string) Model {
	m := newModel(home, true)
	m.statusMsg = "Demo mode · sample configs in a temporary home · q quits"
	return m
}

func newModel(home string, demo bool) Model {
	st, settingsErr := settings.Load(home)
	st = settings.Normalize(st)
	styles.Init()
	if st.Theme != "" && strings.TrimSpace(os.Getenv("TOOLKITBOX_THEME")) == "" {
		styles.SetTheme(st.Theme)
	}
	if envMode := strings.TrimSpace(os.Getenv("TOOLKITBOX_APPEARANCE")); envMode != "" {
		st.Mode = settings.NormalizeMode(envMode)
	}
	terminalDark := styles.IsDark()
	switch st.Mode {
	case "dark":
		styles.SetDark(true)
	case "light":
		styles.SetDark(false)
	}
	spin := spinner.New(
		spinner.WithSpinner(spinner.Line),
		spinner.WithStyle(styles.StatusHint),
	)
	input := textinput.New()
	input.Prompt = "/ "
	input.Placeholder = "filter…"
	input.SetStyles(searchFieldStyles())
	palette := textinput.New()
	palette.Prompt = ": "
	palette.Placeholder = "command…"
	palette.SetStyles(searchFieldStyles())
	hm := help.New()
	hm.ShortSeparator = " · "
	hm.Styles = footerHelpStyles()
	pc, _ := scanner.LoadProbeConsent(home)
	if pc == nil {
		pc = &scanner.ProbeConsent{Version: 1, Servers: map[string]string{}}
	}
	m := Model{
		sc:               scanner.NewWithHome(home),
		probeConsent:     pc,
		demo:             demo,
		loading:          true,
		width:            80,
		height:           24,
		spin:             spin,
		searchInput:      input,
		paletteInput:     palette,
		paletteInputInit: true,
		helpM:            hm,
		inspectVP:        viewport.New(),
		helpVP:           viewport.New(),
		marks:            map[string]bool{},
		pinBG:            st.Mode != "auto" || !st.FollowBackground(),
		prefs:            st,
		terminalDark:     terminalDark,
		probeWorkers:     st.ProbeWorkers,
		auditMemo:        &auditMemo{},
	}
	m.loadBaselineRegressions()
	if settingsErr != nil {
		m.statusMsg = "config.json invalid: " + settingsErr.Error() + " (using defaults)"
	}
	return m
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.initialScanCmd(), spinCmd(), tea.RequestBackgroundColor)
}

func (m Model) initialScanCmd() tea.Cmd {
	sc := m.sc
	return func() tea.Msg {
		if err := sc.ScanAll(); err != nil {
			return scanErrMsg{err}
		}
		return scanDoneMsg{sc}
	}
}

// rescanCmd refreshes the existing scanner in place. Reusing the Scanner
// preserves undo history and remembered health results across r, editor
// exit, and canonical sync.
func (m Model) rescanCmd() tea.Cmd {
	sc := m.sc
	return func() tea.Msg {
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
		// A pinned appearance (Settings Dark/Light or legacy
		// TOOLKITBOX_FOLLOW_BG=0) keeps the palette the user chose.
		m.terminalDark = msg.IsDark()
		if m.prefs.Mode == "auto" && os.Getenv("TOOLKITBOX_FOLLOW_BG") != "0" && !m.pinBG {
			styles.SetDark(m.terminalDark)
			m.refreshComponentStyles()
		}
		return m, nil
	case MsgNavigate:
		if msg.Route.Kind == routeMissing {
			m.errorMsg = "Unknown route: " + msg.Route.Missing
			return m, nil
		}
		m.navigate(msg.Route.Tab)
		return m, nil
	case toastShowMsg, toastExpireMsg:
		m.applyToastMsg(msg)
		return m, nil
	case scanDoneMsg:
		m.sc = msg.sc
		m.loading = false
		m.refreshing = false
		m.loadBaselineRegressions()
		m.clampSelections()
		if !m.welcomeChecked {
			m.welcomeChecked = true
			installed := 0
			for _, t := range m.sc.Tools() {
				if t.Installed {
					installed++
				}
			}
			if installed == 0 && !m.demo {
				m.showWelcome = true
			}
		}
		return m, nil

	case scanErrMsg:
		m.loading = false
		m.refreshing = false
		m.errorMsg = "Scan failed: " + msg.err.Error()
		return m, m.showToast("", m.errorMsg, toastErr, 0)

	case serverEditTestMsg:
		m.serverTestPending = false
		if msg.res.Status == "ok" {
			m.serverTestResult = fmt.Sprintf("ok · %s", msg.res.Message)
		} else {
			m.serverTestResult = msg.res.Status + ": " + msg.res.Message
		}
		return m, nil

	case healthDoneMsg:
		srv := config.MCPServer{Tool: msg.tool,
			Name:       msg.name,
			Scope:      msg.scope,
			SourcePath: msg.sourcePath,
		}
		res := msg.res
		res.Status, res.Message, res.Tools, res.ToolNames = msg.health, msg.msg, msg.tools, msg.names
		m.sc.SetProbeResult(srv, res)
		m.recordHealthBaseline([]config.MCPServer{srv}, []scanner.ProbeResult{res})
		m.healthPending = false
		m.healthTarget = ""
		switch msg.health {
		case "ok":
			m.statusMsg = "✓ " + msg.name + " healthy: " + msg.msg
			return m, m.showToast("", m.statusMsg, toastOk, 0)
		case "fail":
			m.errorMsg = "✘ " + msg.name + " unhealthy: " + msg.msg
			return m, m.showToast("", m.errorMsg, toastErr, 0)
		default:
			m.statusMsg = msg.name + " health unknown: " + msg.msg
			return m, m.showToast("", m.statusMsg, toastInfo, 0)
		}

	case aiExplainDoneMsg:
		m.aiLoading = false
		if msg.err != "" {
			m.aiErr = msg.err
			m.aiLines = nil
		} else {
			m.aiErr = ""
			m.aiLines = strings.Split(msg.answer, "\n")
		}
		m.aiScroll = 0
		m.clampAIScroll()
		return m, nil

	case remoteSkillFetchedMsg:
		if msg.server != m.remoteSkillServer.Name || msg.skill != m.remoteSkillName {
			return m, nil
		}
		m.remoteSkillLoading = false
		if msg.err != nil {
			m.remoteSkillFetchErr = msg.err.Error()
			m.remoteSkillTrust = nil
			m.remoteSkillContent = ""
			m.remoteSkillURI = ""
			return m, nil
		}
		m.remoteSkillFetchErr = ""
		m.remoteSkillContent = msg.content
		m.remoteSkillURI = msg.uri
		trust := msg.trust
		m.remoteSkillTrust = &trust
		return m, nil

	case remoteSkillDoneMsg:
		if msg.err != nil {
			m.errorMsg = "Remote skill import failed: " + msg.err.Error()
			return m, m.showToast("", m.errorMsg, toastErr, 0)
		}
		m.statusMsg = "Imported remote skill " + msg.skill + " from " + msg.server + " into " + displayPath(m.sc.Home(), msg.path) + " · review before syncing"
		return m, tea.Batch(m.rescanCmd(), m.showToast("", m.statusMsg, toastOk, 0))

	case healthAllDoneMsg:
		m.healthPending = false
		m.healthTarget = ""
		okN, failN, authN := 0, 0, 0
		for i, srv := range msg.servers {
			if i >= len(msg.results) {
				break
			}
			res := msg.results[i]
			m.sc.SetProbeResult(srv, res)
			switch res.Status {
			case "ok":
				okN++
			case "auth":
				authN++
			case "fail":
				failN++
			}
		}
		regN := m.recordHealthBaseline(msg.servers, msg.results)
		m.statusMsg = fmt.Sprintf("Health checked %d: %d ok · %d failed · %d auth", len(msg.servers), okN, failN, authN)
		if regN > 0 {
			m.statusMsg += fmt.Sprintf(" · %d regression%s", regN, plural(regN))
		}
		variant := toastOk
		if failN > 0 {
			variant = toastErr
		} else if authN > 0 && okN == 0 {
			variant = toastInfo
		}
		return m, m.showToast("", m.statusMsg, variant, 0)

	case catalogDoneMsg:
		m.catalogLoading = false
		if msg.source != m.catalogSource || msg.query != m.catalogSearched {
			return m, nil
		}
		if msg.err != "" {
			m.catalogResults = []scanner.CatalogResult{{
				Source: scanner.CatalogSource{ID: m.catalogSource, Title: catalogSourceLabel(m.catalogSource)},
				Error:  msg.err,
			}}
			m.catalogItems = nil
			m.catalogSel = 0
			return m, nil
		}
		m.catalogResults = msg.results
		m.catalogItems = flattenCatalogItems(msg.results)
		m.catalogSel = 0
		m.refreshCatalogRecent()
		return m, nil

	case urlOpenDoneMsg:
		if msg.err != nil {
			m.errorMsg = "open browser: " + msg.err.Error()
			return m, m.showToast("", m.errorMsg, toastErr, 0)
		}
		m.statusMsg = "Opened in browser"
		return m, nil

	case marketDoneMsg:
		m.marketLoading = false
		m.marketQuery = msg.query
		m.marketSel = 0
		m.statusMsg = ""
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
			return m, m.showToast("", m.errorMsg, toastErr, 0)
		} else {
			m.statusMsg = "Editor closed · rescanning…"
			m.refreshing = true
			return m, tea.Batch(m.rescanCmd(), spinCmd())
		}

	case installAuditMsg:
		if m.showInstall && m.installItem.Source == msg.source && (m.installItem.SkillID == msg.skill || m.installItem.Name == msg.skill) {
			m.installAuditLoading = false
			if msg.err != nil {
				m.installAuditErr = msg.err.Error()
			} else {
				m.installAudit = msg.audit
				m.installAuditErr = ""
			}
		}
		return m, nil

	case installDoneMsg:
		if msg.snapDir != "" {
			if msg.err != nil {
				_ = m.sc.AbortSkillSnapshot(msg.snapDir)
				m.errorMsg = "Skill operation failed and was rolled back: " + msg.err.Error()
				return m, tea.Batch(m.rescanCmd(), m.showToast("", m.errorMsg, toastErr, 0))
			}
			m.sc.CommitSkillSnapshot(msg.snapDir, msg.desc)
		}
		if msg.err != nil {
			m.errorMsg = "Skill operation failed: " + msg.err.Error()
			return m, m.showToast("", m.errorMsg, toastErr, 0)
		}
		label := msg.label
		if label == "" {
			label = "Skill installed"
		}
		m.statusMsg = label + " · rescanning…"
		m.refreshing = true
		return m, tea.Batch(m.rescanCmd(), spinCmd())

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
		if m.showDetail {
			m.reflowInspect()
		}
		if m.showHelp {
			m.syncHelpViewport()
		}
		return m, nil

	// v2 splits mouse into per-type messages: wheel scrolls, click
	// selects. Overlays/dialogs own the screen: clicks are ignored
	// there, but the wheel scrolls the inspect viewport.
	case tea.MouseWheelMsg:
		if m.showDetail {
			m.syncInspectViewport()
			var cmd tea.Cmd
			m.inspectVP, cmd = m.inspectVP.Update(msg)
			return m, cmd
		}
		if m.showHelp {
			m.syncHelpViewport()
			var cmd tea.Cmd
			m.helpVP, cmd = m.helpVP.Update(msg)
			return m, cmd
		}
		if m.showAI {
			switch msg.Button {
			case tea.MouseWheelUp:
				if m.aiScroll > 0 {
					m.aiScroll--
				}
			case tea.MouseWheelDown:
				m.aiScroll++
			}
			m.clampAIScroll()
			return m, nil
		}
		if m.showMarket {
			switch msg.Button {
			case tea.MouseWheelUp:
				if len(m.marketItems) > 0 {
					m.marketSel = (m.marketSel - 1 + len(m.marketItems)) % len(m.marketItems)
				}
			case tea.MouseWheelDown:
				if len(m.marketItems) > 0 {
					m.marketSel = (m.marketSel + 1) % len(m.marketItems)
				}
			}
			return m, nil
		}
		if m.showRemoteSkills {
			list := m.remoteSkillList()
			switch msg.Button {
			case tea.MouseWheelUp:
				if len(list) > 0 {
					m.remoteSkillSel = (m.remoteSkillSel - 1 + len(list)) % len(list)
				}
			case tea.MouseWheelDown:
				if len(list) > 0 {
					m.remoteSkillSel = (m.remoteSkillSel + 1) % len(list)
				}
			}
			return m, nil
		}
		if m.showPlugins {
			plugins := m.sc.Snapshot().Plugins
			switch msg.Button {
			case tea.MouseWheelUp:
				if len(plugins) > 0 {
					m.pluginSel = (m.pluginSel - 1 + len(plugins)) % len(plugins)
				}
			case tea.MouseWheelDown:
				if len(plugins) > 0 {
					m.pluginSel = (m.pluginSel + 1) % len(plugins)
				}
			}
			return m, nil
		}
		if m.showCatalog {
			switch msg.Button {
			case tea.MouseWheelUp:
				m.catalogSel--
				m.clampCatalogSel()
			case tea.MouseWheelDown:
				m.catalogSel++
				m.clampCatalogSel()
			}
			return m, nil
		}
		if m.showLog {
			switch msg.Button {
			case tea.MouseWheelUp:
				if m.logScroll > 0 {
					m.logScroll--
				}
			case tea.MouseWheelDown:
				m.logScroll++
			}
			m.clampLogScroll()
			return m, nil
		}
		if m.loading || m.overlayOpen() {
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
		if m.loading || m.overlayOpen() {
			return m, nil
		}
		if msg.Button == tea.MouseLeft {
			// Sidebar nav: left 22 cols switch sections. Panel rows start
			// with a blank breathing row, then the title, then another gap.
			if m.sidebarMode() && msg.X < 22 {
				if row := msg.Y - m.chromeHeight(); row >= 3 && row <= 8 {
					m.navigate(Tab(row - 3))
					return m, nil
				}
				return m, nil
			}
			// Detail pane clicks select nothing.
			if m.sidePane() {
				if m.sidebarMode() {
					// nav(22)+sep(3)+list computed in renderSidebarPanel;
					// recompute the list/detail boundary the same way.
					detailW := m.width * 36 / 100
					if detailW < 32 {
						detailW = 32
					}
					if detailW > 52 {
						detailW = 52
					}
					listW := m.width - 22 - 3
					if detailW > 0 {
						listW -= detailW + 3
					}
					if detailW > 0 && msg.X >= 22+3+listW {
						m.openInspect()
						m.openOverlay(overlayDetail)
						return m, nil
					}
				} else if msg.X >= m.width*62/100 {
					m.openInspect()
					m.openOverlay(overlayDetail)
					return m, nil
				}
			}
			// Absolute Y → row index: top chrome (header+nav+filter
			// +rule) plus the section title line = chromeHeight().
			// The table header consumes one more row.
			// panel starts at chromeHeight: breathing row, title, gap,
			// table header, then the first data row.
			clickRow := msg.Y - m.chromeHeight() - 4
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
		r := scanner.ProbeServerDetailed(srv)
		return healthDoneMsg{
			tool: srv.Tool, name: srv.Name, scope: srv.Scope, sourcePath: srv.SourcePath,
			health: r.Status, msg: r.Message, tools: r.Tools, names: r.ToolNames, res: r,
		}
	}
}

func healthAllCmd(servers []config.MCPServer, workers int) tea.Cmd {
	return func() tea.Msg {
		results := scanner.ProbeServersConcurrent(servers, workers)
		return healthAllDoneMsg{servers: servers, results: results}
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
	case TabAudit:
		m.statusMsg = "Audit is read-only · ctrl+h probes all · S previews sync · enter opens target"
	}
}

func (m *Model) buildToggleAll() {
	refs := m.filteredMCPRefs()
	if marks := m.markedRefs(); len(marks) > 0 {
		refs = marks
	}
	if len(refs) == 0 {
		m.statusMsg = "No MCP servers listed (x to mark, a applies)"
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
	scope := "listed MCP servers"
	if m.markCount() > 0 {
		scope = fmt.Sprintf("%d marked MCP servers", len(refs))
	}
	m.pending = pendingAction{
		kind:   confirmToolWide,
		tool:   "__all__",
		enable: anyDisabled,
		label:  verb + " " + scope + "?",
	}
}

// openConfirm builds the huh confirmation dialog for the pending
// action and inits it (activating the first group so keys work).
// The y/n/esc handling comes from huh's Confirm field; the result
// lands in confirmYes via a heap-bound accessor (the form outlives
// individual Model copies, so &m.field would dangle).
func (m *Model) openConfirm() tea.Cmd {
	m.confirmYes = new(bool)
	desc := m.pending.desc
	if desc == "" {
		desc = "y yes · n no · esc cancel"
	}
	formW := m.width - 8
	if formW < 36 {
		formW = 36
	}
	if formW > 96 {
		formW = 96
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
	).WithWidth(formW)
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
		if err := m.sc.ApplyServerToggle(server, act.enable); err != nil {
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
			return m, m.rescanCmd()
		}

	case confirmRedo:
		desc, err := m.sc.RedoLast()
		if err != nil {
			m.errorMsg = "Redo failed: " + err.Error()
		} else {
			m.statusMsg = "Redid: " + desc
			m.refreshing = true
			return m, m.rescanCmd()
		}

	case confirmProfileDelete:
		if err := m.sc.DeleteProfile(act.profileName); err != nil {
			m.errorMsg = "Delete profile failed: " + err.Error()
		} else {
			m.statusMsg = "Deleted profile " + act.profileName
		}

	case confirmServerDelete:
		if err := m.sc.DeleteCanonicalServer(act.serverName); err != nil {
			m.errorMsg = "Remove server failed: " + err.Error()
		} else {
			m.statusMsg = "Removed " + act.serverName + " from canonical.json (client configs unchanged)"
		}

	case confirmSecretFix:
		if err := m.sc.ReplaceCanonicalSecret(act.serverName, act.secretSource, act.secretKey, act.envVar); err != nil {
			m.errorMsg = "Replace secret failed: " + err.Error()
		} else {
			m.statusMsg = fmt.Sprintf("Replaced literal %s in canonical %s with ${%s} · export %s, then S syncs", act.secretKey, act.serverName, act.envVar, act.envVar)
		}

	case confirmClientSecretFix:
		if err := m.sc.ReplaceClientSecret(act.secretServer, act.secretSource, act.secretKey, act.envVar); err != nil {
			m.errorMsg = "Replace secret failed: " + err.Error()
		} else {
			m.statusMsg = fmt.Sprintf("Replaced literal %s in %s/%s with ${%s} · export %s in your shell", act.secretKey, act.secretServer.Tool, act.secretServer.Name, act.envVar, act.envVar)
		}

	case confirmProjectInit:
		path, count, err := m.sc.InitProjectCanonical()
		if err != nil {
			m.errorMsg = "Project canonical init failed: " + err.Error()
		} else {
			m.statusMsg = fmt.Sprintf("Created project canonical (%d server%s) at %s · S previews project sync", count, plural(count), displayPath(m.sc.Home(), path))
		}

	case confirmSkillRemove:
		if len(act.installAgents) == 0 || act.marketSkill == "" {
			m.errorMsg = "Missing skill removal target"
			return m, nil
		}
		args := skillRemoveArgs(act.marketSkill, act.installGlobal, act.installAgents[0])
		c := exec.Command("npx", args...)
		m.statusMsg = "Removing skill " + act.marketSkill + "…"
		return m, m.skillExecCmd(c, "Skill removed", "Remove skill "+act.marketSkill+" via skills CLI")

	case confirmSkillsUpdate:
		c := exec.Command("npx", "skills", "update", "-y")
		m.statusMsg = "Updating installed skills…"
		return m, m.skillExecCmd(c, "Skills updated", "Update installed skills via skills CLI")

	case confirmHealth:
		server := m.sc.MCPServers()[act.mcp.idx]
		if m.probeConsent == nil {
			m.probeConsent = &scanner.ProbeConsent{Version: 1, Servers: map[string]string{}}
		}
		m.probeConsent.Approve(server)
		if err := scanner.SaveProbeConsent(m.sc.Home(), m.probeConsent); err != nil {
			m.errorMsg = "probe consent save failed: " + err.Error()
		}
		m.healthPending = true
		m.healthTarget = server.Name + " (" + server.Tool + ")"
		m.statusMsg = "Checking " + m.healthTarget + "…"
		return m, tea.Batch(healthCheckCmd(server), spinCmd())

	case confirmHealthAll:
		if len(act.healthServers) == 0 {
			m.statusMsg = "No MCP servers to check"
			return m, nil
		}
		if m.probeConsent == nil {
			m.probeConsent = &scanner.ProbeConsent{Version: 1, Servers: map[string]string{}}
		}
		for _, srv := range act.healthServers {
			m.probeConsent.Approve(srv)
		}
		if err := scanner.SaveProbeConsent(m.sc.Home(), m.probeConsent); err != nil {
			m.errorMsg = "probe consent save failed: " + err.Error()
		}
		m.healthPending = true
		m.healthTarget = fmt.Sprintf("%d servers", len(act.healthServers))
		workers := m.probeWorkers
		if workers <= 0 {
			workers = 4
		}
		m.statusMsg = fmt.Sprintf("Checking %d MCP servers (%d workers)…", len(act.healthServers), workers)
		return m, tea.Batch(healthAllCmd(act.healthServers, workers), spinCmd())

	case confirmInstallMarket:
		args := marketInstallArgs(act.marketSource, act.marketSkill, act.installGlobal, act.installAgents)
		c := exec.Command("npx", args...)
		scope := "project"
		if act.installGlobal {
			scope = "global"
		}
		m.statusMsg = "Installing " + act.marketSkill + " (" + scope + ") from " + act.marketSource + "…"
		return m, m.skillExecCmd(c, "Skill installed", "Install skill "+act.marketSkill+" via skills CLI")
	}
	return m, nil
}

// skillExecCmd snapshots skill directories before an external skills CLI
// run so it can be rolled back on failure and undone from history.
func (m *Model) skillExecCmd(c *exec.Cmd, label, desc string) tea.Cmd {
	snapDir, err := m.sc.BeginSkillSnapshot()
	if err != nil {
		m.errorMsg = "Cannot snapshot skills before operation: " + err.Error()
		return nil
	}
	return tea.ExecProcess(c, func(err error) tea.Msg {
		return installDoneMsg{err: err, label: label, snapDir: snapDir, desc: desc}
	})
}

func (m *Model) toggleAllListed(enable bool) (int, error) {
	refs := m.filteredMCPRefs()
	if marks := m.markedRefs(); len(marks) > 0 {
		refs = marks
	}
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
