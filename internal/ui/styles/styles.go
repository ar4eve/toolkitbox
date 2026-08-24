package styles

import (
	"github.com/charmbracelet/lipgloss"
)

var (
	Primary   = lipgloss.Color("#00D9C0")
	Secondary = lipgloss.Color("#2DD4BF")
	Accent    = lipgloss.Color("#A78BFA")

	StatusRunning  = lipgloss.Color("#22C55E")
	StatusWaiting  = lipgloss.Color("#FBBF24")
	StatusIdle     = lipgloss.Color("#6B7280")
	StatusError    = lipgloss.Color("#EF4444")
	StatusEnabled  = lipgloss.Color("#22C55E")
	StatusDisabled = lipgloss.Color("#6B7280")

	BgPrimary   = lipgloss.Color("#0F172A")
	BgSecondary = lipgloss.Color("#1E293B")
	BgTertiary  = lipgloss.Color("#334155")
	BgHighlight = lipgloss.Color("#475569")

	TextPrimary   = lipgloss.Color("#F8FAFC")
	TextSecondary = lipgloss.Color("#94A3B8")
	TextMuted     = lipgloss.Color("#64748B")

	BorderDefault = lipgloss.Color("#334155")
	BorderActive  = lipgloss.Color("#00D9C0")
)

var (
	AppStyle    lipgloss.Style
	HeaderStyle lipgloss.Style
	FooterStyle lipgloss.Style

	TabNormal    lipgloss.Style
	TabActive    lipgloss.Style
	TabContainer lipgloss.Style

	ListTitle      lipgloss.Style
	ListItem       lipgloss.Style
	ListItemActive lipgloss.Style
	ListContainer  lipgloss.Style

	StatusDot       lipgloss.Style
	StatusIndicator lipgloss.Style

	HelpKey  lipgloss.Style
	HelpText lipgloss.Style

	ButtonNormal lipgloss.Style
	ButtonActive lipgloss.Style

	DialogTitle   lipgloss.Style
	DialogContent lipgloss.Style
	DialogBox     lipgloss.Style

	SearchBar       lipgloss.Style
	SearchPrompt    lipgloss.Style
	StatusBar       lipgloss.Style
	StatusInfoText  lipgloss.Style
	StatusErrorText lipgloss.Style
	BadgeDrift      lipgloss.Style
	BadgeError      lipgloss.Style
)

func Init() {
	AppStyle = lipgloss.NewStyle().
		Background(BgPrimary).
		Foreground(TextPrimary)

	HeaderStyle = lipgloss.NewStyle().
		Foreground(Primary).
		Bold(true).
		Padding(0, 1)

	FooterStyle = lipgloss.NewStyle().
		Foreground(TextMuted).
		Background(BgSecondary).
		Padding(0, 1)

	TabNormal = lipgloss.NewStyle().
		Foreground(TextSecondary).
		Padding(0, 2, 1, 2)

	TabActive = lipgloss.NewStyle().
		Foreground(BgPrimary).
		Background(Primary).
		Bold(true).
		Padding(0, 2, 1, 2).
		Margin(0, 1)

	TabContainer = lipgloss.NewStyle().
		Background(BgSecondary).
		Padding(0, 0, 1, 0)

	ListTitle = lipgloss.NewStyle().
		Foreground(Primary).
		Bold(true).
		Padding(0, 2, 1, 0)

	ListItem = lipgloss.NewStyle().
		Foreground(TextPrimary).
		Padding(0, 2)

	ListItemActive = lipgloss.NewStyle().
		Foreground(BgPrimary).
		Background(Primary).
		Bold(true).
		Padding(0, 2)

	ListContainer = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(BorderDefault)

	StatusDot = lipgloss.NewStyle().
		Foreground(StatusIdle)

	StatusIndicator = lipgloss.NewStyle().
		Foreground(TextSecondary)

	HelpKey = lipgloss.NewStyle().
		Foreground(Accent).
		Bold(true).
		MarginRight(1)

	HelpText = lipgloss.NewStyle().
		Foreground(TextMuted)

	ButtonNormal = lipgloss.NewStyle().
		Foreground(TextSecondary).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(BorderDefault).
		Padding(0, 2)

	ButtonActive = lipgloss.NewStyle().
		Foreground(BgPrimary).
		Background(Primary).
		Bold(true).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(Primary).
		Padding(0, 2)

	DialogTitle = lipgloss.NewStyle().
		Foreground(Primary).
		Bold(true).
		Padding(1, 2).
		Width(60).
		Align(lipgloss.Center).
		Background(BgSecondary)

	DialogContent = lipgloss.NewStyle().
		Foreground(TextPrimary).
		Padding(1, 2).
		Width(60)

	DialogBox = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(Primary).
		Background(BgPrimary)

	SearchBar = lipgloss.NewStyle().
		Foreground(TextPrimary).
		Background(BgTertiary).
		Padding(0, 1)

	SearchPrompt = lipgloss.NewStyle().
		Foreground(Primary).
		Bold(true)

	StatusBar = lipgloss.NewStyle().
		Padding(0, 2)

	StatusInfoText = lipgloss.NewStyle().
		Foreground(StatusEnabled)

	StatusErrorText = lipgloss.NewStyle().
		Foreground(StatusError).
		Bold(true)

	BadgeDrift = lipgloss.NewStyle().
		Foreground(StatusWaiting).
		Bold(true)

	BadgeError = lipgloss.NewStyle().
		Foreground(StatusError)
}
