package app

import (
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/settings"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

func TestSettingsOverlayChangesAppearanceAndPersists(t *testing.T) {
	styles.SetTheme("storm")
	styles.SetDark(true)
	t.Cleanup(func() { styles.SetTheme("storm"); styles.SetDark(true) })

	m := graftFull(newScannedModel(t, nil))
	m.width, m.height = 120, 40
	home := m.sc.Home()
	um, _ := m.Update(keyMsg(","))
	m = um.(Model)
	if !m.showSettings {
		t.Fatal("comma should open settings")
	}
	if view := m.settingsView(); !strings.Contains(view, "Theme") || !strings.Contains(view, "Appearance") || !strings.Contains(view, "AI assistant") || !strings.Contains(view, "Auto") {
		t.Fatalf("settings view missing rows:\n%s", view)
	}
	// Down to Appearance, right cycles Auto -> Dark -> Light.
	um, _ = m.Update(keyMsg("down"))
	m = um.(Model)
	um, _ = m.Update(keyMsg("right"))
	m = um.(Model)
	if m.prefs.Mode != "dark" || !styles.IsDark() {
		t.Fatalf("expected dark mode, got %q dark=%v", m.prefs.Mode, styles.IsDark())
	}
	um, _ = m.Update(keyMsg("right"))
	m = um.(Model)
	if m.prefs.Mode != "light" || styles.IsDark() {
		t.Fatalf("expected light mode, got %q dark=%v", m.prefs.Mode, styles.IsDark())
	}
	st, err := settings.Load(home)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode != "light" {
		t.Fatalf("appearance not saved: %+v", st)
	}
	// Up to Theme and cycle storm -> catppuccin-mocha.
	um, _ = m.Update(keyMsg("up"))
	m = um.(Model)
	um, _ = m.Update(keyMsg("right"))
	m = um.(Model)
	if styles.ThemeName() != "catppuccin-mocha" {
		t.Fatalf("theme = %q, want catppuccin-mocha", styles.ThemeName())
	}
	um, _ = m.Update(keyMsg("esc"))
	m = um.(Model)
	if m.showSettings {
		t.Fatal("esc should close settings")
	}
	// New model in the same home picks up the persisted theme and mode.
	nm := newModel(home, false)
	if nm.prefs.Mode != "light" || styles.ThemeName() != "catppuccin-mocha" || styles.IsDark() {
		t.Fatalf("startup did not apply saved prefs: mode=%q theme=%q dark=%v", nm.prefs.Mode, styles.ThemeName(), styles.IsDark())
	}
}
