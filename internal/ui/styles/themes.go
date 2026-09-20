package styles

// Named theme registry: OpenCode-style theme-as-data.
//
// OpenCode ships 30+ named themes as data (defs + refs + dark/light
// variants) resolved through one function, layered as
// defaults < plugins < custom < generated system, with a contrast-safe
// selected-row foreground. This file ports that shape at toolkitbox
// scale: a small registry of named palettes with dark and light
// variants, selected with TOOLKITBOX_THEME (default "storm"), resolved
// through applyTheme into the existing style vars. SetDark/Init keep
// their behavior (live terminal follow still wins the variant).

import (
	"image/color"
	"os"
	"strings"

	"charm.land/lipgloss/v2"
)

// palette is one resolved variant: every color buildStyles needs.
type palette struct {
	accent    color.Color
	bgBase    color.Color
	bgSurface color.Color
	bgOverlay color.Color
	text      color.Color
	subtle    color.Color
	muted     color.Color
	border    color.Color
	focus     color.Color
	good      color.Color
	warn      color.Color
	bad       color.Color
}

type theme struct {
	name  string
	dark  palette
	light palette
}

func hex(s string) color.Color { return lipgloss.Color(s) }

var themeRegistry = map[string]theme{
	// Storm & Signal: the current default. Deep storm base, one teal
	// brand accent, semantic status colors.
	"storm": {
		name: "storm",
		dark: palette{
			accent: hex("#2DD4BF"), bgBase: hex("#0A101D"),
			bgSurface: hex("#131C30"), bgOverlay: hex("#1E2A44"),
			text: hex("#E8EEF7"), subtle: hex("#9AA8C0"), muted: hex("#5F6E89"),
			border: hex("#2C3E5E"), focus: hex("#2DD4BF"),
			good: hex("#4ADE80"), warn: hex("#FBBF24"), bad: hex("#F87171"),
		},
		light: palette{
			accent: hex("#0F766E"), bgBase: hex("#E8EDF4"),
			bgSurface: hex("#FFFFFF"), bgOverlay: hex("#DCE4EF"),
			text: hex("#0F172A"), subtle: hex("#3B4A63"), muted: hex("#64748B"),
			border: hex("#C3CEDD"), focus: hex("#0F766E"),
			good: hex("#15803D"), warn: hex("#B45309"), bad: hex("#DC2626"),
		},
	},
	// Catppuccin Mocha: lavender accent, mauve focus, surface lift.
	"catppuccin-mocha": {
		name: "catppuccin-mocha",
		dark: palette{
			accent: hex("#B4BEFE"), bgBase: hex("#1E1E2E"),
			bgSurface: hex("#313244"), bgOverlay: hex("#45475A"),
			text: hex("#CDD6F4"), subtle: hex("#BAC2DE"), muted: hex("#6C7086"),
			border: hex("#45475A"), focus: hex("#CBA6F7"),
			good: hex("#A6E3A1"), warn: hex("#F9E2AF"), bad: hex("#F38BA8"),
		},
		light: palette{
			accent: hex("#7287FD"), bgBase: hex("#EFF1F5"),
			bgSurface: hex("#FFFFFF"), bgOverlay: hex("#DCE0E8"),
			text: hex("#4C4F69"), subtle: hex("#5C5F77"), muted: hex("#8C8FA1"),
			border: hex("#CCD0DA"), focus: hex("#8839EF"),
			good: hex("#40A02B"), warn: hex("#DF8E1D"), bad: hex("#D20F39"),
		},
	},
	// TokyoNight: blue accent on a deep navy base.
	"tokyonight": {
		name: "tokyonight",
		dark: palette{
			accent: hex("#7AA2F7"), bgBase: hex("#1A1B26"),
			bgSurface: hex("#24283B"), bgOverlay: hex("#2F3549"),
			text: hex("#C0CAF5"), subtle: hex("#9AA5CE"), muted: hex("#565F89"),
			border: hex("#2F3549"), focus: hex("#7DCFFF"),
			good: hex("#9ECE6A"), warn: hex("#E0AF68"), bad: hex("#F7768E"),
		},
		light: palette{
			accent: hex("#34548A"), bgBase: hex("#E1E2E7"),
			bgSurface: hex("#FFFFFF"), bgOverlay: hex("#C4C8DA"),
			text: hex("#343B58"), subtle: hex("#545C7E"), muted: hex("#9699A3"),
			border: hex("#C4C8DA"), focus: hex("#0F4B6E"),
			good: hex("#587539"), warn: hex("#8C6C3E"), bad: hex("#F52A65"),
		},
	},
	// Nord: frost accent, polar-night surfaces.
	"nord": {
		name: "nord",
		dark: palette{
			accent: hex("#88C0D0"), bgBase: hex("#2E3440"),
			bgSurface: hex("#3B4252"), bgOverlay: hex("#434C5E"),
			text: hex("#ECEFF4"), subtle: hex("#D8DEE9"), muted: hex("#4C566A"),
			border: hex("#434C5E"), focus: hex("#81A1C1"),
			good: hex("#A3BE8C"), warn: hex("#EBCB8B"), bad: hex("#BF616A"),
		},
		light: palette{
			accent: hex("#2F6F7E"), bgBase: hex("#ECEFF4"),
			bgSurface: hex("#FFFFFF"), bgOverlay: hex("#D8DEE9"),
			text: hex("#2E3440"), subtle: hex("#3B4252"), muted: hex("#7B88A0"),
			border: hex("#D8DEE9"), focus: hex("#5E81AC"),
			good: hex("#527A3A"), warn: hex("#A0762A"), bad: hex("#BF616A"),
		},
	},
}

// themeName is the active family; the dark/light variant follows
// darkMode (live terminal follow still controls it, like OpenCode's
// terminalMode → mode resolution).
var themeName = "storm"

// SetTheme selects the palette family by name (unknown names keep the
// current one) and rebuilds styles. TOOLKITBOX_THEME is read in Init.
func SetTheme(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	t, ok := themeRegistry[name]
	if !ok || name == "" {
		return false
	}
	themeName = t.name
	applyPalette()
	return true
}

// ThemeName reports the active family (tests, future theme dialog).
func ThemeName() string { return themeName }

// ThemeNames lists registered families in stable order.
func ThemeNames() []string {
	return []string{"storm", "catppuccin-mocha", "tokyonight", "nord"}
}

// applyPalette resolves (family, variant) into the package color vars
// and rebuilds every style — the single funnel behind SetTheme and
// SetDark, mirroring OpenCode's resolveTheme.
func applyPalette() {
	t, ok := themeRegistry[themeName]
	if !ok {
		t = themeRegistry["storm"]
		themeName = "storm"
	}
	p := t.dark
	if !darkMode {
		p = t.light
	}
	Accent = p.accent
	BgBase = p.bgBase
	BgSurface = p.bgSurface
	BgOverlay = p.bgOverlay
	Text = p.text
	TextSubtle = p.subtle
	TextMuted = p.muted
	Border = p.border
	BorderFocus = p.focus
	Good = p.good
	Warn = p.warn
	Bad = p.bad
	if mono {
		BgBase = lipgloss.NoColor{}
		BgSurface = lipgloss.NoColor{}
		BgOverlay = lipgloss.NoColor{}
		Border = lipgloss.NoColor{}
		BorderFocus = lipgloss.NoColor{}
		Accent = lipgloss.NoColor{}
		Text = lipgloss.NoColor{}
		TextSubtle = lipgloss.NoColor{}
		TextMuted = lipgloss.NoColor{}
		Good = lipgloss.NoColor{}
		Warn = lipgloss.NoColor{}
		Bad = lipgloss.NoColor{}
	}
	buildStyles()
}

// themeFromEnv reads TOOLKITBOX_THEME once at startup.
func themeFromEnv() {
	if name := strings.TrimSpace(os.Getenv("TOOLKITBOX_THEME")); name != "" {
		SetTheme(name)
	}
}
