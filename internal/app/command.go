package app

// Command registry: OpenCode-style named commands with layered key
// dispatch.
//
// OpenCode's TUI registers every action once as a named command and
// routes keys to commands through priority-ordered layers (global,
// focus/mode-scoped, sequences). The same registry feeds the command
// palette, slash commands, and the keybinding display, so help can
// never drift from behavior.
//
// This file ports that shape to BubbleTea: each command has a stable
// name, help metadata, and tab scope; key bindings map raw key strings
// to command names per input layer (search / overlay / base). handleKey
// resolves the layer, looks up the command, and runs it — the giant
// type-switch is gone, and `?` help plus the footer render from the
// same table that dispatches.

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

// command is a named action: stable name, help metadata, tab scope,
// and the effect. Run mutates the model and optionally returns a Cmd.
type command struct {
	name   string // e.g. "tab.mcps", "toggle", "health"
	title  string // palette/help title
	desc   string // help description
	tabs   []Tab  // nil = every tab
	hidden bool   // layer-internal helper: dispatchable, not listed
	run    func(m *Model) tea.Cmd
}

// keyBinding maps one raw key string (KeyPressMsg.String()) to a
// command inside a single layer.
type keyBinding struct {
	key string
	cmd string
}

var appCommands = map[string]command{}
var baseBindings []keyBinding
var searchBindings []keyBinding
var overlayBindings []keyBinding

func defCommand(c command, keys ...string) {
	appCommands[c.name] = c
	for _, k := range keys {
		baseBindings = append(baseBindings, keyBinding{key: k, cmd: c.name})
	}
}

func init() {
	// --- navigation (every tab) ---
	defCommand(command{name: "nav.up", title: "Move up", desc: "navigate list",
		run: func(m *Model) tea.Cmd { m.move(-1); return nil }}, "up", "k", "ctrl+p")
	defCommand(command{name: "nav.down", title: "Move down", desc: "navigate list",
		run: func(m *Model) tea.Cmd { m.move(1); return nil }}, "down", "j", "ctrl+n")
	defCommand(command{name: "nav.pageUp", title: "Page up", desc: "page up/down",
		run: func(m *Model) tea.Cmd { m.move(-m.visibleItems()); return nil }}, "pgup", "ctrl+b")
	defCommand(command{name: "nav.pageDown", title: "Page down", desc: "page up/down",
		run: func(m *Model) tea.Cmd { m.move(m.visibleItems()); return nil }}, "pgdown", "ctrl+f")
	defCommand(command{name: "nav.top", title: "Jump to top", desc: "jump to top / bottom",
		run: func(m *Model) tea.Cmd { m.setSelection(0); return nil }}, "g", "home")
	defCommand(command{name: "nav.bottom", title: "Jump to bottom", desc: "jump to top / bottom",
		run: func(m *Model) tea.Cmd { m.setSelection(maxInt(0, m.listLen()-1)); return nil }}, "G", "end")

	// --- tabs (single funnel: navigate resets cursor+scroll) ---
	switchTab := func(tab Tab) func(m *Model) tea.Cmd {
		return func(m *Model) tea.Cmd {
			m.navigate(tab)
			return nil
		}
	}
	defCommand(command{name: "tab.tools", title: "Tools tab", desc: "switch Tools / MCPs / Skills / Agents / Errors / Audit", run: switchTab(TabTools)}, "t", "1")
	defCommand(command{name: "tab.mcps", title: "MCPs tab", desc: "switch Tools / MCPs / Skills / Agents / Errors / Audit", run: switchTab(TabMCPs)}, "m", "2")
	defCommand(command{name: "tab.skills", title: "Skills tab", desc: "switch Tools / MCPs / Skills / Agents / Errors / Audit", run: switchTab(TabSkills)}, "s", "3")
	defCommand(command{name: "tab.agents", title: "Agents tab", desc: "switch Tools / MCPs / Skills / Agents / Errors / Audit", run: switchTab(TabAgents)}, "A", "4")
	defCommand(command{name: "tab.errors", title: "Errors tab", desc: "switch Tools / MCPs / Skills / Agents / Errors / Audit", run: switchTab(TabErrors)}, "E", "5")
	defCommand(command{name: "tab.audit", title: "Audit tab", desc: "switch Tools / MCPs / Skills / Agents / Errors / Audit", run: switchTab(TabAudit)}, "6")

	// --- actions ---
	defCommand(command{name: "quit", title: "Quit", desc: "quit",
		run: func(m *Model) tea.Cmd { return tea.Quit }}, "q")
	defCommand(command{name: "help", title: "Help", desc: "close help",
		run: func(m *Model) tea.Cmd { m.openHelp(); m.openOverlay(overlayHelp); return nil }}, "?")
	defCommand(command{name: "search", title: "Filter", desc: "start filtering",
		run: func(m *Model) tea.Cmd {
			m.searching = true
			m.searchQuery = ""
			m.searchInput.SetValue("")
			m.searchInput.Placeholder = "filter…"
			return m.searchInput.Focus()
		}}, "/")
	defCommand(command{name: "rescan", title: "Rescan", desc: "rescan configs",
		run: func(m *Model) tea.Cmd {
			m.refreshing = true
			return tea.Batch(m.rescanCmd(), spinCmd())
		}}, "r")
	defCommand(command{name: "toggle.enter", title: "Open / toggle (enter)", desc: "open tool MCPs / jump to finding (Tools, Audit); else toggle",
		run: func(m *Model) tea.Cmd {
			if m.openSelected() {
				return nil
			}
			m.requestToggle(false)
			return nil
		}}, "enter")
	defCommand(command{name: "toggle.space", title: "Toggle (space)", desc: "toggle (confirm with y)",
		run: func(m *Model) tea.Cmd { m.requestToggle(true); return nil }}, "space")
	defCommand(command{name: "toggle.all", title: "Toggle all listed", desc: "toggle all listed MCP servers (or marked)",
		tabs: []Tab{TabMCPs},
		run: func(m *Model) tea.Cmd {
			if m.activeTab == TabMCPs {
				m.buildToggleAll()
				if m.pending.kind != confirmNone {
					m.openOverlay(overlayConfirm)
				}
			}
			return nil
		}}, "a")
	defCommand(command{name: "mark", title: "Mark row", desc: "mark/unmark MCP row for bulk toggle",
		tabs: []Tab{TabMCPs},
		run:  func(m *Model) tea.Cmd { m.toggleMark(); return nil }}, "x")
	defCommand(command{name: "marks.clear", title: "Clear marks", desc: "clear all MCP marks",
		run: func(m *Model) tea.Cmd { m.clearMarks(); m.statusMsg = "Cleared marks"; return nil }}, "X")
	defCommand(command{name: "undo", title: "Undo", desc: "undo last change (restores backup)",
		run: func(m *Model) tea.Cmd {
			if desc, ok := m.sc.HistoryTopDesc(); ok {
				m.pending = pendingAction{
					kind:     confirmUndo,
					label:    "Undo: " + desc + "?",
					undoDesc: desc,
					desc:     "restores backup from ~/.toolkitbox/backups/ · y yes · n no · esc cancel",
				}
				m.openOverlay(overlayConfirm)
			} else {
				m.statusMsg = "Nothing to undo yet"
			}
			return nil
		}}, "u")
	defCommand(command{name: "redo", title: "Redo", desc: "redo last undone change (restores backup)", run: func(m *Model) tea.Cmd {
		if desc, ok := m.sc.RedoTopDesc(); ok {
			m.pending = pendingAction{
				kind:  confirmRedo,
				label: "Redo: " + desc + "?",
				desc:  "re-applies the undone write from backup · y yes · n no · esc cancel",
			}
			m.openOverlay(overlayConfirm)
		} else {
			m.statusMsg = "Nothing to redo yet"
		}
		return nil
	}}, "ctrl+r")
	defCommand(command{name: "health", title: "Health check", desc: "health check selected server (confirm; runs its command)",
		tabs: []Tab{TabMCPs},
		run:  func(m *Model) tea.Cmd { m.requestHealth(); return nil }}, "H")
	defCommand(command{name: "health.all", title: "Health check all", desc: "probe listed/marked MCP servers concurrently (confirm; runs commands)",
		tabs: []Tab{TabMCPs, TabAudit},
		run:  func(m *Model) tea.Cmd { m.requestHealthAll(); return nil }}, "ctrl+h")
	defCommand(command{name: "profiles", title: "Profiles", desc: "tool-budget profiles in canonical.json", run: func(m *Model) tea.Cmd {
		m.openProfiles()
		return nil
	}}, "P")
	defCommand(command{name: "log", title: "Command log", desc: "view action log (apply/undo/redo)", run: func(m *Model) tea.Cmd {
		m.openLog()
		return nil
	}}, "l")
	defCommand(command{name: "tool.filter", title: "Tool filter", desc: "per-server allow/deny tool names (MCPs tab)", tabs: []Tab{TabMCPs}, run: func(m *Model) tea.Cmd {
		m.openToolFilter()
		return nil
	}}, "f")
	defCommand(command{name: "sync.dry", title: "Canonical sync dry-run", desc: "canonical sync dry-run / apply",
		run: func(m *Model) tea.Cmd { m.syncDryRun(); return nil }}, "S")
	defCommand(command{name: "sync.apply", title: "Canonical sync apply", desc: "canonical sync dry-run / apply",
		run: func(m *Model) tea.Cmd {
			if !m.showSync {
				m.syncDryRun()
				return nil
			}
			return m.syncApply()
		}}, "ctrl+s")
	defCommand(command{name: "inspect", title: "Inspect", desc: "inspect selected item (full details)",
		run: func(m *Model) tea.Cmd {
			if m.listLen() > 0 {
				m.openInspect()
				m.openOverlay(overlayDetail)
			}
			return nil
		}}, "i")
	defCommand(command{name: "catalog.search", title: "Catalog search", desc: "search MCP Registry, Docker, GitHub, skills.sh, recent queries, and external links", run: func(m *Model) tea.Cmd {
		return m.openCatalog()
	}}, "K")
	defCommand(command{name: "catalog.links", title: "External directories", desc: "browse Agensi, Glama, mcp.so, PulseMCP, MCP Market, ClawHub, Docker, GitHub links", run: func(m *Model) tea.Cmd {
		cmd := m.openCatalog()
		m.setCatalogSource("links")
		m.catalogInput.Blur()
		return cmd
	}})
	defCommand(command{name: "market", title: "Marketplace", desc: "search skills.sh marketplace",
		run: func(m *Model) tea.Cmd {
			m.activeTab = TabSkills
			m.marketMode = true
			m.searching = true
			m.searchQuery = ""
			m.searchInput.SetValue("")
			m.searchInput.Placeholder = "skills.sh query…"
			m.statusMsg = "Marketplace: type query, Enter searches skills.sh, esc cancels"
			return m.searchInput.Focus()
		}}, "B")
	defCommand(command{name: "server.new", title: "Add server", desc: "add a server definition to canonical.json (MCPs tab)", tabs: []Tab{TabMCPs}, run: func(m *Model) tea.Cmd {
		m.openNewServer()
		return nil
	}}, "n")
	defCommand(command{name: "edit", title: "Edit error / server", desc: "edit error path (Errors) or canonical server (MCPs)", tabs: []Tab{TabErrors, TabMCPs},
		run: func(m *Model) tea.Cmd { return m.requestEdit() }}, "e")
	defCommand(command{name: "server.delete", title: "Remove server", desc: "remove selected server from canonical.json (MCPs tab)", tabs: []Tab{TabMCPs}, run: func(m *Model) tea.Cmd {
		m.requestServerDelete()
		return nil
	}}, "d")
	defCommand(command{name: "canonical.adopt", title: "Adopt as canonical", desc: "copy selected server definition into canonical.json (MCPs tab)", tabs: []Tab{TabMCPs}, run: func(m *Model) tea.Cmd {
		m.requestAdoptCanonical()
		return nil
	}}, "c")
	defCommand(command{name: "secret.fix", title: "Replace secret literal", desc: "replace env/header secret in canonical.json with ${VAR} (Audit tab)", tabs: []Tab{TabAudit}, run: func(m *Model) tea.Cmd {
		m.requestSecretFix()
		return nil
	}}, "v")
	defCommand(command{name: "server.import", title: "Import server JSON", desc: "paste mcpServers JSON into the server editor (MCPs tab)", tabs: []Tab{TabMCPs}, run: func(m *Model) tea.Cmd {
		m.openServerImport()
		return nil
	}}, "I")
	defCommand(command{name: "server.presets", title: "Server presets", desc: "pinned MCP presets that open the prefilled editor (MCPs tab)", tabs: []Tab{TabMCPs}, run: func(m *Model) tea.Cmd {
		m.openPresets()
		return nil
	}}, "N")
	defCommand(command{name: "project.init", title: "Init project canonical", desc: "create <repo>/.toolkitbox/canonical.json from project-scope servers", run: func(m *Model) tea.Cmd {
		m.requestProjectInit()
		return nil
	}}, "C")
	defCommand(command{name: "canonical.validate", title: "Validate canonical", desc: "check canonical.json and profiles for problems", run: func(m *Model) tea.Cmd {
		m.validateCanonicalNow()
		return nil
	}})
	defCommand(command{name: "skill.remove", title: "Remove skill", desc: "remove selected skill via npx skills remove (Skills tab)", tabs: []Tab{TabSkills}, run: func(m *Model) tea.Cmd {
		m.requestSkillRemove()
		return nil
	}}, "R")
	defCommand(command{name: "skills.update", title: "Update skills", desc: "update installed skills via npx skills update (Skills tab)", tabs: []Tab{TabSkills}, run: func(m *Model) tea.Cmd {
		m.requestSkillsUpdate()
		return nil
	}}, "U")
	defCommand(command{name: "ai.explain", title: "Explain audit with AI", desc: "optional: send redacted audit findings to configured provider (Ollama/OpenAI-compatible)", run: func(m *Model) tea.Cmd {
		return m.openAIExplain()
	}}, "!")
	defCommand(command{name: "settings.open", title: "Settings", desc: "theme, appearance (auto/dark/light), probe workers, backup retention", run: func(m *Model) tea.Cmd {
		m.openSettings()
		return nil
	}}, ",")
	defCommand(command{name: "palette", title: "Command palette", desc: "command palette (all actions)",
		run: func(m *Model) tea.Cmd { return m.openPalette() }}, ":", "ctrl+k")
	defCommand(command{name: "clear", title: "Clear messages", desc: "clear active filter, else dismiss status/error",
		run: func(m *Model) tea.Cmd {
			if m.searchQuery != "" {
				m.searchQuery = ""
				m.searchInput.SetValue("")
				m.marketMode = false
				m.clampSelections()
				m.statusMsg = "Filter cleared"
				return nil
			}
			m.errorMsg = ""
			m.statusMsg = ""
			m.clearToast()
			return nil
		}}, "esc", "escape")

	// --- search layer ---
	searchBindings = []keyBinding{
		{key: "esc", cmd: "search.cancel"},
		{key: "escape", cmd: "search.cancel"},
		{key: "enter", cmd: "search.submit"},
	}
	appCommands["search.cancel"] = command{name: "search.cancel", hidden: true, title: "Cancel search", desc: "filter live · backspace deletes · esc clears",
		run: func(m *Model) tea.Cmd {
			m.searching = false
			m.searchQuery = ""
			m.searchInput.SetValue("")
			m.searchInput.Blur()
			m.marketMode = false
			m.clampSelections()
			return nil
		}}
	appCommands["search.submit"] = command{name: "search.submit", hidden: true, title: "Submit search", desc: "filter live · backspace deletes · esc clears",
		run: func(m *Model) tea.Cmd {
			if m.marketMode {
				q := strings.TrimSpace(m.searchQuery)
				if q == "" {
					q = "popular"
				}
				m.marketMode = false
				m.searching = false
				m.searchQuery = ""
				m.searchInput.SetValue("")
				m.searchInput.Blur()
				m.marketLoading = true
				m.showMarket = false
				m.statusMsg = "Searching skills.sh for \"" + q + "\"…"
				return searchMarketplaceCmd(q)
			}
			return nil
		}}

	// --- overlay layer: esc closes the top overlay (any other key
	// falls through to the overlay's own handler: dismiss, or the
	// huh form for confirmations).
	overlayBindings = []keyBinding{
		{key: "esc", cmd: "overlay.close"},
		{key: "escape", cmd: "overlay.close"},
	}
	appCommands["overlay.close"] = command{name: "overlay.close", hidden: true, title: "Close overlay", desc: "? / esc closes",
		run: func(m *Model) tea.Cmd { m.closeTopOverlay(); return nil }}
}

// lookupKey resolves a raw key to its command in the given layer.
func lookupKey(bindings []keyBinding, key string) *command {
	for _, b := range bindings {
		if b.key == key {
			if c, ok := appCommands[b.cmd]; ok {
				return &c
			}
		}
	}
	return nil
}

// commandsForTab lists base-layer commands visible on a tab: globals
// plus tab-scoped ones. Powers help and (later) a command palette.
func commandsForTab(tab Tab) []command {
	out := make([]command, 0, len(appCommands))
	for _, c := range appCommands {
		if c.hidden {
			continue // layer-internal helper, not a user command
		}
		if len(c.tabs) == 0 {
			out = append(out, c) // global: visible everywhere
			continue
		}
		for _, t := range c.tabs {
			if t == tab {
				out = append(out, c)
				break
			}
		}
	}
	return out
}

// handleKey routes a key press through the layer stack: L1 globals
// (ctrl+c always quits), then the owning layer's registry, then the
// L2 component fallback (search field, huh form, any-key dismiss).
func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	// L1: global exit key, before any layer.
	if key == "ctrl+c" {
		return m, tea.Quit
	}

	if m.searching {
		if c := lookupKey(searchBindings, key); c != nil {
			return m, c.run(&m)
		}
		// L2: the text field owns all other keys: real cursor
		// movement, unicode, paste, in-place scrolling.
		var cmd tea.Cmd
		m.searchInput, cmd = m.searchInput.Update(msg)
		m.searchQuery = m.searchInput.Value()
		m.clampSelections()
		return m, cmd
	}

	// Palette owns its input while open (filter + navigate + run).
	if m.showPalette {
		return m.paletteKey(msg)
	}

	if m.overlayOpen() {
		// Sync preview advertises ctrl+s apply and d full diff: handle
		// before the generic any-key-dismisses fallback swallows them.
		if m.showSync && key == "ctrl+s" {
			return m, m.syncApply()
		}
		if m.showSync && key == "d" {
			m.syncFull = !m.syncFull
			return m, nil
		}
		// Profile name entry owns esc to cancel creation, not close all.
		if m.showProfiles && m.profileCreating && (key == "esc" || key == "escape") {
			m.profileCreating = false
			m.profileInput.Blur()
			return m, nil
		}
		if m.showProfiles && m.profileEditing && (key == "esc" || key == "escape") {
			m.cancelProfileEdit()
			return m, nil
		}
		if c := lookupKey(overlayBindings, key); c != nil {
			return m, c.run(&m)
		}
		return m.overlayFallback(msg)
	}

	if c := lookupKey(baseBindings, key); c != nil {
		return m, c.run(&m)
	}
	return m, nil
}

// requestToggle builds the pending toggle for enter/space. Space
// reports when there is nothing to toggle; enter stays silent.
func (m *Model) requestToggle(notice bool) {
	m.buildPending()
	if m.pending.kind != confirmNone {
		m.openOverlay(overlayConfirm)
	} else if notice {
		m.statusMsg = "Nothing to toggle here"
	}
}

// requestHealth arms the MCP health-check confirmation (MCPs tab only).
func (m *Model) requestHealth() {
	if m.activeTab != TabMCPs {
		m.statusMsg = "Health check: switch to MCPs tab (m) then press H"
		return
	}
	refs := m.filteredMCPRefs()
	if len(refs) == 0 || m.sel[TabMCPs] >= len(refs) {
		m.statusMsg = "No MCP selected"
		return
	}
	srv := m.sc.MCPServers()[refs[m.sel[TabMCPs]].idx]
	// Probing a stdio server executes its command: show the exact target
	// and approval state before running it.
	label := "Check health of " + srv.Name + " (" + srv.Tool + ")?"
	trustNote := "new probe target · will be remembered after this run"
	if m.probeConsent != nil {
		if trusted, changed := m.probeConsent.Status(srv); changed {
			trustNote = "definition changed since last approval · review carefully"
		} else if trusted {
			trustNote = "approved previously"
		}
	}
	kindLine := "HTTP probe"
	if srv.Command != "" || srv.URL == "" {
		kindLine = "runs command"
	}
	desc := kindLine + ": " + scanner.ProbeTargetPreview(srv) + "\n" + srv.Tool + " · " + trustNote + "\ny yes · n no · esc cancel"
	m.pending = pendingAction{
		kind:  confirmHealth,
		mcp:   refs[m.sel[TabMCPs]],
		label: label,
		desc:  desc,
	}
	m.openOverlay(overlayConfirm)
}

// requestHealthAll arms one confirmation for probing a batch of servers.
func (m *Model) requestHealthAll() {
	var servers []config.MCPServer
	switch m.activeTab {
	case TabMCPs:
		refs := m.markedRefs()
		if len(refs) == 0 {
			refs = m.filteredMCPRefs()
		}
		snap := m.sc.MCPServers()
		for _, r := range refs {
			if r.idx >= 0 && r.idx < len(snap) {
				servers = append(servers, snap[r.idx])
			}
		}
	case TabAudit:
		servers = append(servers, m.sc.MCPServers()...)
	default:
		m.statusMsg = "Health check all: switch to MCPs (m) or Audit (6), then ctrl+h"
		return
	}
	if len(servers) == 0 {
		m.statusMsg = "No MCP servers to check"
		return
	}
	scope := "listed"
	if m.activeTab == TabMCPs && len(m.markedRefs()) > 0 {
		scope = "marked"
	} else if m.activeTab == TabAudit {
		scope = "all"
	}
	workers := m.probeWorkers
	if workers <= 0 {
		workers = 4
	}
	newCount, changedCount := 0, 0
	var targets []string
	for _, srv := range servers {
		if m.probeConsent != nil {
			if trusted, changed := m.probeConsent.Status(srv); changed {
				changedCount++
			} else if !trusted {
				newCount++
			}
		}
		if len(targets) < 4 {
			targets = append(targets, "• "+srv.Tool+"/"+srv.Name+": "+scanner.ProbeTargetPreview(srv))
		}
	}
	if len(servers) > len(targets) {
		targets = append(targets, fmt.Sprintf("… +%d more", len(servers)-len(targets)))
	}
	trustLine := fmt.Sprintf("%d new · %d changed since approval", newCount, changedCount)
	desc := fmt.Sprintf("runs commands / HTTP with %d workers · %s\n%s\ny yes · n no · esc cancel", workers, trustLine, strings.Join(targets, "\n"))
	m.pending = pendingAction{
		kind:          confirmHealthAll,
		healthServers: servers,
		label:         fmt.Sprintf("Health check %d %s MCP server%s?", len(servers), scope, plural(len(servers))),
		desc:          desc,
	}
	m.openOverlay(overlayConfirm)
}

// syncDryRun previews canonical → tools in the diff overlay.
func (m *Model) syncDryRun() {
	res, err := m.sc.SyncCanonical(nil, true)
	if err != nil {
		m.syncErr = err.Error()
		m.syncRes = nil
		m.syncLines = nil
		m.showSync = true
		return
	}
	m.syncErr = ""
	m.syncRes = res
	m.syncFull = false
	m.syncLines = formatSyncChangeLines(m.sc.LastSyncChanges(), overlayBodyWidth(*m), 12)
	total := 0
	for _, c := range res {
		total += c
	}
	scopeNote := "[" + m.sc.CanonicalScope() + "]"
	if profile := m.sc.LastSyncProfile(); profile != "" {
		scopeNote += " · " + profile
	}
	if total == 0 {
		m.statusMsg = "Canonical sync " + scopeNote + ": nothing to do (all tools up to date)"
	} else {
		m.statusMsg = fmt.Sprintf("Canonical sync %s dry-run: %d server%s would change (press Ctrl+S to apply)", scopeNote, total, plural(total))
	}
	m.showSync = true
}

// syncApply pushes canonical → tools and rescans.
func (m *Model) syncApply() tea.Cmd {
	res, err := m.sc.SyncCanonical(nil, false)
	if err != nil {
		m.showSync = false
		m.errorMsg = err.Error()
		return m.showToast("", m.errorMsg, toastErr, 0)
	}
	total := 0
	for _, c := range res {
		total += c
	}
	scopeNote := "[" + m.sc.CanonicalScope() + "]"
	if profile := m.sc.LastSyncProfile(); profile != "" {
		scopeNote += " · " + profile
	}
	m.statusMsg = fmt.Sprintf("Synced canonical %s → %d change%s (u undoes the whole sync)", scopeNote, total, plural(total))
	m.showSync = false
	m.refreshing = true
	toastCmd := m.showToast("", m.statusMsg, toastOk, 0)
	return tea.Batch(m.rescanCmd(), spinCmd(), toastCmd)
}

func (m *Model) validateCanonicalNow() {
	if m.sc == nil {
		return
	}
	issues, err := m.sc.ValidateCanonical()
	if err != nil {
		m.errorMsg = "Canonical validate failed: " + err.Error()
		return
	}
	if len(issues) == 0 {
		m.statusMsg = "canonical.json valid (" + m.sc.CanonicalScope() + " scope)"
		return
	}
	m.errorMsg = fmt.Sprintf("canonical.json: %d issue%s · %s", len(issues), plural(len(issues)), issues[0])
}

// requestEdit opens the selected error's path in $EDITOR, or opens the
// canonical server editor on the MCPs tab.
func (m *Model) requestEdit() tea.Cmd {
	if m.activeTab == TabMCPs {
		m.openEditServer()
		return nil
	}
	if m.activeTab == TabErrors {
		if cmd, err := m.editorCmd(); err != nil {
			m.errorMsg = err.Error()
		} else if cmd != nil {
			return cmd
		}
		return nil
	}
	if m.errorMsg != "" {
		// Generic 'e' outside Errors tab: point to the right tab instead
		// of overwriting the real error text.
		m.statusMsg = "Open the Errors tab (E) and press e to edit the failing config"
	} else {
		m.statusMsg = "Nothing to edit here (Errors tab: e edits errors; MCPs tab: e edits canonical server)"
	}
	return nil
}
