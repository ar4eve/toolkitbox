package app

// keyDef is the single source of truth for all bindings.
// Footer and Help both render from this slice — no drift.
type keyDef struct {
	Keys    string
	Desc    string
	Section string // Navigation | Actions | Search | Safety | Other
	Tabs    []Tab  // nil = global, else only for those tabs
}

var keyRegistry = []keyDef{
	{Keys: "↑/↓ j/k ctrl+n/p", Desc: "navigate list", Section: "Navigation"},
	{Keys: "pgup/pgdn", Desc: "page up/down", Section: "Navigation"},
	{Keys: "g / G home/end", Desc: "jump to top / bottom", Section: "Navigation"},
	{Keys: "t m s A E 6", Desc: "switch Tools / MCPs / Skills / Agents / Errors / Audit", Section: "Navigation"},
	{Keys: "mouse wheel/click", Desc: "scroll & select", Section: "Navigation"},

	{Keys: "space", Desc: "toggle (confirm with y)", Section: "Actions"},
	{Keys: "enter", Desc: "open MCPs / jump to finding (Tools, Audit)", Section: "Actions"},
	{Keys: "i", Desc: "inspect selected item (scrollable; esc closes)", Section: "Actions"},
	{Keys: "↑↓ j/k pgup/pgdn g/G", Desc: "scroll inside inspect/help overlays", Section: "Navigation"},
	{Keys: "x / X", Desc: "mark row / clear marks (MCP bulk)", Section: "Actions", Tabs: []Tab{TabMCPs}},
	{Keys: "a", Desc: "toggle marked (or all listed) MCP servers", Section: "Actions", Tabs: []Tab{TabMCPs}},
	{Keys: "1-6", Desc: "jump to Tools/MCPs/Skills/Agents/Errors/Audit", Section: "Navigation"},
	{Keys: "H", Desc: "health check selected server (confirm; runs its command)", Section: "Actions", Tabs: []Tab{TabMCPs}},
	{Keys: "ctrl+h", Desc: "probe listed/marked servers concurrently", Section: "Actions", Tabs: []Tab{TabMCPs, TabAudit}},
	{Keys: "n", Desc: "add a server definition to canonical.json", Section: "Actions", Tabs: []Tab{TabMCPs}},
	{Keys: "e", Desc: "edit server (MCPs) / error (Errors)", Section: "Actions", Tabs: []Tab{TabMCPs, TabErrors}},
	{Keys: "d", Desc: "remove selected server from canonical.json", Section: "Actions", Tabs: []Tab{TabMCPs}},
	{Keys: "c", Desc: "adopt selected definition as canonical", Section: "Actions", Tabs: []Tab{TabMCPs}},
	{Keys: "I", Desc: "import server JSON (MCPs)", Section: "Actions", Tabs: []Tab{TabMCPs}},
	{Keys: "N", Desc: "server presets (MCPs)", Section: "Actions", Tabs: []Tab{TabMCPs}},
	{Keys: "C", Desc: "init project canonical", Section: "Actions"},
	{Keys: "f", Desc: "edit per-server tool allow/deny filter", Section: "Actions", Tabs: []Tab{TabMCPs}},
	{Keys: "P", Desc: "profiles (activate · new · edit · delete)", Section: "Actions"},
	{Keys: ",", Desc: "settings (theme, appearance, AI, backups)", Section: "Actions"},
	{Keys: "l", Desc: "command log (apply · undo · redo)", Section: "Actions"},
	{Keys: "!", Desc: "explain audit with AI (optional configured provider)", Section: "Actions"},
	{Keys: "T", Desc: "import remote skill from probed MCP server (MCPs)", Section: "Actions", Tabs: []Tab{TabMCPs}},
	{Keys: "O", Desc: "Claude Code plugin inventory (read-only)", Section: "Actions"},
	{Keys: "v", Desc: "replace secret literal with ${VAR} (Audit)", Section: "Actions", Tabs: []Tab{TabAudit}},
	{Keys: "R / U", Desc: "remove / update skills (skills CLI)", Section: "Actions", Tabs: []Tab{TabSkills}},
	{Keys: "S / ctrl+s", Desc: "canonical sync dry-run / apply", Section: "Actions"},
	{Keys: "K", Desc: "catalog search (MCPs, skills, links)", Section: "Actions"},
	{Keys: "B", Desc: "search skills.sh marketplace", Section: "Actions"},
	{Keys: "u / ctrl+r", Desc: "undo / redo last change (restores backup)", Section: "Actions"},
	{Keys: "r", Desc: "rescan configs", Section: "Actions"},

	{Keys: "/", Desc: "start filtering", Section: "Search"},
	{Keys: "type", Desc: "filter live · backspace deletes · esc clears", Section: "Search"},
	{Keys: "tool:cursor", Desc: "filter by tool name", Section: "Search"},
	{Keys: "drift/enabled", Desc: "filter by drift/enabled state", Section: "Search"},
	{Keys: "fuzzy", Desc: "chars in order match (e.g. 'mcp' → 'mcpServers')", Section: "Search"},

	{Keys: "", Desc: "every write is backed up to ~/.toolkitbox/backups/", Section: "Safety"},
	{Keys: "⚠ drift", Desc: "server defined differently across tools", Section: "Safety"},
	{Keys: "! secret", Desc: "plaintext credential detected (use ${VAR})", Section: "Safety"},
	{Keys: "commented", Desc: "e to edit, or TOOLKITBOX_ALLOW_COMMENT_STRIP=1", Section: "Safety"},

	{Keys: "? esc", Desc: "close help", Section: "Other"},
	{Keys: "q ctrl+c", Desc: "quit", Section: "Other"},
	{Keys: "--json", Desc: "dump JSON when piped (no TTY)", Section: "Other"},
}

// keyHints returns the compact footer hints (global + current tab).
// The set is width-aware (progressive disclosure): narrow terminals get
// the minimal wayfinding set so trailing hints like help/quit are never
// silently truncated away; wide terminals get the full contextual set.
func keyHintsFor(tab Tab, width int) []keyDef {
	move := keyDef{Keys: "↑↓", Desc: "move"}
	toggle := keyDef{Keys: "space", Desc: "toggle"}
	inspect := keyDef{Keys: "i", Desc: "inspect"}
	find := keyDef{Keys: "/", Desc: "find"}
	settings := keyDef{Keys: ",", Desc: "settings"}
	help := keyDef{Keys: "?", Desc: "help"}
	quit := keyDef{Keys: "q", Desc: "quit"}
	if width < 100 {
		switch tab {
		case TabErrors:
			return []keyDef{move, {Keys: "e", Desc: "edit"}, find, settings, help, quit}
		case TabAudit:
			return []keyDef{move, {Keys: "enter", Desc: "open"}, inspect, settings, help, quit}
		case TabTools:
			return []keyDef{move, toggle, {Keys: "enter", Desc: "open"}, inspect, settings, help, quit}
		default:
			return []keyDef{move, toggle, inspect, settings, help, quit}
		}
	}
	if width < 130 {
		switch tab {
		case TabErrors:
			return []keyDef{move, {Keys: "e", Desc: "edit"}, inspect, find, help, quit}
		case TabAudit:
			return []keyDef{move, {Keys: "enter", Desc: "open"}, inspect, find, {Keys: "^h", Desc: "probe"}, help, quit}
		case TabTools:
			return []keyDef{move, toggle, {Keys: "enter", Desc: "open"}, inspect, settings, help, quit}
		case TabMCPs:
			return []keyDef{move, toggle, inspect, settings, {Keys: "H", Desc: "health"}, help, quit}
		default:
			return []keyDef{move, toggle, inspect, settings, help, quit}
		}
	}
	switch tab {
	case TabErrors:
		return []keyDef{
			move,
			{Keys: "e", Desc: "edit"},
			inspect,
			find,
			{Keys: ":", Desc: "palette"},
			{Keys: ",", Desc: "settings"},
			help,
			quit,
		}
	case TabAudit:
		return []keyDef{
			move,
			{Keys: "enter", Desc: "open"},
			inspect,
			find,
			{Keys: "^h", Desc: "probe"},
			{Keys: ":", Desc: "palette"},
			{Keys: ",", Desc: "settings"},
			help,
			quit,
		}
	case TabTools:
		return []keyDef{
			move,
			toggle,
			{Keys: "enter", Desc: "open"},
			inspect,
			find,
			{Keys: ":", Desc: "palette"},
			{Keys: "u/^r", Desc: "undo/redo"},
			{Keys: "r", Desc: "reload"},
			{Keys: ",", Desc: "settings"},
			help,
			quit,
		}
	case TabMCPs:
		return []keyDef{
			move,
			toggle,
			inspect,
			find,
			{Keys: "f", Desc: "tool filter"},
			{Keys: "x/a", Desc: "mark/all"},
			{Keys: "H", Desc: "health"},
			{Keys: "^h", Desc: "all"},
			{Keys: "u", Desc: "undo"},
			{Keys: ",", Desc: "settings"},
			help,
			quit,
		}
	default:
		return []keyDef{
			move,
			toggle,
			inspect,
			find,
			{Keys: ":", Desc: "palette"},
			{Keys: "u/^r", Desc: "undo/redo"},
			{Keys: "r", Desc: "reload"},
			{Keys: ",", Desc: "settings"},
			help,
			quit,
		}
	}
}
