package app

import (
	"strings"
	"testing"
)

// TestViewExactGeometry guards the app's core layout contract: every
// rendered line is exactly m.width cells wide, at any size and on any
// tab. Width engines (lipgloss vs rune count) disagree on styled
// content, so this fails loudly when a style change drifts geometry.
func TestViewExactGeometry(t *testing.T) {
	sizes := [][2]int{{80, 24}, {100, 30}, {130, 34}, {140, 40}, {160, 45}}
	tabs := []Tab{TabTools, TabMCPs, TabSkills, TabAgents, TabErrors}
	for _, s := range sizes {
		for _, tab := range tabs {
			m := newScannedModel(t, nil)
			m.loading = false
			m.width, m.height = s[0], s[1]
			m.activeTab = tab
			out := m.View().Content
			for i, ln := range strings.Split(out, "\n") {
				if got := len([]rune(ansiStrip(ln))); got != s[0] {
					t.Errorf("size %dx%d tab %d line %d: width %d, want %d: %q",
						s[0], s[1], tab, i, got, s[0], ln)
				}
			}
		}
	}
}
