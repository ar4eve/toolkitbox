package styles

import (
	"github.com/charmbracelet/lipgloss"
)

var (
	// Primary brand colors - elegant teal/mint palette
	Primary   = lipgloss.Color("#00D9C0") // Bright teal
	Secondary = lipgloss.Color("#2DD4BF") // Soft teal
	Accent    = lipgloss.Color("#A78BFA") // Soft purple

	// Status colors - distinct from agent-deck
	StatusRunning  = lipgloss.Color("#22C55E") // Green
	StatusWaiting  = lipgloss.Color("#FBBF24") // Amber
	StatusIdle     = lipgloss.Color("#6B7280") // Gray
	StatusError    = lipgloss.Color("#EF4444") // Red
	StatusEnabled  = lipgloss.Color("#22C55E") // Green
	StatusDisabled = lipgloss.Color("#6B7280") // Gray

	// Background colors - deep dark theme
	BgPrimary   = lipgloss.Color("#0F172A") // Slate 900
	BgSecondary = lipgloss.Color("#1E293B") // Slate 800
	BgTertiary  = lipgloss.Color("#334155") // Slate 700
	BgHighlight = lipgloss.Color("#475569") // Slate 600

	// Text colors
	TextPrimary      = lipgloss.Color("#F8FAFC") // Slate 50
	TextSecondary    = lipgloss.Color("#94A3B8") // Slate 400
	TextMuted        = lipgloss.Color("#64748B") // Slate 500
	TextMutedVal     = lipgloss.Color("#64748B") // Slate 500
	TextSecondaryVal = lipgloss.Color("#94A3B8") // Slate 400

	// Border colors
	BorderDefault = lipgloss.Color("#334155") // Slate 700
	BorderActive  = lipgloss.Color("#00D9C0") // Primary teal
)

var (
	// Main app styles
	AppStyle    lipgloss.Style
	HeaderStyle lipgloss.Style
	FooterStyle lipgloss.Style

	// Tab styles
	TabNormal    lipgloss.Style
	TabActive    lipgloss.Style
	TabContainer lipgloss.Style

	// List styles
	ListTitle      lipgloss.Style
	ListItem       lipgloss.Style
	ListItemActive lipgloss.Style
	ListContainer  lipgloss.Style

	// Status indicator styles
	StatusDot       lipgloss.Style
	StatusIndicator lipgloss.Style

	// Help text styles
	HelpKey     lipgloss.Style
	HelpText    lipgloss.Style
	HelpDivider lipgloss.Style

	// Button styles
	ButtonNormal lipgloss.Style
	ButtonActive lipgloss.Style

	// Dialog styles
	DialogTitle   lipgloss.Style
	DialogContent lipgloss.Style
	DialogBox     lipgloss.Style

	// Search styles
	SearchField       lipgloss.Style
	SearchPlaceholder lipgloss.Style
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

	// Tab styles - unique geometric design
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

	// List styles - cleaner look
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
		BorderForeground(BorderDefault).
		Padding(0)

	// Status indicators - unique shapes
	StatusDot = lipgloss.NewStyle().
		Foreground(StatusIdle)

	StatusIndicator = lipgloss.NewStyle().
		Foreground(TextSecondary)

	// Help text styles
	HelpKey = lipgloss.NewStyle().
		Foreground(Accent).
		Bold(true).
		MarginRight(1)

	HelpText = lipgloss.NewStyle().
		Foreground(TextMuted)

	HelpDivider = lipgloss.NewStyle().
		Foreground(BorderDefault).
		Margin(0, 1)

	// Button styles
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

	// Dialog styles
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

	// Search styles
	SearchField = lipgloss.NewStyle().
		Foreground(TextPrimary).
		Background(BgTertiary).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(BorderDefault).
		Padding(0, 1).
		Width(30)

	SearchPlaceholder = lipgloss.NewStyle().
		Foreground(TextMuted).
		Background(BgTertiary).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(BorderDefault).
		Padding(0, 1).
		Width(30)
}

// StatusDot returns styled status indicator (unique diamond shape)
func StatusDotString(status string) string {
	switch status {
	case "running":
		return "◆"
	case "waiting":
		return "◇"
	case "idle":
		return "○"
	case "error":
		return "✕"
	case "enabled":
		return "●"
	case "disabled":
		return "○"
	default:
		return "○"
	}
}

func StatusColor(status string) lipgloss.Color {
	switch status {
	case "running", "enabled":
		return StatusRunning
	case "waiting":
		return StatusWaiting
	case "error":
		return StatusError
	default:
		return StatusIdle
	}
}
