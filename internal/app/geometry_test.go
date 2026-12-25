package app

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

// TestViewExactGeometry guards the app's core layout contract: every
// rendered line is exactly m.width CELLS wide, at any size and on any
// tab. Measured with lipgloss.Width (terminal cells), not rune count:
// Warp renders some glyphs wider than their rune count, so rune-exact
// lines still wrap and scramble the sections there. This fails loudly
// when a style or glyph change drifts cell geometry.
func TestViewExactGeometry(t *testing.T) {
	sizes := [][2]int{{80, 24}, {100, 30}, {130, 34}, {140, 40}, {160, 45}}
	tabs := []Tab{TabTools, TabMCPs, TabSkills, TabAgents, TabErrors, TabAudit}
	for _, s := range sizes {
		for _, tab := range tabs {
			m := newScannedModel(t, nil)
			m.loading = false
			m.width, m.height = s[0], s[1]
			m.activeTab = tab
			out := m.View().Content
			lines := strings.Split(out, "\n")
			if len(lines) != s[1] {
				t.Errorf("size %dx%d tab %d: %d lines, want %d", s[0], s[1], tab, len(lines), s[1])
			}
			for i, ln := range lines {
				if got := lipgloss.Width(ln); got != s[0] {
					t.Errorf("size %dx%d tab %d line %d: width %d cells, want %d: %q",
						s[0], s[1], tab, i, got, s[0], ln)
				}
			}
		}
	}
}
