package app

// Overlay stack: OpenCode-style dialog management.
//
// OpenCode's TUI keeps a dialog stack where pushing saves the focused
// element (and blurs it), a "modal" mode gates base keys while any
// dialog is open, and popping restores focus. Backdrop clicks and esc
// close the top; only the top receives keys.
//
// This file ports that shape: overlays open through openOverlay (which
// records the pre-overlay focus), the modal state (overlayOpen) gates
// the base layer in handleKey, and closeTopOverlay pops in priority
// order and restores focus. The show* bools remain the storage so View
// and tests are untouched; the stack is the mechanism behind them.

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
)

// overlay identifies one modal layer. Priority order (top first):
// palette, detail, market, sync, help, confirm.
type overlay int

const (
	overlayPalette overlay = iota
	overlayDetail
	overlayMarket
	overlayInstall
	overlayServerEdit
	overlayServerImport
	overlayPresets
	overlaySync
	overlayProfiles
	overlayLog
	overlayToolFilter
	overlayHelp
	overlayConfirm
	overlayRemoteSkills
	overlayPlugins
	overlaySettings
	overlayAI
	overlayCatalog
)

// overlayFrame records what had focus before the overlay opened so
// closing restores it (OpenCode's save/blur/refocus discipline).
type overlayFrame struct {
	kind         overlay
	wasSearching bool
}

// overlayOpen reports modal state: any overlay owns the screen and the
// base layer is inert.
func (m Model) overlayOpen() bool {
	return m.showPalette || m.showDetail || m.showMarket || m.showInstall || m.showServerEdit || m.showServerImport || m.showPresets || m.showSync || m.showProfiles || m.showLog || m.showToolFilter || m.showHelp || m.showConfirm || m.showWelcome || m.showRemoteSkills || m.showPlugins || m.showSettings || m.showAI || m.showCatalog
}

// openOverlay shows one overlay, saving focus first.
func (m *Model) openOverlay(o overlay) {
	m.overlays = append(m.overlays, overlayFrame{kind: o, wasSearching: m.searching})
	m.searching = false
	switch o {
	case overlayPalette:
		m.showPalette = true
	case overlayDetail:
		m.showDetail = true
	case overlayMarket:
		m.showMarket = true
	case overlayInstall:
		m.showInstall = true
	case overlayServerEdit:
		m.showServerEdit = true
	case overlayServerImport:
		m.showServerImport = true
	case overlayPresets:
		m.showPresets = true
	case overlaySync:
		m.showSync = true
	case overlayProfiles:
		m.showProfiles = true
	case overlayLog:
		m.showLog = true
	case overlayToolFilter:
		m.showToolFilter = true
	case overlayHelp:
		m.showHelp = true
	case overlayConfirm:
		m.showConfirm = true
	case overlayRemoteSkills:
		m.showRemoteSkills = true
	case overlayPlugins:
		m.showPlugins = true
	case overlaySettings:
		m.showSettings = true
	case overlayAI:
		m.showAI = true
	case overlayCatalog:
		m.showCatalog = true
	}
}

// topOverlay returns the topmost visible overlay in priority order.
func (m Model) topOverlay() (overlay, bool) {
	switch {
	case m.showPalette:
		return overlayPalette, true
	case m.showDetail:
		return overlayDetail, true
	case m.showMarket:
		return overlayMarket, true
	case m.showInstall:
		return overlayInstall, true
	case m.showServerEdit:
		return overlayServerEdit, true
	case m.showServerImport:
		return overlayServerImport, true
	case m.showPresets:
		return overlayPresets, true
	case m.showSync:
		return overlaySync, true
	case m.showProfiles:
		return overlayProfiles, true
	case m.showLog:
		return overlayLog, true
	case m.showToolFilter:
		return overlayToolFilter, true
	case m.showHelp:
		return overlayHelp, true
	case m.showConfirm:
		return overlayConfirm, true
	case m.showRemoteSkills:
		return overlayRemoteSkills, true
	case m.showPlugins:
		return overlayPlugins, true
	case m.showSettings:
		return overlaySettings, true
	case m.showAI:
		return overlayAI, true
	case m.showCatalog:
		return overlayCatalog, true
	}
	return 0, false
}

// closeTopOverlay pops the top overlay (esc semantics): confirmations
// cancel their pending action, the rest just dismiss. Focus saved at
// open time is restored.
func (m *Model) closeTopOverlay() {
	top, ok := m.topOverlay()
	if !ok {
		return
	}
	// Pop the matching frame if the stack tracks it.
	for i := len(m.overlays) - 1; i >= 0; i-- {
		if m.overlays[i].kind == top {
			m.restoreFrame(m.overlays[i])
			m.overlays = append(m.overlays[:i], m.overlays[i+1:]...)
			break
		}
	}
	switch top {
	case overlayPalette:
		m.closePalette()
	case overlayDetail:
		m.showDetail = false
	case overlayMarket:
		m.showMarket = false
	case overlayInstall:
		m.showInstall = false
	case overlayServerEdit:
		m.showServerEdit = false
		m.serverFields = nil
		m.serverEditErr = ""
	case overlayServerImport:
		m.showServerImport = false
		m.serverImportErr = ""
		m.serverImportInput.Blur()
	case overlayPresets:
		m.showPresets = false
	case overlaySync:
		m.showSync = false
	case overlayProfiles:
		m.showProfiles = false
		m.profileCreating = false
		m.profileInput.Blur()
		m.profileEditing = false
		m.profileEditFields = nil
	case overlayLog:
		m.showLog = false
	case overlayToolFilter:
		m.showToolFilter = false
		m.toolFilterAllow.Blur()
		m.toolFilterDeny.Blur()
	case overlayHelp:
		m.showHelp = false
	case overlayConfirm:
		m.cancelPending()
	case overlayRemoteSkills:
		m.showRemoteSkills = false
	case overlayPlugins:
		m.showPlugins = false
	case overlaySettings:
		m.showSettings = false
	case overlayAI:
		m.showAI = false
	case overlayCatalog:
		m.showCatalog = false
		m.catalogInput.Blur()
	}
}

// restoreFrame returns focus where the overlay found it.
func (m *Model) restoreFrame(f overlayFrame) {
	if f.wasSearching {
		m.searching = true
	}
}

// overlayFallback handles non-esc keys while modal: the palette owns
// its own key handling (handled before this), inspect, market and
// help dismiss on any key; the huh confirmation form owns its keys
// (y/n), built lazily so headless renders still work.
func (m Model) overlayFallback(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.showPalette {
		return m.paletteKey(msg)
	}
	if m.showInstall {
		return m.installKey(msg)
	}
	if m.showServerEdit {
		return m.serverEditKey(msg)
	}
	if m.showServerImport {
		return m.serverImportKey(msg)
	}
	if m.showPresets {
		return m.presetsKey(msg)
	}
	if m.showProfiles {
		return m.profilesKey(msg)
	}
	if m.showToolFilter {
		return m.toolFilterKey(msg)
	}
	if m.showLog {
		switch msg.String() {
		case "up", "k":
			if m.logScroll > 0 {
				m.logScroll--
			}
		case "down", "j":
			m.logScroll++
		case "pgup":
			m.logScroll -= 5
			if m.logScroll < 0 {
				m.logScroll = 0
			}
		case "pgdown":
			m.logScroll += 5
		case "g":
			m.logScroll = 0
		case "G":
			m.logScroll = len(m.sc.ActionLog())
		}
		m.clampLogScroll()
		return m, nil
	}
	if m.showDetail {
		if m.scrollInspect(msg.String()) {
			return m, nil
		}
		switch msg.String() {
		case "esc", "escape", "i", "q", "enter":
			m.closeTopOverlay()
		}
		return m, nil
	}
	if m.showMarket {
		switch msg.String() {
		case "up", "k":
			if n := len(m.marketItems); n > 0 {
				m.marketSel = (m.marketSel - 1 + n) % n
			}
			return m, nil
		case "down", "j":
			if n := len(m.marketItems); n > 0 {
				m.marketSel = (m.marketSel + 1) % n
			}
			return m, nil
		case "enter":
			if m.marketSel < 0 || m.marketSel >= len(m.marketItems) {
				return m, nil
			}
			it := m.marketItems[m.marketSel]
			if it.Source == "" {
				return m, nil
			}
			cmd := m.openInstallOptions(it)
			return m, cmd
		}
		return m, nil
	}
	if m.showCatalog {
		return m.catalogKey(msg)
	}
	if m.showRemoteSkills {
		return m.remoteSkillsKey(msg)
	}
	if m.showSettings {
		return m.settingsKey(msg)
	}
	if m.showAI {
		return m.aiKey(msg)
	}
	if m.showPlugins {
		return m.pluginsKey(msg)
	}
	if m.showSync {
		m.showSync = false
		return m, nil
	}
	if m.showWelcome {
		m.showWelcome = false
		return m, nil
	}
	if m.showHelp {
		if m.scrollHelp(msg.String()) {
			return m, nil
		}
		switch msg.String() {
		case "esc", "escape", "?", "q", "enter":
			m.closeTopOverlay()
		}
		return m, nil
	}
	if m.showConfirm {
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
	return m, nil
}
