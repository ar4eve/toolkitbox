package app

import (
	"testing"
	"time"
)

// graftComponents gives a scanned headless model the stateful bubbles
// (same pattern as the preview harness + TestDispatchKeys).
func graftComponents(m Model) Model {
	nm := New()
	m.searchInput = nm.searchInput
	m.helpM = nm.helpM
	m.spin = nm.spin
	m.paletteInput = nm.paletteInput
	m.paletteInputInit = true
	return m
}

// TestNavigateFunnel ensures all tab switches flow through navigate:
// cursor + scroll reset and MsgNavigate resolves routes, including
// the typed missing-route error (never blank, never panics).
func TestNavigateFunnel(t *testing.T) {
	m := graftComponents(newScannedModel(t, nil))
	m.loading = false
	m.width, m.height = 120, 40
	m.activeTab = TabMCPs
	m.sel[TabMCPs] = 2
	m.scroll[TabMCPs] = 2

	um, _ := m.Update(MsgNavigate{Route: TabRoute(TabSkills)})
	m = um.(Model)
	if m.activeTab != TabSkills {
		t.Fatalf("MsgNavigate should switch tabs, got %d", m.activeTab)
	}
	if m.sel[TabSkills] != 0 || m.scroll[TabSkills] != 0 {
		t.Error("navigate must reset cursor and scroll")
	}
	if got := m.currentRoute(); got.Kind != routeTab || got.Tab != TabSkills {
		t.Errorf("currentRoute wrong: %+v", got)
	}

	um, _ = m.Update(MsgNavigate{Route: Route{Kind: routeMissing, Missing: "plugin:x"}})
	m = um.(Model)
	if m.errorMsg == "" {
		t.Error("missing route must render a typed error, not a blank screen")
	}
}

// TestFocusDiscipline checks the single-focus resolution and mode
// stack agree with the dispatch layers: list → search → dialog.
func TestFocusDiscipline(t *testing.T) {
	var m Model
	if m.currentFocus() != focusList {
		t.Error("fresh model focuses the list")
	}
	m.searching = true
	if m.currentFocus() != focusSearch {
		t.Error("searching focuses the search field")
	}
	if !m.inMode("search") || m.inMode("modal") {
		t.Errorf("mode stack wrong while searching: %v", m.modeStack())
	}
	m.searching = false
	m.openOverlay(overlayHelp)
	if m.currentFocus() != focusDialog {
		t.Error("open overlay focuses the dialog")
	}
	if !m.inMode("modal") {
		t.Errorf("mode stack should hold modal: %v", m.modeStack())
	}
	m.closeTopOverlay()
	if m.currentFocus() != focusList || m.inMode("modal") {
		t.Error("closing must return focus to the list and drop modal")
	}
}

// TestToastExpiry checks toast show/expire with generation safety:
// a stale expiry never clears a newer toast.
func TestToastExpiry(t *testing.T) {
	var m Model
	cmd := m.showToast("", "hello", toastOk, time.Millisecond)
	if m.toast == nil {
		t.Fatal("showToast must set the transient")
	}
	_ = cmd
	first := m.toast.id
	m.showToast("", "newer", toastErr, 0)
	m.applyToastMsg(toastExpireMsg{id: first}) // stale
	if m.toast == nil {
		t.Error("stale expiry must not clear a newer toast")
	}
	if text, isErr := m.toastText(); text != "newer" || !isErr {
		t.Errorf("toast text wrong: %q err=%v", text, isErr)
	}
	m.applyToastMsg(toastExpireMsg{id: m.toast.id})
	if m.toast != nil {
		t.Error("matching expiry must clear the toast")
	}
	if text, _ := m.toastText(); text != "" {
		t.Error("cleared toast renders nothing")
	}
}

// TestPaletteOpenFilterRun drives the palette end to end: `:` opens
// through the stack, typing filters, enter runs, esc cancels.
func TestPaletteOpenFilterRun(t *testing.T) {
	m := graftComponents(newScannedModel(t, nil))
	m.loading = false
	m.width, m.height = 120, 40
	m.activeTab = TabTools

	um, _ := m.Update(keyMsg(":"))
	m = um.(Model)
	if !m.showPalette || !m.inMode("palette") {
		t.Fatalf("':' should open the palette modal, palette=%v modes=%v", m.showPalette, m.modeStack())
	}
	if n := len(m.paletteEntries()); n == 0 {
		t.Fatal("palette must list commands")
	}
	// Filter narrows to the palette command itself.
	for _, r := range "palette" {
		um, _ = m.Update(keyMsg(string(r)))
		m = um.(Model)
	}
	entries := m.paletteEntries()
	if len(entries) != 1 || entries[0].cmd.name != "palette" {
		t.Fatalf("filter 'palette' should isolate one entry, got %d", len(entries))
	}
	// esc cancels and balances the stack.
	um, _ = m.Update(keyMsg("esc"))
	m = um.(Model)
	if m.showPalette || len(m.overlays) != 0 {
		t.Error("esc must close the palette and pop its frame")
	}

	// Reopen and run a tab switch through the palette.
	um, _ = m.Update(keyMsg(":"))
	m = um.(Model)
	for _, r := range "tab.mcps" {
		um, _ = m.Update(keyMsg(string(r)))
		m = um.(Model)
	}
	um, _ = m.Update(keyMsg("enter"))
	m = um.(Model)
	if m.showPalette {
		t.Error("enter must close the palette")
	}
	if m.activeTab != TabMCPs {
		t.Errorf("palette should run the picked command, tab=%d", m.activeTab)
	}
	if m.currentFocus() != focusList {
		t.Error("focus returns to the list after the palette runs")
	}
}
