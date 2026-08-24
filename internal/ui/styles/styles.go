package styles

import "github.com/charmbracelet/lipgloss"

// Palette: deep slate base, teal accent, semantic status colors.
var (
	Accent = lipgloss.Color("#2DD4BF")

	BgBase    = lipgloss.Color("#0B1220")
	BgSurface = lipgloss.Color("#151F31")
	BgOverlay = lipgloss.Color("#1E293B")

	Text       = lipgloss.Color("#E2E8F0")
	TextSubtle = lipgloss.Color("#94A3B8")
	TextMuted  = lipgloss.Color("#5B6B84")

	Border      = lipgloss.Color("#243149")
	BorderFocus = lipgloss.Color("#2DD4BF")

	Good = lipgloss.Color("#4ADE80")
	Warn = lipgloss.Color("#FBBF24")
	Bad  = lipgloss.Color("#F87171")
)

var (
	AppStyle     lipgloss.Style
	AppTitle     lipgloss.Style
	HeaderTotals lipgloss.Style

	TabActive   lipgloss.Style
	TabInactive lipgloss.Style

	Panel      lipgloss.Style
	PanelTitle lipgloss.Style
	PanelMeta  lipgloss.Style

	RowName    lipgloss.Style
	RowNameDim lipgloss.Style
	RowDetail  lipgloss.Style
	RowDim     lipgloss.Style
	SelRow     lipgloss.Style

	DotOn     lipgloss.Style
	DotOff    lipgloss.Style
	CountGood lipgloss.Style
	CountPart lipgloss.Style

	BadgeDrift lipgloss.Style
	BadgeError lipgloss.Style
	TagOff     lipgloss.Style

	SearchBar    lipgloss.Style
	SearchPrompt lipgloss.Style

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

func Init() {
	AppStyle = lipgloss.NewStyle().
		Background(BgBase).
		Foreground(Text)

	AppTitle = lipgloss.NewStyle().
		Foreground(Accent).
		Bold(true)

	HeaderTotals = lipgloss.NewStyle().
		Foreground(TextMuted)

	TabActive = lipgloss.NewStyle().
		Foreground(BgBase).
		Background(Accent).
		Bold(true)

	TabInactive = lipgloss.NewStyle().
		Foreground(TextSubtle)

	Panel = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(Border)

	PanelTitle = lipgloss.NewStyle().
		Foreground(Accent).
		Bold(true)

	PanelMeta = lipgloss.NewStyle().
		Foreground(TextMuted)

	RowName = lipgloss.NewStyle().
		Foreground(Text).
		Bold(true)

	RowNameDim = lipgloss.NewStyle().
		Foreground(TextMuted)

	RowDetail = lipgloss.NewStyle().
		Foreground(TextSubtle)

	RowDim = lipgloss.NewStyle().
		Foreground(TextMuted)

	SelRow = lipgloss.NewStyle().
		Foreground(BgBase).
		Background(Accent).
		Bold(true)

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

	SearchPrompt = lipgloss.NewStyle().
		Foreground(Accent).
		Bold(true)

	StatusOk = lipgloss.NewStyle().
		Foreground(Good)

	StatusErr = lipgloss.NewStyle().
		Foreground(Bad).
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
		Foreground(Accent).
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
