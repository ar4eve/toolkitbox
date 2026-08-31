package app

// keyDef is the single source of truth for all bindings.
// Footer and Help both render from this slice — no drift.
type keyDef struct {
	Keys    string
	Desc    string
	Section string   // Navigation | Actions | Search | Safety | Other
	Tabs    []Tab    // nil = global, else only for those tabs
}

var keyRegistry = []keyDef{
	{Keys: "↑/↓ j/k ctrl+n/p", Desc: "navigate list", Section: "Navigation"},
	{Keys: "pgup/pgdn", Desc: "page up/down", Section: "Navigation"},
	{Keys: "g / G home/end", Desc: "jump to top / bottom", Section: "Navigation"},
	{Keys: "t m s E", Desc: "switch Tools / MCPs / Skills / Errors", Section: "Navigation"},
	{Keys: "mouse wheel/click", Desc: "scroll & select", Section: "Navigation"},

	{Keys: "space/enter", Desc: "toggle (confirm with y)", Section: "Actions"},
	{Keys: "a", Desc: "toggle all listed MCP servers", Section: "Actions", Tabs: []Tab{TabMCPs}},
	{Keys: "e", Desc: "open error path in $EDITOR (Errors tab)", Section: "Actions", Tabs: []Tab{TabErrors}},
	{Keys: "u", Desc: "undo last change (restores backup)", Section: "Actions"},
	{Keys: "r", Desc: "rescan configs", Section: "Actions"},

	{Keys: "/", Desc: "start filtering", Section: "Search"},
	{Keys: "type", Desc: "filter live · backspace deletes · esc clears", Section: "Search"},
	{Keys: "tool:cursor", Desc: "filter by tool name", Section: "Search"},
	{Keys: "drift/enabled", Desc: "filter by drift/enabled state", Section: "Search"},
	{Keys: "fuzzy", Desc: "chars in order match (e.g. 'mcp' → 'mcpServers')", Section: "Search"},

	{Keys: "", Desc: "every write is backed up to ~/.toolkitbox/backups/", Section: "Safety"},
	{Keys: "⚠ drift", Desc: "server defined differently across tools", Section: "Safety"},
	{Keys: "commented", Desc: "e to edit, or TOOLKITBOX_ALLOW_COMMENT_STRIP=1", Section: "Safety"},

	{Keys: "? esc", Desc: "close help", Section: "Other"},
	{Keys: "q ctrl+c", Desc: "quit", Section: "Other"},
	{Keys: "--json", Desc: "dump JSON when piped (no TTY)", Section: "Other"},
}

// keyHints returns the compact footer hints (global + current tab).
func keyHintsFor(tab Tab) []keyDef {
	// hand-picked short footer (always visible)
	switch tab {
	case TabErrors:
		return []keyDef{
			{Keys: "↑↓", Desc: "move"},
			{Keys: "e", Desc: "edit"},
			{Keys: "/", Desc: "find"},
			{Keys: "r", Desc: "reload"},
			{Keys: "?", Desc: "help"},
			{Keys: "q", Desc: "quit"},
		}
	case TabMCPs:
		return []keyDef{
			{Keys: "↑↓", Desc: "move"},
			{Keys: "space/enter", Desc: "toggle"},
			{Keys: "/", Desc: "find"},
			{Keys: "a", Desc: "all"},
			{Keys: "u", Desc: "undo"},
			{Keys: "?", Desc: "help"},
			{Keys: "q", Desc: "quit"},
		}
	default:
		return []keyDef{
			{Keys: "↑↓", Desc: "move"},
			{Keys: "space/enter", Desc: "toggle"},
			{Keys: "/", Desc: "find"},
			{Keys: "u", Desc: "undo"},
			{Keys: "r", Desc: "reload"},
			{Keys: "?", Desc: "help"},
			{Keys: "q", Desc: "quit"},
		}
	}
}
