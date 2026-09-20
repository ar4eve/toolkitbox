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
