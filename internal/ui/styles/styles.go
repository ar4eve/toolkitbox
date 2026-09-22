package styles

import (
	"os"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/compat"
)

// Palette: "Storm & Signal" — deep storm base, one teal brand accent,
// semantic status colors, single flat surface. Researched from the
// Lazygit/k9s/btop design systems: color carries meaning (status,
// focus, selection) instead of decorating labels; the layout is
// borderless (hairline rules separate chrome from content, never
// boxes), so sparse lists read clean instead of unfinished; the
// selection bar owns the accent, Lazygit-style.
var (
	Accent = lipgloss.Color("#2DD4BF")

	BgBase    = lipgloss.Color("#0A101D")
	BgSurface = lipgloss.Color("#131C30")
	BgOverlay = lipgloss.Color("#1E2A44")

	Text       = lipgloss.Color("#E8EEF7")
	TextSubtle = lipgloss.Color("#9AA8C0")
	TextMuted  = lipgloss.Color("#5F6E89")

	Border      = lipgloss.Color("#2C3E5E")
	BorderFocus = lipgloss.Color("#2DD4BF")

	Good = lipgloss.Color("#4ADE80")
	Warn = lipgloss.Color("#FBBF24")
	Bad  = lipgloss.Color("#F87171")
)

var (
	AppStyle     lipgloss.Style
	AppTitle     lipgloss.Style
	HeaderTotals lipgloss.Style
	LogoBadge    lipgloss.Style
	HeaderNum    lipgloss.Style
	HeaderGood   lipgloss.Style
	HeaderWarn   lipgloss.Style

	TabActive      lipgloss.Style
	TabActiveCount lipgloss.Style
	TabInactive    lipgloss.Style
	TabCount       lipgloss.Style

	Panel       lipgloss.Style
	PanelActive lipgloss.Style
	PanelTitle  lipgloss.Style
	PanelMeta   lipgloss.Style

	TableHeader lipgloss.Style

	RowName    lipgloss.Style
	RowNameDim lipgloss.Style
	RowDetail  lipgloss.Style
	RowDim     lipgloss.Style
	SelRow     lipgloss.Style

	DetailKey   lipgloss.Style
	SectionHead lipgloss.Style
	Rule        lipgloss.Style
	StatusWarn  lipgloss.Style

	DotOn     lipgloss.Style
	DotOff    lipgloss.Style
	CountGood lipgloss.Style
	CountPart lipgloss.Style

	BadgeDrift lipgloss.Style
	BadgeError lipgloss.Style
	TagOff     lipgloss.Style

	SearchBar    lipgloss.Style
	SearchPrompt lipgloss.Style
	SearchCount  lipgloss.Style

	StatusOk   lipgloss.Style
	StatusErr  lipgloss.Style
	StatusHint lipgloss.Style

	FooterKey   lipgloss.Style
	FooterLabel lipgloss.Style

	EmptyTitle lipgloss.Style
	EmptyHint  lipgloss.Style

	DialogTitle   lipgloss.Style
	DialogContent lipgloss.Style
	DialogBox     lipgloss.Style
	ButtonActive  lipgloss.Style
	ButtonNormal  lipgloss.Style
)

func stdoutIsTTY() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// mono forces the monochrome palette (NO_COLOR / dumb terminals).
// darkMode selects the dark or light palette. Both are consulted by
// SetDark, which is also called live on tea.BackgroundColorMsg so the
// UI follows the terminal background without a restart.
var (
	mono     bool
	darkMode = true
)

func Init() {
	mono = os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb"
	dark := true
	// Guarded to real terminals: in CI/pipes the query is meaningless
	// and would flip the palette unexpectedly (e.g. under go test).
	// v2 moved detection behind an explicit writer; compat preserves
	// the v1 stdin/stdout behavior.
	if !mono && stdoutIsTTY() && !compat.HasDarkBackground {
		dark = false
	}
	themeName = "storm"
	darkMode = dark
	themeFromEnv() // TOOLKITBOX_THEME picks the family; default storm
	applyPalette()
}

// SetDark applies the dark (true) or light (false) palette variant and
// rebuilds every style. NO_COLOR / TERM=dumb always wins (monochrome).
func SetDark(dark bool) {
	// Idempotent: may run more than once per process (Init,
	// background-color updates); applyPalette fully resolves.
	darkMode = dark
	applyPalette()
}

// IsDark reports the active palette (tests, component defaults).
func IsDark() bool {
	return darkMode
}

func buildStyles() {
	AppStyle = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Text)

	AppTitle = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Accent).
		Bold(true)

	LogoBadge = lipgloss.NewStyle().
		Foreground(BgBase).
		Background(Accent).
		Bold(true)

	HeaderTotals = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(TextMuted)

	HeaderNum = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Text).
		Bold(true)

	HeaderGood = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Good).
		Bold(true)

	HeaderWarn = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Warn).
		Bold(true)

	TabActive = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Text).
		Bold(true)

	// TabActiveCount lights the active tab's count in the brand
	// accent: the eye lands on "where am I + how much" with no
	// solid blocks (borderless chrome reads modern, not legacy).
	TabActiveCount = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Accent).
		Bold(true)

	TabInactive = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(TextSubtle)

	TabCount = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(TextMuted)

	Panel = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(Border).
		Background(BgSurface)

	// PanelActive marks the interaction focus (the list): a teal
	// border on the same lifted surface, Lazygit-style.
	PanelActive = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(BorderFocus).
		Background(BgSurface)

	// Panel titles are near-white, not accent: teal is reserved for
	// focus, selection, and status so it keeps meaning.
	PanelTitle = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Text).
		Bold(true)

	PanelMeta = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(TextMuted)

	TableHeader = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(TextMuted)

	RowName = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Text).
		Bold(true)

	RowNameDim = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(TextSubtle)

	RowDetail = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(TextSubtle)

	RowDim = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(TextMuted)

	SelRow = lipgloss.NewStyle().
		Foreground(BgBase).
		Background(Accent).
		Bold(true)

	// DetailKey is deliberately quiet (subtle, not teal): detail
	// panes show a key on nearly every line, and an accent on each
	// one floods the pane. Values carry the brightness instead.
	DetailKey = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(TextSubtle)

	SectionHead = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Text).
		Bold(true)

	Rule = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Border)

	DotOn = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Good)

	DotOff = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(TextMuted)

	CountGood = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Good)

	CountPart = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(TextSubtle)

	BadgeDrift = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Warn).
		Bold(true)

	BadgeError = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Bad)

	TagOff = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(TextMuted)

	SearchBar = lipgloss.NewStyle().
		Background(BgOverlay)

	SearchCount = lipgloss.NewStyle().
		Foreground(TextMuted).
		Background(BgOverlay)

	SearchPrompt = lipgloss.NewStyle().
		Background(BgOverlay).
		Foreground(Accent).
		Bold(true)

	StatusOk = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Good)

	StatusErr = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Bad).
		Bold(true)

	StatusWarn = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Warn).
		Bold(true)

	StatusHint = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(TextMuted)

	FooterKey = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Accent).
		Bold(true)

	FooterLabel = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(TextMuted)

	EmptyTitle = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(TextSubtle)

	EmptyHint = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(TextMuted)

	DialogTitle = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Text).
		Bold(true)

	DialogContent = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Text)

	DialogBox = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(BorderFocus).
		Background(BgSurface)

	ButtonActive = lipgloss.NewStyle().
		Foreground(BgBase).
		Background(Accent).
		Bold(true)

	ButtonNormal = lipgloss.NewStyle().
		Foreground(TextSubtle)
}
