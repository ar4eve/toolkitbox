# TUI UX research notes (2026-12-25)

What well-regarded terminal apps do well, what we adopted for toolkitbox,
and what we deliberately left out. The goal is a natural fit for a config
hygiene tool, not a clone of any one app or a generic "AI dashboard" look.

## Sources

- lazygit VISION and UX notes: confirmations, visible impact, don't require
  memorising keys, make mistakes reversible
  (github.com/jesseduffield/lazygit/blob/master/VISION.md,
  lazygit.dev/docs/guide, github.com/jesseduffield/lazygit/issues/1712)
- k9s: keyboard-first drill-down, `:` command mode, `/` filter, contextual
  hotkeys, help overlay (k9scli.io/topics/hotkeys)
- TUI design references: persistent multi-panel vs drill-down layouts,
  responsive breakpoints, progressive disclosure, semantic colour,
  keyboard-first/mouse-optional, "if a key is disabled say why"
  (github.com/gfargo/tui-design-skill, github.com/github/TUIKit)
- Competitive MCP managers: mcpsm (gateway pattern, test all servers,
  profiles, tool filters), mcpx (lazygit-style browser, security audit),
  mcpmu (namespaces, tool permissions, shared instances), mcpm
  (registry, profiles, doctor), ai-skills-mcp-config-manager (web UI,
  config differentiation)

## Adopted

- **Master-detail with fixed regions** (lazygit, k9s): sidebar, list, and
  live details pane keep the same roles at every size; narrow terminals
  switch layout instead of squeezing panels.
- **Drill-down on Enter** (k9s): Tools → that tool's MCPs via a `tool:`
  filter; Audit finding → the tab that owns it (Errors for scan errors,
  MCPs for drift/secrets), with the filter visible and `esc` clearing it.
- **Object-local actions** (lazygit): actions apply to the selected row;
  inspect, toggle, health, edit, and audit jump all stay on the object.
- **Progressive disclosure** (lazygit, k9s): tab-aware footer hints, full
  `?` help, `:` command palette; help scrolls instead of clipping.
- **Confirmation proportional to risk** (lazygit): config writes, undo,
  health probes (which execute commands), and skill installs confirm and
  show the exact target or command; read-only tabs explain why actions
  are unavailable.
- **Make impact obvious** (lazygit): status line, toast, undo depth, and
  explicit success/error messages after writes.
- **Semantic colour with text fallback** (btop/TUI references): severity,
  drift, secret, and health states carry glyphs and words, not colour alone.
- **Same core for CLI and TUI** (atuin): both use the same scanner and
  audit report; `--json` and `audit` stay scriptable.

## Left out on purpose

- Vim modal layers and leader-key namespaces: toolkitbox has a small
  action set and occasional use; modes would add learning cost without
  speed gains.
- Widget dashboards (btop-style graphs): config hygiene is not a live
  metric stream; the Audit tab plus counts is the right density.
- Gateway/proxy architecture (mcpsm/mcpmu): that changes runtime behavior
  and ownership of server processes; toolkitbox stays a config manager.
- Heavy borders, emoji-heavy headers, and rainbow palettes: the app keeps
  a transparent, terminal-native surface with ASCII-safe status glyphs.

## Follow-up status (implemented after this note)

- Health-all with bounded concurrency (4 workers) and one confirmation: `ctrl+h`,
  wired into the Audit tab's cached health and tool-budget findings.
- Profiles/namespaces for tool budgets in `canonical.json`: TUI `P`, CLI
  `--profile-set/--profile-use/--profile-list/--profile-delete`, and profile
  sync pruning.
- Per-server tool allow/deny filters: TUI `f`, CLI `--tool-filter`, synced to
  Gemini/Qwen (`includeTools`/`excludeTools`) and Copilot (`tools`).
- Redo alongside undo (`ctrl+r`) and a scrollable command log (`l`).

## Design system audit: spacing and surface rhythm

Applied after visual review of every tab and overlay at 80x24, 100x30,
130x34, 140x40, and 160x45.

- **Cell-based spacing scale**: 1 cell base gutter, 2-cell panel inset,
  2-column dialog inset (`DialogBox.Padding(1, 2)`), 1-row modal top/bottom
  inset, and a single blank row between sidebar title and navigation items.
  Terminal cells are the unit, so the rhythm holds on every font and size.
- **One inset per surface**: list/detail/sidebar content share a one-cell
  left gutter; dialogs add their own inset so text never touches the border.
  Every rendered page is height-exact as well as width-exact, so lipgloss
  never wraps a line into an extra row.
- **Less chrome, more content**: the wide sidebar layout dropped the
  duplicate context line (section name already lives in sidebar + panel title
  + active row). Sidebar hints are contextual per section instead of showing
  MCP-only mark hints on every tab.
- **Form ergonomics**: server editor is a compact inline label/field form
  (one row per field instead of two), with concise labels, placeholder format
  hints, and wrapped helper text. Long footers wrap instead of clipping.
- **Bounded modals**: install picker windows its agent list with above/below
  indicators; all overlays must fit the terminal at every supported size.
  Overlay geometry/goldens are tested at multiple breakpoints.
- **Copy**: removed em dashes from interface copy; labels use middle dots for
  metadata separation and plain phrases for status.

- **Panel header band**: every pane now has the same three-row rhythm under
  the top rule: one breathing row, the pane title row, one breathing row, then
  content (sidebar items, table header + rows, or detail rows). This aligns
  titles horizontally across sidebar/list/details and removes the cramped
  title-to-content boundary on wide screens.
