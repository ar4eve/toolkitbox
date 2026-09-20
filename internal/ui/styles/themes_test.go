package styles

import "testing"

// TestThemeRegistry guards the OpenCode invariant: every registered
// family resolves in both variants without panicking, unknown names
// are rejected, and storm stays the default.
func TestThemeRegistry(t *testing.T) {
	if ThemeName() != "storm" && themeName == "" {
		t.Errorf("default family should be storm, got %q", ThemeName())
	}
	for _, name := range ThemeNames() {
		if !SetTheme(name) {
			t.Errorf("SetTheme(%q) rejected a registered family", name)
			continue
		}
		SetDark(true)
		SetDark(false)
		if ThemeName() != name {
			t.Errorf("ThemeName() = %q, want %q", ThemeName(), name)
		}
	}
	if SetTheme("no-such-theme") {
		t.Error("SetTheme must reject unknown families")
	}
	// Restore the default for other tests in the process.
	SetTheme("storm")
	SetDark(true)
}
