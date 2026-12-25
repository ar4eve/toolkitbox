package app

// Route: OpenCode-style discriminated-union navigation.
//
// OpenCode's TUI navigates through a typed Route union
// ({type:"home"} | {type:"session",...} | {type:"plugin",...}) with a
// RouteProvider and useRouteData narrowing, so navigation is typed and
// a missing plugin renders a dedicated error view instead of a blank
// screen. This file ports that shape at toolkitbox scale: today every
// route is a tab, but navigation flows through one funnel (navigate +
// MsgNavigate) and View switches on the route kind, so future routes
// (plugin panels, missing-route errors) slot in without touching
// dispatch or rendering call sites.

import (
	"fmt"
)

// routeKind discriminates where the UI is. routeTab covers the five
// tabs; routeMissing is the typed "nowhere" (OpenCode's
// PluginRouteMissing): rendered, never blank.
type routeKind int

const (
	routeTab routeKind = iota
	routeMissing
)

// Route is the navigation target. Tab is meaningful for routeTab;
// Missing names the route that could not be resolved.
type Route struct {
	Kind    routeKind
	Tab     Tab
	Missing string
}

// MsgNavigate requests navigation (OpenCode's route.navigate).
type MsgNavigate struct{ Route Route }

// TabRoute builds the route for a tab.
func TabRoute(t Tab) Route { return Route{Kind: routeTab, Tab: t} }

// navigate is the single funnel for tab switches: cursor and scroll
// reset, bounds re-clamp. Tab commands and mouse/route callers all
// come through here instead of assigning activeTab directly.
func (m *Model) navigate(tab Tab) {
	m.activeTab = tab
	m.sel[tab] = 0
	m.scroll[tab] = 0
	m.clampSelections()
}

// currentRoute reports where the UI is (tests, future route views).
func (m Model) currentRoute() Route {
	return TabRoute(m.activeTab)
}

// openSelected is the k9s-style drill-down on Enter: Tools → that tool's
// MCPs (filtered), Audit finding → the tab that owns the problem. Returns
// false when Enter should fall back to toggling (MCPs/Skills/Agents).
func (m *Model) openSelected() bool {
	switch m.activeTab {
	case TabTools:
		refs := m.filteredToolRefs()
		if len(refs) == 0 || m.sel[TabTools] >= len(refs) {
			return false
		}
		tool := m.sc.Tools()[refs[m.sel[TabTools]].idx]
		m.navigate(TabMCPs)
		m.searchQuery = "tool:" + tool.Name
		m.clampSelections()
		m.statusMsg = fmt.Sprintf("Showing MCPs for %s · esc clears filter", tool.DisplayName)
		return true
	case TabAudit:
		refs := m.filteredAuditRefs()
		if len(refs) == 0 || m.sel[TabAudit] >= len(refs) {
			return false
		}
		findings := m.auditFindings()
		if refs[m.sel[TabAudit]].idx >= len(findings) {
			return false
		}
		f := findings[refs[m.sel[TabAudit]].idx]
		if f.Kind == "skill_duplicate" || f.Kind == "skill_invalid" {
			m.navigate(TabSkills)
			if f.Name != "" {
				m.searchQuery = f.Name
			}
			m.clampSelections()
			m.statusMsg = "Showing skill " + auditTarget(f) + " · esc clears filter"
			return true
		}
		if f.Kind == "agent_duplicate" || f.Kind == "agent_invalid" {
			m.navigate(TabAgents)
			if f.Name != "" {
				m.searchQuery = f.Name
			}
			m.clampSelections()
			m.statusMsg = "Showing agent " + auditTarget(f) + " · esc clears filter"
			return true
		}
		if f.Kind == "scan_error" {
			m.navigate(TabErrors)
			if f.Tool != "" {
				m.searchQuery = f.Tool
			}
			m.clampSelections()
			m.statusMsg = "Opened error for " + auditTarget(f) + " · esc clears filter"
			return true
		}
		m.navigate(TabMCPs)
		q := f.Name
		if q == "" {
			q = f.Tool
		}
		if q != "" {
			m.searchQuery = q
		}
		m.clampSelections()
		m.statusMsg = "Showing MCP " + auditTarget(f) + " · esc clears filter"
		return true
	}
	return false
}
