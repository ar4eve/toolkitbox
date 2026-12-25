package app

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// TestCommandRegistryComplete guards the OpenCode invariant: every
// binding resolves to a registered command, every command carries help
// metadata, and no layer maps one key twice. Help can never drift from
// dispatch without this failing.
func TestCommandRegistryComplete(t *testing.T) {
	layers := map[string][]keyBinding{
		"base": baseBindings, "search": searchBindings, "overlay": overlayBindings,
	}
	for layer, bindings := range layers {
		seen := map[string]string{}
		for _, b := range bindings {
			c, ok := appCommands[b.cmd]
			if !ok {
				t.Errorf("layer %s: key %q points at unknown command %q", layer, b.key, b.cmd)
				continue
			}
			if c.title == "" || c.desc == "" {
				t.Errorf("command %q needs title+desc for help", b.cmd)
			}
			if prev, dup := seen[b.key]; dup {
				t.Errorf("layer %s: key %q maps to %q and %q", layer, b.key, prev, b.cmd)
			}
			seen[b.key] = b.cmd
		}
	}
	// Every tab owns a switch command.
	for _, tab := range []Tab{TabTools, TabMCPs, TabSkills, TabAgents, TabErrors, TabAudit} {
		if len(commandsForTab(tab)) == 0 {
			t.Errorf("tab %d has no scoped commands", tab)
		}
	}
}

// TestDispatchKeys drives representative keys through Update and checks
// the registry produces the legacy behavior: tab switches reset the
// cursor, search opens, esc clears, quit quits.
func TestDispatchKeys(t *testing.T) {
	m := newScannedModel(t, nil)
	// newScannedModel bypasses New(): graft the stateful components
	// (same pattern as the preview harness).
	nm := New()
	m.searchInput = nm.searchInput
	m.helpM = nm.helpM
	m.spin = nm.spin
	m.loading = false
	m.width, m.height = 120, 40

	um, _ := m.Update(keyMsg("m"))
	m = um.(Model)
	if m.activeTab != TabMCPs || m.sel[TabMCPs] != 0 {
		t.Errorf("m should switch to MCPs at top, got tab=%d sel=%d", m.activeTab, m.sel[TabMCPs])
	}

	um, _ = m.Update(keyMsg("/"))
	m = um.(Model)
	if !m.searching {
		t.Error("/ should open search")
	}
	um, _ = m.Update(keyMsg("esc"))
	m = um.(Model)
	if m.searching || m.searchQuery != "" {
		t.Error("esc should cancel search")
	}

	m.errorMsg = "boom"
	um, _ = m.Update(keyMsg("esc"))
	m = um.(Model)
	if m.errorMsg != "" {
		t.Error("esc should clear messages")
	}

	_, cmd := m.Update(keyMsg("q"))
	if cmd == nil {
		t.Error("q should quit")
	} else if msg := cmd(); msg == nil {
		t.Error("q should produce a quit message")
	}

	// Overlay esc: inspect opens through the stack and closes.
	m.activeTab = TabMCPs
	m.setSelection(0)
	um, _ = m.Update(keyMsg("i"))
	m = um.(Model)
	if !m.showDetail || len(m.overlays) != 1 {
		t.Fatalf("i should open inspect via the stack: detail=%v stack=%d", m.showDetail, len(m.overlays))
	}
	um, _ = m.Update(keyMsg("esc"))
	m = um.(Model)
	if m.showDetail || len(m.overlays) != 0 {
		t.Error("esc should pop the inspect overlay")
	}
}

// TestOverlayStackFocusRestores ensures the dialog stack records and
// restores focus (OpenCode save/blur/refocus), and that the modal state
// gates the base layer.
func TestOverlayStackFocusRestores(t *testing.T) {
	var m Model
	if m.overlayOpen() {
		t.Error("fresh model must not be modal")
	}
	m.openOverlay(overlayHelp)
	if !m.overlayOpen() {
		t.Error("openOverlay must enter modal state")
	}
	m.closeTopOverlay()
	if m.overlayOpen() || len(m.overlays) != 0 {
		t.Error("closeTopOverlay must leave modal state and drain the stack")
	}
	// Closing with nothing open is a no-op, never a panic.
	m.closeTopOverlay()

	// Direct bool sets (tests, headless renders) still close cleanly
	// even with no tracked frame.
	m.showConfirm = true
	m.closeTopOverlay()
	if m.showConfirm {
		t.Error("closeTopOverlay must clear untracked flags too")
	}
}

var _ = tea.Quit // keep tea import if helpers change
