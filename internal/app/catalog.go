package app

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/ar4eve/toolkitbox/internal/scanner"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

var catalogSourcesOrder = []string{"all", "mcp-registry", "skills.sh", "links"}

type catalogDoneMsg struct {
	query   string
	source  string
	results []scanner.CatalogResult
	err     string
}

type urlOpenDoneMsg struct{ err error }

func catalogSourceLabel(source string) string {
	switch source {
	case "mcp-registry":
		return "MCP Registry"
	case "skills.sh":
		return "skills.sh"
	case "links":
		return "Links"
	default:
		return "All"
	}
}

func (m *Model) ensureCatalogInput() {
	if m.catalogInputInit {
		return
	}
	input := textinput.New()
	input.Prompt = "Search: "
	input.Placeholder = "query MCP Registry and skills.sh…"
	input.SetStyles(searchFieldStyles())
	m.catalogInput = input
	m.catalogInputInit = true
}

// openCatalog opens unified search across the built-in catalog providers and
// external directory links. Searching is explicit (Enter); nothing runs until
// then, and results are cached on disk with a TTL.
func (m *Model) openCatalog() tea.Cmd {
	m.ensureCatalogInput()
	m.showCatalog = true
	m.catalogSource = "all"
	m.catalogQuery = ""
	m.catalogSearched = ""
	m.catalogResults = nil
	m.catalogItems = nil
	m.catalogSel = 0
	m.catalogLoading = false
	m.catalogInput.SetValue("")
	m.openOverlay(overlayCatalog)
	return m.catalogInput.Focus()
}

func (m *Model) setCatalogSource(source string) {
	m.catalogSource = source
	m.catalogSel = 0
	m.catalogSearched = ""
	m.catalogResults = nil
	m.catalogItems = nil
	m.catalogLoading = false
}

func (m *Model) cycleCatalogSource(delta int) {
	cur := 0
	for i, s := range catalogSourcesOrder {
		if s == m.catalogSource {
			cur = i
			break
		}
	}
	cur = (cur + delta + len(catalogSourcesOrder)) % len(catalogSourcesOrder)
	m.setCatalogSource(catalogSourcesOrder[cur])
	if m.catalogSource == "links" {
		m.catalogInput.Blur()
		return
	}
	_ = m.catalogInput.Focus()
}

func (m *Model) startCatalogSearch(force bool) tea.Cmd {
	if m.catalogSource == "links" {
		return nil
	}
	m.catalogSearched = m.catalogQuery
	m.catalogResults = nil
	m.catalogItems = nil
	m.catalogSel = 0
	m.catalogLoading = true
	home := m.sc.Home()
	query := m.catalogQuery
	source := m.catalogSource
	return tea.Batch(func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		out, err := scanner.SearchCatalogs(ctx, home, query, source, 12, force)
		if err != nil {
			return catalogDoneMsg{query: query, source: source, err: err.Error()}
		}
		return catalogDoneMsg{query: query, source: source, results: out.Results}
	}, spinCmd())
}

func flattenCatalogItems(results []scanner.CatalogResult) []scanner.CatalogItem {
	var out []scanner.CatalogItem
	for _, r := range results {
		out = append(out, r.Items...)
	}
	return out
}

func (m *Model) clampCatalogSel() {
	if m.catalogSource == "links" {
		n := len(scanner.ExternalCatalogs())
		if n == 0 {
			m.catalogSel = 0
			return
		}
		m.catalogSel %= n
		if m.catalogSel < 0 {
			m.catalogSel += n
		}
		return
	}
	if len(m.catalogItems) == 0 {
		m.catalogSel = 0
		return
	}
	m.catalogSel %= len(m.catalogItems)
	if m.catalogSel < 0 {
		m.catalogSel += len(m.catalogItems)
	}
}

func (m Model) catalogKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc", "escape":
		m.closeTopOverlay()
		return m, nil
	case "tab":
		m.cycleCatalogSource(1)
		if m.catalogSource != "links" && strings.TrimSpace(m.catalogQuery) != "" {
			return m, m.startCatalogSearch(false)
		}
		if m.catalogSource == "links" {
			return m, nil
		}
		return m, m.catalogInput.Focus()
	case "shift+tab":
		m.cycleCatalogSource(-1)
		if m.catalogSource != "links" && strings.TrimSpace(m.catalogQuery) != "" {
			return m, m.startCatalogSearch(false)
		}
		if m.catalogSource == "links" {
			return m, nil
		}
		return m, m.catalogInput.Focus()
	case "up":
		m.catalogSel--
		m.clampCatalogSel()
		return m, nil
	case "down":
		m.catalogSel++
		m.clampCatalogSel()
		return m, nil
	case "pgup":
		m.catalogSel -= 6
		m.clampCatalogSel()
		return m, nil
	case "pgdown":
		m.catalogSel += 6
		m.clampCatalogSel()
		return m, nil
	case "ctrl+r":
		if m.catalogSource != "links" {
			return m, m.startCatalogSearch(true)
		}
		return m, nil
	case "enter", "o":
		if m.catalogSource == "links" {
			if key == "o" || key == "enter" {
				links := scanner.ExternalCatalogs()
				if m.catalogSel >= 0 && m.catalogSel < len(links) && links[m.catalogSel].HomepageURL != "" {
					return m, openURLCmd(links[m.catalogSel].HomepageURL)
				}
			}
			return m, nil
		}
		if key == "o" {
			return m, nil
		}
		// Enter starts a search when the query is new, otherwise activates
		// the selected result.
		if !m.catalogLoading && (m.catalogQuery != m.catalogSearched || (m.catalogSearched == "" && len(m.catalogResults) == 0)) {
			return m, m.startCatalogSearch(false)
		}
		if m.catalogSel < 0 || m.catalogSel >= len(m.catalogItems) {
			return m, nil
		}
		it := m.catalogItems[m.catalogSel]
		if it.Kind == "skill" {
			return m, m.openInstallOptions(it.MarketplaceItem())
		}
		if !it.Installable {
			m.statusMsg = "Catalog server " + it.Name + " cannot be added: " + it.InstallHint
			return m, nil
		}
		srv := it.MCPServer()
		m.closeTopOverlay()
		m.openServerEditor("", srv)
		m.statusMsg = "Catalog server " + it.Name + " loaded · review then enter saves to canonical.json"
		return m, nil
	}
	if m.catalogSource == "links" {
		return m, nil
	}
	m.ensureCatalogInput()
	var cmd tea.Cmd
	m.catalogInput, cmd = m.catalogInput.Update(msg)
	m.catalogQuery = m.catalogInput.Value()
	m.catalogSel = 0
	return m, cmd
}

type catalogRow struct {
	text string
	sel  int
}

func (m Model) catalogRows(bodyW int) []catalogRow {
	var rows []catalogRow
	if m.catalogSource == "links" {
		for i, s := range scanner.ExternalCatalogs() {
			label := s.Title + "  " + s.HomepageURL
			if i == m.catalogSel {
				rows = append(rows, catalogRow{text: styles.SelRow.Render(" " + padOrTruncate(label, bodyW-2) + " "), sel: i})
				if s.Note != "" {
					rows = append(rows, catalogRow{text: styles.DialogContent.Render(truncatePlain("  "+s.Note, bodyW)), sel: i})
				}
			} else {
				rows = append(rows, catalogRow{text: styles.DialogContent.Render(truncatePlain("  "+label, bodyW)), sel: i})
				if s.Note != "" {
					rows = append(rows, catalogRow{text: styles.PanelMeta.Render(truncatePlain("    "+s.Note, bodyW)), sel: -1})
				}
			}
		}
		return rows
	}
	idx := 0
	for _, res := range m.catalogResults {
		head := "── " + res.Source.Title
		if res.CacheHit {
			head += " · cached"
		}
		if res.Source.Attribution != "" {
			head += " · " + res.Source.Attribution
		}
		rows = append(rows, catalogRow{text: styles.SectionHead.Render(truncatePlain(head, bodyW)), sel: -1})
		if res.Error != "" {
			rows = append(rows, catalogRow{text: styles.StatusWarn.Render(truncatePlain("  ! "+res.Error, bodyW)), sel: -1})
		}
		if len(res.Items) == 0 && res.Error == "" {
			rows = append(rows, catalogRow{text: styles.PanelMeta.Render("  no matches"), sel: -1})
		}
		for _, it := range res.Items {
			label := "[" + it.Kind + "] " + it.Name
			if it.Version != "" {
				label += " " + it.Version
			}
			if it.Title != "" && !strings.EqualFold(it.Title, it.Name) {
				label += " · " + it.Title
			}
			if it.Description != "" {
				label += " · " + it.Description
			} else if it.Repo != "" {
				label += " · " + it.Repo
			}
			if it.Kind == "skill" && it.AuditStatus != "" {
				label += " · audit:" + it.AuditStatus
			}
			var text string
			if idx == m.catalogSel {
				text = styles.SelRow.Render(" " + padOrTruncate(label, bodyW-2) + " ")
			} else {
				text = styles.DialogContent.Render(truncatePlain("  "+label, bodyW))
			}
			rows = append(rows, catalogRow{text: text, sel: idx})
			idx++
		}
	}
	return rows
}

func (m Model) catalogView() string {
	bodyW := overlayBodyWidth(m)
	title := styles.DialogTitle.Render("Catalog search")
	var tabs []string
	for _, s := range catalogSourcesOrder {
		label := catalogSourceLabel(s)
		if s == m.catalogSource {
			tabs = append(tabs, styles.SelRow.Render(" "+label+" "))
		} else {
			tabs = append(tabs, styles.PanelMeta.Render(" "+label+" "))
		}
	}
	lines := []string{title, truncatePlain(strings.Join(tabs, " "), bodyW), ""}
	if m.catalogSource != "links" {
		if m.catalogInputInit {
			lines = append(lines, m.catalogInput.View())
		} else {
			lines = append(lines, styles.DialogContent.Render("Search: "+m.catalogQuery))
		}
	}
	var body []catalogRow
	if m.catalogSource != "links" && m.catalogLoading {
		body = []catalogRow{{text: styles.DialogContent.Render(m.spin.View() + " Searching " + catalogSourceLabel(m.catalogSource) + " for \"" + m.catalogQuery + "\"…"), sel: -1}}
	} else {
		body = m.catalogRows(bodyW)
	}
	if m.catalogSource != "links" && !m.catalogLoading && len(body) == 0 {
		body = []catalogRow{{text: styles.PanelMeta.Render("Type a query and press enter. Empty query shows latest MCP entries and popular skills."), sel: -1}}
	}
	maxRows := m.height - 18
	if maxRows < 4 {
		maxRows = 4
	}
	if len(body) > maxRows {
		allRows := body
		selRow := 0
		for i, r := range allRows {
			if r.sel == m.catalogSel {
				selRow = i
				break
			}
		}
		start := selRow - maxRows/2
		if start < 0 {
			start = 0
		}
		if start > len(allRows)-maxRows {
			start = len(allRows) - maxRows
		}
		end := start + maxRows
		body = append([]catalogRow(nil), allRows[start:end]...)
		if start > 0 {
			body = append([]catalogRow{{text: styles.PanelMeta.Render("  ↑ more above"), sel: -1}}, body...)
		}
		if end < len(allRows) {
			body = append(body, catalogRow{text: styles.PanelMeta.Render("  ↓ more below"), sel: -1})
		}
	}
	if m.catalogSource != "links" && m.catalogSearched != "" && m.catalogQuery != m.catalogSearched {
		body = append([]catalogRow{{text: styles.PanelMeta.Render("  query changed · press enter to search")}, {text: "", sel: -1}}, body...)
	}
	for _, r := range body {
		lines = append(lines, r.text)
	}
	lines = append(lines, "")
	if m.catalogSource == "links" {
		lines = append(lines, styles.EmptyHint.Render(truncatePlain("↑↓ select · enter/o opens in browser · tab source · esc closes", bodyW)))
	} else {
		lines = append(lines, styles.EmptyHint.Render(truncatePlain("type query · enter search/add · tab source · ↑↓ select · ctrl+r refresh · esc closes", bodyW)))
		lines = append(lines, styles.PanelMeta.Render(truncatePlain("Search uses cached results (15 min). External directories are linked, never scraped.", bodyW)))
	}
	return styles.DialogBox.Render(strings.Join(lines, "\n"))
}

func openURLCmd(rawurl string) tea.Cmd {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", rawurl)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", rawurl)
	default:
		cmd = exec.Command("xdg-open", rawurl)
	}
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		return urlOpenDoneMsg{err: err}
	})
}
