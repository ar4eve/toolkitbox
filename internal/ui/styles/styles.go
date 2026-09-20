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
	SetDark(dark)
}

// SetDark applies the dark (true) or light (false) palette and rebuilds
// every style. NO_COLOR / TERM=dumb always wins (monochrome).
func SetDark(dark bool) {
	darkMode = dark
	// Reset to the dark defaults first so SetDark is idempotent: it may
	// run more than once per process (Init, background-color updates)
	// and branches below must not compound across calls.
	Accent = lipgloss.Color("#2DD4BF")
	BgBase = lipgloss.Color("#0A101D")
	BgSurface = lipgloss.Color("#131C30")
	BgOverlay = lipgloss.Color("#1E2A44")
	Text = lipgloss.Color("#E8EEF7")
	TextSubtle = lipgloss.Color("#9AA8C0")
	TextMuted = lipgloss.Color("#5F6E89")
	Border = lipgloss.Color("#2C3E5E")
	BorderFocus = lipgloss.Color("#2DD4BF")
	Good = lipgloss.Color("#4ADE80")
	Warn = lipgloss.Color("#FBBF24")
	Bad = lipgloss.Color("#F87171")
	// NO_COLOR / TERM=dumb: disable palette, render monochrome (WCAG + piped).
	// v2 expresses "no color" as lipgloss.NoColor, not an empty string.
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
	} else if !darkMode {
		// Light-background adapt: panels stay white cards on a soft
		// gray canvas so the layered-surface system survives.
		BgBase = lipgloss.Color("#E8EDF4")
		BgSurface = lipgloss.Color("#FFFFFF")
		BgOverlay = lipgloss.Color("#DCE4EF")
		Text = lipgloss.Color("#0F172A")
		TextSubtle = lipgloss.Color("#3B4A63")
		TextMuted = lipgloss.Color("#64748B")
		Border = lipgloss.Color("#C3CEDD")
		BorderFocus = lipgloss.Color("#0F766E")
		Accent = lipgloss.Color("#0F766E")
	}
	buildStyles()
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
		Foreground(Accent).
		Bold(true)

	LogoBadge = lipgloss.NewStyle().
		Foreground(BgBase).
		Background(Accent).
		Bold(true)

	HeaderTotals = lipgloss.NewStyle().
		Foreground(TextMuted)

	HeaderNum = lipgloss.NewStyle().
		Foreground(Text).
		Bold(true)

	HeaderGood = lipgloss.NewStyle().
		Foreground(Good).
		Bold(true)

	HeaderWarn = lipgloss.NewStyle().
		Foreground(Warn).
		Bold(true)

	TabActive = lipgloss.NewStyle().
		Foreground(Text).
		Bold(true)

	// TabActiveCount lights the active tab's count in the brand
	// accent: the eye lands on "where am I + how much" with no
	// solid blocks (borderless chrome reads modern, not legacy).
	TabActiveCount = lipgloss.NewStyle().
		Foreground(Accent).
		Bold(true)

	TabInactive = lipgloss.NewStyle().
		Foreground(TextSubtle)

	TabCount = lipgloss.NewStyle().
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
		Foreground(Text).
		Bold(true)

	PanelMeta = lipgloss.NewStyle().
		Foreground(TextMuted)

	TableHeader = lipgloss.NewStyle().
		Foreground(TextMuted)

	RowName = lipgloss.NewStyle().
		Foreground(Text).
		Bold(true)

	RowNameDim = lipgloss.NewStyle().
		Foreground(TextSubtle)

	RowDetail = lipgloss.NewStyle().
		Foreground(TextSubtle)

	RowDim = lipgloss.NewStyle().
		Foreground(TextMuted)

	SelRow = lipgloss.NewStyle().
		Foreground(BgBase).
		Background(Accent).
		Bold(true)

	// DetailKey is deliberately quiet (subtle, not teal): detail
	// panes show a key on nearly every line, and an accent on each
	// one floods the pane. Values carry the brightness instead.
	DetailKey = lipgloss.NewStyle().
		Foreground(TextSubtle)

	SectionHead = lipgloss.NewStyle().
		Foreground(Text).
		Bold(true)

	Rule = lipgloss.NewStyle().
		Foreground(Border)

	DotOn = lipgloss.NewStyle().
		Foreground(Good)

	DotOff = lipgloss.NewStyle().
		Foreground(TextMuted)

	CountGood = lipgloss.NewStyle().
		Foreground(Good)

	CountPart = lipgloss.NewStyle().
		Foreground(TextSubtle)

	BadgeDrift = lipgloss.NewStyle().
		Foreground(Warn).
		Bold(true)

	BadgeError = lipgloss.NewStyle().
		Foreground(Bad)

	TagOff = lipgloss.NewStyle().
		Foreground(TextMuted)

	SearchBar = lipgloss.NewStyle().
		Background(BgOverlay)

	SearchCount = lipgloss.NewStyle().
		Foreground(TextMuted).
		Background(BgOverlay)

	SearchPrompt = lipgloss.NewStyle().
		Foreground(Accent).
		Bold(true)

	StatusOk = lipgloss.NewStyle().
		Foreground(Good)

	StatusErr = lipgloss.NewStyle().
		Foreground(Bad).
		Bold(true)

	StatusWarn = lipgloss.NewStyle().
		Foreground(Warn).
		Bold(true)

	StatusHint = lipgloss.NewStyle().
		Foreground(TextMuted)

	FooterKey = lipgloss.NewStyle().
		Foreground(Accent).
		Bold(true)

	FooterLabel = lipgloss.NewStyle().
		Foreground(TextMuted)

	EmptyTitle = lipgloss.NewStyle().
		Foreground(TextSubtle)

	EmptyHint = lipgloss.NewStyle().
		Foreground(TextMuted)

	DialogTitle = lipgloss.NewStyle().
		Foreground(Text).
		Bold(true)

	DialogContent = lipgloss.NewStyle().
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
