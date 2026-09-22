package app

import "testing"

func graftFull(m Model) Model {
	nm := New()
	m.searchInput = nm.searchInput
	m.helpM = nm.helpM
	m.spin = nm.spin
	m.paletteInput = nm.paletteInput
	m.paletteInputInit = true
	if m.marks == nil {
		m.marks = map[string]bool{}
	}
	return m
}

func TestMarkToggleAndBulkScope(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.loading = false
	m.width, m.height = 120, 40
	m.activeTab = TabMCPs
	m.setSelection(0)

	um, _ := m.Update(keyMsg("x"))
	m = um.(Model)
	if m.markCount() != 1 {
		t.Fatalf("x should mark one row, got %d", m.markCount())
	}
	if len(m.markedRefs()) != 1 {
		t.Fatal("markedRefs should resolve the mark")
	}
	// a with marks builds a marked-scope pending (opens confirm).
	um, _ = m.Update(keyMsg("a"))
	m = um.(Model)
	if m.pending.kind == confirmNone {
		t.Error("a should build pending from marks")
	}
	if m.showConfirm {
		// close for cleanliness
		um, _ = m.Update(keyMsg("esc"))
		m = um.(Model)
	}
	um, _ = m.Update(keyMsg("X"))
	m = um.(Model)
	if m.markCount() != 0 {
		t.Error("X should clear marks")
	}
}

func TestSyncPreviewOverlay(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.loading = false
	m.width, m.height = 120, 40
	m.syncDryRun()
	if !m.showSync {
		t.Fatal("S dry-run should open the sync preview overlay")
	}
	if out := m.syncView(); out == "" {
		t.Error("syncView must render")
	}
	m.closeTopOverlay()
	if m.showSync {
		t.Error("esc should close sync preview")
	}
}

func TestSidebarAndFilterBar(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.loading = false
	m.width, m.height = 140, 40
	m.activeTab = TabMCPs
	if !m.sidebarMode() {
		t.Fatal("140-wide should use sidebar mode")
	}
	out := m.View().Content
	for _, want := range []string{"Sections", "Filter", "Details"} {
		if !contains(out, want) {
			t.Errorf("sidebar layout should contain %q", want)
		}
	}
	// Quick jump 1-5.
	um, _ := m.Update(keyMsg("3"))
	m = um.(Model)
	if m.activeTab != TabSkills {
		t.Errorf("3 should jump to Skills, got %d", m.activeTab)
	}
	// Narrow keeps top tabs.
	m.width = 80
	if m.sidebarMode() {
		t.Error("80-wide must not use sidebar")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}
