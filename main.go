package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/toolkitbox/toolkitbox/internal/config"
	"github.com/toolkitbox/toolkitbox/internal/scanner"
	"github.com/toolkitbox/toolkitbox/internal/ui/styles"
)

// Tab represents the main navigation tabs
type Tab int

const (
	TabTools Tab = iota
	TabMCPs
	TabSkills
)

// Model represents the main application state
type Model struct {
	// Navigation
	ActiveTab  Tab
	Tools      []config.Tool
	MCPServers []config.MCPServer
	Skills     []config.Skill

	// Selection
	SelectedTool  int
	SelectedMCP   int
	SelectedSkill int

	// Search/Filter
	SearchQuery string
	IsSearching bool

	// UI State
	IsLoading     bool
	ShowHelp      bool
	ShowConfirm   bool
	ConfirmAction string
	ConfirmTarget string
	ErrorMessage  string

	// Scanner
	Scanner *scanner.Scanner

	// Viewport for lists
	viewport viewport.Model
	width    int
	height   int
}

// NewModel creates a new application model
func NewModel() *Model {
	styles.Init()
	return &Model{
		ActiveTab:     TabTools,
		SelectedTool:  0,
		SelectedMCP:   0,
		SelectedSkill: 0,
		SearchQuery:   "",
		IsSearching:   false,
		IsLoading:     true,
		ShowHelp:      false,
		ShowConfirm:   false,
		Scanner:       scanner.New(),
	}
}

// Init initializes the model
func (m *Model) Init() tea.Cmd {
	return m.scanAll()
}

// scanAll scans all tools and their configurations
func (m *Model) scanAll() tea.Cmd {
	return func() tea.Msg {
		if err := m.Scanner.ScanAll(); err != nil {
			return ErrorMsg{Err: err}
		}
		return ScanCompleteMsg{
			Tools:      m.Scanner.GetTools(),
			MCPServers: m.Scanner.MCPServers,
			Skills:     m.Scanner.Skills,
		}
	}
}

// Update handles messages and updates the model
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case ScanCompleteMsg:
		m.Tools = msg.Tools
		m.MCPServers = msg.MCPServers
		m.Skills = msg.Skills
		m.IsLoading = false
		return m, nil

	case ErrorMsg:
		m.ErrorMessage = msg.Err.Error()
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			if m.ShowConfirm {
				m.ShowConfirm = false
				return m, nil
			}
			return m, tea.Quit

		case "?":
			m.ShowHelp = !m.ShowHelp

		case "/":
			m.IsSearching = !m.IsSearching
			m.SearchQuery = ""

		case "r":
			m.IsLoading = true
			return m, m.scanAll()

		case "t":
			m.ActiveTab = TabTools
			m.SelectedTool = 0

		case "m":
			m.ActiveTab = TabMCPs
			m.SelectedMCP = 0

		case "s":
			m.ActiveTab = TabSkills
			m.SelectedSkill = 0

		case "g":
			switch m.ActiveTab {
			case TabTools:
				m.SelectedTool = 0
			case TabMCPs:
				m.SelectedMCP = 0
			case TabSkills:
				m.SelectedSkill = 0
			}

		case "G":
			switch m.ActiveTab {
			case TabTools:
				m.SelectedTool = len(m.getFilteredTools()) - 1
			case TabMCPs:
				m.SelectedMCP = len(m.getFilteredMCPs()) - 1
			case TabSkills:
				m.SelectedSkill = len(m.getFilteredSkills()) - 1
			}

		case "up", "k":
			m.moveSelection(-1)

		case "down", "j":
			m.moveSelection(1)

		case " ":
			if m.ShowConfirm {
				return m.performToggle()
			}
			return m.showConfirmDialog()

		case "y", "Y":
			if m.ShowConfirm {
				newModel, _ := m.performToggle()
				m = newModel.(*Model)
				m.ShowConfirm = false
				return m, nil
			}

		case "n", "N", "escape":
			if m.ShowConfirm {
				m.ShowConfirm = false
			}
			if m.IsSearching {
				m.IsSearching = false
				m.SearchQuery = ""
			}

		case "a":
			if m.ActiveTab == TabMCPs {
				return m.toggleAllMCPs()
			}
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	}

	return m, nil
}

// moveSelection moves the selection up or down
func (m *Model) moveSelection(delta int) {
	switch m.ActiveTab {
	case TabTools:
		max := len(m.getFilteredTools())
		if max > 0 {
			m.SelectedTool = clamp(m.SelectedTool+delta, 0, max-1)
		}
	case TabMCPs:
		max := len(m.getFilteredMCPs())
		if max > 0 {
			m.SelectedMCP = clamp(m.SelectedMCP+delta, 0, max-1)
		}
	case TabSkills:
		max := len(m.getFilteredSkills())
		if max > 0 {
			m.SelectedSkill = clamp(m.SelectedSkill+delta, 0, max-1)
		}
	}
}

// getFilteredTools returns tools filtered by search
func (m *Model) getFilteredTools() []config.Tool {
	if m.SearchQuery == "" {
		return m.Tools
	}
	query := strings.ToLower(m.SearchQuery)
	return filter(m.Tools, func(t config.Tool) bool {
		return strings.Contains(strings.ToLower(t.Name), query) ||
			strings.Contains(strings.ToLower(t.DisplayName), query)
	})
}

// getFilteredMCPs returns MCPs filtered by search
func (m *Model) getFilteredMCPs() []config.MCPServer {
	mcps := m.MCPServers
	if m.SearchQuery != "" {
		query := strings.ToLower(m.SearchQuery)
		mcps = filter(mcps, func(mcp config.MCPServer) bool {
			return strings.Contains(strings.ToLower(mcp.Name), query) ||
				strings.Contains(strings.ToLower(mcp.Tool), query)
		})
	}
	return mcps
}

// getFilteredSkills returns skills filtered by search
func (m *Model) getFilteredSkills() []config.Skill {
	skills := m.Skills
	if m.SearchQuery != "" {
		query := strings.ToLower(m.SearchQuery)
		skills = filter(skills, func(sk config.Skill) bool {
			return strings.Contains(strings.ToLower(sk.Name), query) ||
				strings.Contains(strings.ToLower(sk.Tool), query) ||
				strings.Contains(strings.ToLower(sk.Description), query)
		})
	}
	return skills
}

// showConfirmDialog shows a confirmation dialog
func (m *Model) showConfirmDialog() (tea.Model, tea.Cmd) {
	switch m.ActiveTab {
	case TabTools:
		m.ShowConfirm = true
		m.ConfirmAction = "tool"
		m.ConfirmTarget = m.Tools[m.SelectedTool].Name
	case TabMCPs:
		mcps := m.getFilteredMCPs()
		if len(mcps) > 0 {
			m.ShowConfirm = true
			m.ConfirmAction = "mcp"
			m.ConfirmTarget = mcps[m.SelectedMCP].Name
		}
	case TabSkills:
		skills := m.getFilteredSkills()
		if len(skills) > 0 {
			m.ShowConfirm = true
			m.ConfirmAction = "skill"
			m.ConfirmTarget = skills[m.SelectedSkill].Name
		}
	}
	return m, nil
}

// performToggle performs the toggle action
func (m *Model) performToggle() (tea.Model, tea.Cmd) {
	switch m.ActiveTab {
	case TabMCPs:
		mcps := m.getFilteredMCPs()
		if len(mcps) > 0 && m.SelectedMCP < len(mcps) {
			mcp := mcps[m.SelectedMCP]
			newEnabled := !mcp.Enabled
			if err := m.Scanner.ToggleMCPServer(mcp.Tool, mcp.Name, newEnabled); err == nil {
				mcp.Enabled = newEnabled
			}
		}
	}
	return m, nil
}

// toggleAllMCPs toggles all MCP servers
func (m *Model) toggleAllMCPs() (tea.Model, tea.Cmd) {
	mcps := m.getFilteredMCPs()
	if len(mcps) == 0 {
		return m, nil
	}

	// Toggle to enabled if any are disabled
	anyDisabled := false
	for _, mcp := range mcps {
		if !mcp.Enabled {
			anyDisabled = true
			break
		}
	}

	for _, mcp := range mcps {
		m.Scanner.ToggleMCPServer(mcp.Tool, mcp.Name, anyDisabled)
		mcp.Enabled = anyDisabled
	}

	return m, nil
}

// View renders the application
func (m *Model) View() string {
	if m.IsLoading {
		return styles.AppStyle.Render(loadingView())
	}

	if m.ShowHelp {
		return styles.AppStyle.Render(helpView())
	}

	if m.ShowConfirm {
		return styles.AppStyle.Render(confirmView(m))
	}

	var content string

	switch m.ActiveTab {
	case TabTools:
		content = m.renderToolsView()
	case TabMCPs:
		content = m.renderMCPsView()
	case TabSkills:
		content = m.renderSkillsView()
	}

	header := m.renderHeader()
	footer := m.renderFooter()

	return lipgloss.JoinVertical(
		lipgloss.Top,
		header,
		content,
		footer,
	)
}

// renderHeader renders the header with tabs
func (m *Model) renderHeader() string {
	tabs := []string{
		fmt.Sprintf("Tools (%d)", len(m.Tools)),
		fmt.Sprintf("MCPs (%d)", len(m.MCPServers)),
		fmt.Sprintf("Skills (%d)", len(m.Skills)),
	}

	var tabItems []string
	for i, tab := range tabs {
		if Tab(i) == m.ActiveTab {
			tabItems = append(tabItems, styles.TabActive.Render(tab))
		} else {
			tabItems = append(tabItems, styles.TabNormal.Render(tab))
		}
	}

	return styles.TabContainer.Render(
		lipgloss.JoinHorizontal(
			lipgloss.Top,
			tabItems...,
		),
	) + "\n"
}

// renderFooter renders the footer with keyboard hints
func (m *Model) renderFooter() string {
	hints := []string{
		styles.HelpKey.Render("↑↓") + styles.HelpText.Render("Navigate"),
		styles.HelpKey.Render("Space") + styles.HelpText.Render("Toggle"),
		styles.HelpKey.Render("/") + styles.HelpText.Render("Search"),
		styles.HelpKey.Render("r") + styles.HelpText.Render("Refresh"),
		styles.HelpKey.Render("q") + styles.HelpText.Render("Quit"),
		styles.HelpKey.Render("?") + styles.HelpText.Render("Help"),
	}

	return styles.FooterStyle.Render(
		lipgloss.JoinHorizontal(
			lipgloss.Top,
			hints...,
		),
	)
}

// renderToolsView renders the tools list
func (m *Model) renderToolsView() string {
	tools := m.getFilteredTools()

	var items []string
	items = append(items, styles.ListTitle.Render("AI Coding Tools"))

	for i, tool := range tools {
		row := m.renderToolRow(tool, i == m.SelectedTool)
		items = append(items, row)
	}

	if len(tools) == 0 {
		items = append(items, styles.ListItem.Render(
			lipgloss.NewStyle().Foreground(styles.TextMuted).Render("No tools found"),
		))
	}

	return styles.ListContainer.Render(
		lipgloss.JoinVertical(
			lipgloss.Top,
			items...,
		),
	)
}

// renderToolRow renders a single tool row
func (m *Model) renderToolRow(tool config.Tool, selected bool) string {
	style := styles.ListItem
	if selected {
		style = styles.ListItemActive
	}

	mcpStatus := fmt.Sprintf("MCP: %d/%d", tool.EnabledMCPCount, len(tool.MCPServers))
	skillStatus := fmt.Sprintf("Skills: %d", len(tool.Skills))

	status := lipgloss.JoinHorizontal(
		lipgloss.Left,
		styles.StatusDot.Copy().Foreground(styles.StatusIdle).Render("●"),
		styles.StatusIndicator.Render(mcpStatus),
		"  ",
		styles.StatusDot.Copy().Foreground(styles.StatusIdle).Render("●"),
		styles.StatusIndicator.Render(skillStatus),
	)

	return style.Render(
		lipgloss.JoinVertical(
			lipgloss.Top,
			lipgloss.JoinHorizontal(
				lipgloss.Left,
				lipgloss.NewStyle().Bold(true).Render(tool.DisplayName),
			),
			status,
		),
	)
}

// renderMCPsView renders the MCP servers list
func (m *Model) renderMCPsView() string {
	mcps := m.getFilteredMCPs()

	var items []string
	items = append(items, styles.ListTitle.Render("MCP Servers"))

	for i, mcp := range mcps {
		row := m.renderMcpRow(mcp, i == m.SelectedMCP)
		items = append(items, row)
	}

	if len(mcps) == 0 {
		items = append(items, styles.ListItem.Render(
			lipgloss.NewStyle().Foreground(styles.TextMuted).Render("No MCP servers configured"),
		))
	}

	return styles.ListContainer.Render(
		lipgloss.JoinVertical(
			lipgloss.Top,
			items...,
		),
	)
}

// renderMcpRow renders a single MCP row
func (m *Model) renderMcpRow(mcp config.MCPServer, selected bool) string {
	style := styles.ListItem
	if selected {
		style = styles.ListItemActive
	}

	statusColor := styles.StatusDisabled
	statusIcon := "○"
	if mcp.Enabled {
		statusColor = styles.StatusEnabled
		statusIcon = "●"
	}

	return style.Render(
		lipgloss.JoinHorizontal(
			lipgloss.Left,
			styles.StatusDot.Copy().Foreground(statusColor).Render(statusIcon),
			" ",
			lipgloss.NewStyle().Bold(true).Render(mcp.Name),
			lipgloss.NewStyle().Foreground(styles.TextMuted).Render(" ("+mcp.Tool+")"),
		),
	)
}

// renderSkillsView renders the skills list
func (m *Model) renderSkillsView() string {
	skills := m.getFilteredSkills()

	var items []string
	items = append(items, styles.ListTitle.Render("Skills"))

	for i, sk := range skills {
		row := m.renderSkillRow(sk, i == m.SelectedSkill)
		items = append(items, row)
	}

	if len(skills) == 0 {
		items = append(items, styles.ListItem.Render(
			lipgloss.NewStyle().Foreground(styles.TextMuted).Render("No skills installed"),
		))
	}

	return styles.ListContainer.Render(
		lipgloss.JoinVertical(
			lipgloss.Top,
			items...,
		),
	)
}

// renderSkillRow renders a single skill row
func (m *Model) renderSkillRow(sk config.Skill, selected bool) string {
	style := styles.ListItem
	if selected {
		style = styles.ListItemActive
	}

	desc := sk.Description
	if desc == "" {
		desc = "No description"
	}

	return style.Render(
		lipgloss.JoinVertical(
			lipgloss.Top,
			lipgloss.JoinHorizontal(
				lipgloss.Left,
				styles.StatusDot.Copy().Foreground(styles.StatusEnabled).Render("●"),
				" ",
				lipgloss.NewStyle().Bold(true).Render(sk.Name),
				lipgloss.NewStyle().Foreground(styles.TextMuted).Render(" ("+sk.Tool+")"),
			),
			lipgloss.NewStyle().Foreground(styles.TextSecondary).Render(desc),
		),
	)
}

// Messages
type (
	ScanCompleteMsg struct {
		Tools      []config.Tool
		MCPServers []config.MCPServer
		Skills     []config.Skill
	}
	ErrorMsg struct {
		Err error
	}
)

// Helper functions
func clamp(v, min, max int) int {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func filter[T any](items []T, fn func(T) bool) []T {
	result := make([]T, 0)
	for _, item := range items {
		if fn(item) {
			result = append(result, item)
		}
	}
	return result
}

func loadingView() string {
	return lipgloss.Place(
		40, 10,
		lipgloss.Center, lipgloss.Center,
		styles.HeaderStyle.Render("Loading..."),
	)
}

func helpView() string {
	helpItems := []string{
		"Keyboard Shortcuts",
		"",
		"Navigation",
		"  ↑/↓ or j/k    Navigate list",
		"  g/G           Jump to top/bottom",
		"  t/m/s         Switch tabs (Tools/MCPs/Skills)",
		"",
		"Actions",
		"  Space         Toggle MCP/skill (confirm with Y)",
		"  a             Toggle all MCPs",
		"  r             Refresh all",
		"",
		"Search",
		"  /             Toggle search",
		"  type          Filter list",
		"  escape        Clear search",
		"",
		"Other",
		"  ?             Toggle this help",
		"  q             Quit",
		"  ctrl+c        Quit",
	}

	return styles.DialogBox.Width(60).Render(
		lipgloss.JoinVertical(
			lipgloss.Center,
			styles.DialogTitle.Render("Help"),
			styles.DialogContent.Render(
				lipgloss.JoinVertical(
					lipgloss.Top,
					helpItems...,
				),
			),
		),
	)
}

func confirmView(m *Model) string {
	var target string
	switch m.ActiveTab {
	case TabTools:
		if len(m.Tools) > 0 {
			target = m.Tools[m.SelectedTool].DisplayName
		}
	case TabMCPs:
		mcps := m.getFilteredMCPs()
		if len(mcps) > 0 {
			target = mcps[m.SelectedMCP].Name
		}
	case TabSkills:
		skills := m.getFilteredSkills()
		if len(skills) > 0 {
			target = skills[m.SelectedSkill].Name
		}
	}

	msg := fmt.Sprintf("Toggle %s?", target)

	return styles.DialogBox.Width(50).Render(
		lipgloss.JoinVertical(
			lipgloss.Center,
			styles.DialogTitle.Render("Confirm"),
			styles.DialogContent.Render(msg),
			lipgloss.JoinHorizontal(
				lipgloss.Center,
				styles.ButtonActive.Render(" Y "),
				styles.ButtonNormal.Render(" N "),
			),
		),
	)
}

func main() {
	p := tea.NewProgram(NewModel())
	if _, err := p.Run(); err != nil {
		fmt.Printf("Error: %v\n", err)
	}
}
