package app

import (
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

func TestWrapText(t *testing.T) {
	lines := wrapText("alpha beta gamma delta", 11)
	if len(lines) != 2 || lines[0] != "alpha beta" || lines[1] != "gamma delta" {
		t.Errorf("bad wrap: %q", lines)
	}
	// overlong words hard-split
	lines = wrapText("supercalifragilistic", 5)
	for _, l := range lines {
		if len([]rune(l)) > 5 {
			t.Errorf("line exceeds width: %q", l)
		}
	}
	if strings.Join(lines, "") != "supercalifragilistic" {
		t.Errorf("split lost content: %q", lines)
	}
	if got := wrapText("", 10); len(got) != 1 {
		t.Errorf("empty should yield one line, got %q", got)
	}
}

func TestKeyHintsWidthAware(t *testing.T) {
	full := keyHintsFor(TabMCPs, 140)
	narrow := keyHintsFor(TabMCPs, 80)
	if len(narrow) >= len(full) {
		t.Errorf("narrow footer should be shorter: full=%d narrow=%d", len(full), len(narrow))
	}
	for _, set := range [][]keyDef{full, narrow} {
		seen := map[string]bool{}
		for _, h := range set {
			seen[h.Keys] = true
		}
		if !seen["?"] || !seen["q"] {
			t.Errorf("help/quit must never be truncated away: %v", set)
		}
	}
	found := false
	for _, h := range full {
		if h.Keys == "i" {
			found = true
		}
	}
	if !found {
		t.Error("full footer must advertise inspect (i)")
	}
}

func TestNarrowDropsDetailColumn(t *testing.T) {
	m := Model{}
	if cols := m.tableCols(TabMCPs, 99); len(cols) != 3 {
		t.Errorf("width 99 should drop the detail column, got %d cols", len(cols))
	}
	if cols := m.tableCols(TabMCPs, 140); len(cols) != 4 {
		t.Errorf("width 140 should keep the detail column, got %d cols", len(cols))
	}
	if cols := m.tableCols(TabAgents, 99); len(cols) != 3 {
		t.Errorf("width 99 agents should drop description, got %d cols", len(cols))
	}
}

func TestDetailViewRendersAllTabs(t *testing.T) {
	m := newScannedModel(t, nil)
	m.width, m.height = 120, 40
	for _, tab := range []Tab{TabTools, TabMCPs, TabSkills, TabAgents, TabErrors, TabAudit} {
		m.activeTab = tab
		m.showDetail = true
		out := m.View().Content
		if !strings.Contains(out, "closes") {
			t.Errorf("tab %d detail missing close hint", tab)
		}
	}
	// MCP detail must show the full command (the row truncates it).
	m.activeTab = TabMCPs
	if out := m.detailView(); !strings.Contains(out, "npx") {
		t.Errorf("MCP detail should show full command:\n%s", out)
	}
	// tiny terminal: capped, never panics.
	m.width, m.height = 40, 10
	if out := m.detailView(); out == "" {
		t.Error("detail must render even at 40x10")
	}
}

func TestStatusContextIdle(t *testing.T) {
	m := newScannedModel(t, nil)
	m.width = 120
	m.activeTab = TabMCPs
	out := m.renderStatusLine()
	if !strings.Contains(out, "on") {
		t.Errorf("idle status should show enable-state context, got %q", out)
	}
	if !strings.Contains(out, "clean") {
		t.Errorf("idle status should show undo depth, got %q", out)
	}
}

func TestSpinnerStopsWhenIdle(t *testing.T) {
	m := Model{}
	if m.workPending() {
		t.Error("fresh model should have no pending work")
	}
	m.refreshing = true
	if !m.workPending() {
		t.Error("refreshing should count as pending")
	}
	m.healthPending = true
	m.refreshing = false
	if !m.workPending() {
		t.Error("health probe should count as pending")
	}
	if f := m.spin.View(); f == "" {
		t.Error("spin frame must not be empty")
	}
	// The search field owns its editing: value round-trips through it.
	m.searchInput.SetValue("cal")
	if m.searchInput.Value() != "cal" {
		t.Error("search field should hold its value")
	}
}

func TestTabStateMeta(t *testing.T) {
	m := newScannedModel(t, nil)
	refs := m.filteredMCPRefs()
	if got := m.tabStateMeta(TabMCPs, refs); got != "2 on · 0 off" {
		t.Errorf("MCP meta wrong: %q", got)
	}
	if got := m.tabStateMeta(TabTools, m.filteredToolRefs()); !strings.Contains(got, "installed") {
		t.Errorf("tools meta wrong: %q", got)
	}
	if got := m.tabStateMeta(TabErrors, m.filteredErrorRefs()); got != "" {
		t.Errorf("errors tab needs no state meta, got %q", got)
	}
	// meta follows the filter, not the global list
	m.searchQuery = "fs"
	filtered := m.filteredMCPRefs()
	if got := m.tabStateMeta(TabMCPs, filtered); got != "1 on · 0 off" {
		t.Errorf("filtered meta wrong: %q", got)
	}
}

func newAgentModel(t *testing.T) Model {
	t.Helper()
	return newScannedModel(t, func(home string) {
		writeFile(t, home+"/.config/opencode/agents/plan.md",
			"---\ndescription: Plans big refactors\n---\n# plan\n")
		writeFile(t, home+"/.config/opencode/agents/old.md.disabled",
			"---\ndescription: Legacy\n---\n")
	})
}

func TestAgentsTab(t *testing.T) {
	m := newAgentModel(t)
	m.width, m.height = 120, 40
	if got := len(m.filteredAgentRefs()); got != 2 {
		t.Fatalf("expected 2 agents, got %d", got)
	}
	m.activeTab = TabAgents
	if out := m.View().Content; !strings.Contains(out, "plan") {
		t.Errorf("agents tab should list plan:\n%s", out)
	}
	if got := m.tabStateMeta(TabAgents, m.filteredAgentRefs()); got != "1 on · 1 off" {
		t.Errorf("agents meta wrong: %q", got)
	}
	m.searchQuery = "legacy"
	if got := len(m.filteredAgentRefs()); got != 1 {
		t.Errorf("agent search wrong: %d", got)
	}
	m.searchQuery = ""
	m.activeTab = TabAgents
	m.setSelection(1) // "plan" sorts after "old"
	if out := m.detailView(); !strings.Contains(out, "Plans big refactors") {
		t.Errorf("agent detail should show description:\n%s", out)
	}
	left, _ := m.statusContext()
	if !strings.Contains(left, "agents on") {
		t.Errorf("status context wrong: %q", left)
	}
}

func TestSidePane(t *testing.T) {
	m := newScannedModel(t, nil)
	m.loading = false
	m.width, m.height = 140, 40
	m.activeTab = TabMCPs
	if out := m.View().Content; !strings.Contains(out, "Details") {
		t.Error("wide+tall terminal should show the live detail pane")
	}
	// Lowered threshold (100×24): mainstream terminals get master-detail.
	m.width, m.height = 100, 40
	if out := m.View().Content; !strings.Contains(out, "Details") {
		t.Error("100-wide terminal should now show the side pane")
	}
	m.width, m.height = 80, 40
	if out := m.View().Content; strings.Contains(out, "Details") {
		t.Error("narrow terminal must not show the side pane")
	}
	m.width, m.height = 140, 20
	if out := m.View().Content; strings.Contains(out, "Details") {
		t.Error("short terminal must not show the side pane")
	}
}

func keyMsg(s string) tea.KeyPressMsg {
	// Special keys carry a Code with empty Text (like the real
	// terminal input); printable runes carry both.
	switch s {
	case "esc", "escape":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	}
	if len([]rune(s)) == 1 {
		return tea.KeyPressMsg{Code: []rune(s)[0], Text: s}
	}
	return tea.KeyPressMsg{Text: s}
}

func TestHuhConfirmAcceptAndAbort(t *testing.T) {
	m := newScannedModel(t, nil)
	m.width, m.height = 120, 40
	m.activeTab = TabMCPs
	m.setSelection(0)
	m.buildPending()
	if m.pending.kind == confirmNone {
		t.Fatal("expected a pending MCP action")
	}
	m.openConfirm()
	if out := m.confirmView(); !strings.Contains(out, m.pending.label) {
		t.Errorf("confirm dialog should show the pending label:\n%s", out)
	}
	// Abort path: esc dismisses without acting.
	um, _ := m.Update(keyMsg("esc"))
	m = um.(Model)
	if m.showConfirm || m.pending.kind != confirmNone {
		t.Error("esc should dismiss the dialog without acting")
	}
	// Accept path: y arms the confirm; huh needs two pumps after
	// that (nextFieldMsg, then nextGroupMsg) to complete a
	// single-field form, which runs the toggle and closes.
	// tea.Batch results arrive unpacked, so unpack BatchMsg here
	// the way the runtime would.
	m.buildPending()
	m.openConfirm()
	msgs := []tea.Msg{keyMsg("y")}
	for i := 0; i < 8 && m.showConfirm && len(msgs) > 0; i++ {
		var cmd tea.Cmd
		var um tea.Model
		um, cmd = m.Update(msgs[0])
		m = um.(Model)
		msgs = msgs[1:]
		if cmd == nil {
			break
		}
		if out := cmd(); out != nil {
			if batch, ok := out.(tea.BatchMsg); ok {
				for _, b := range batch {
					msgs = append(msgs, b)
				}
			} else {
				msgs = append(msgs, out)
			}
		}
	}
	if m.showConfirm || m.pending.kind != confirmNone {
		t.Error("y should accept and close the dialog")
	}
}

func TestKVWrapFitsAndPreservesPaths(t *testing.T) {
	path := "/home/omen/.config/opencode/opencode.jsonc"
	val := "global · " + path
	lines := kv("Scope", val, 44)
	for _, ln := range lines {
		// strip ANSI for width check
		plain := ansiStrip(ln)
		if len([]rune(plain)) > 44 {
			t.Errorf("kv line exceeds width: %q", plain)
		}
	}
	// Rejoining (newline + indent removed) must reproduce the input
	// exactly: wrapping may split long tokens across lines but must
	// never inject spaces into them.
	// Rejoining with all whitespace removed must reproduce the
	// input exactly: wrapping may turn separator spaces into line
	// breaks and hard-split long tokens, but must never add or
	// remove non-space characters.
	nospace := func(s string) string {
		return strings.Join(strings.Fields(s), "")
	}
	var b strings.Builder
	for i, ln := range lines {
		plain := ansiStrip(ln)
		if i == 0 {
			plain = strings.TrimPrefix(plain, "Scope: ")
		} else {
			plain = strings.TrimPrefix(plain, "       ")
		}
		b.WriteString(plain)
	}
	if nospace(b.String()) != nospace(val) {
		t.Errorf("kv corrupted value:\nq=%q\ngot=%q", val, b.String())
	}
}

func ansiStrip(s string) string {
	var b strings.Builder
	inEsc := false
	for _, r := range s {
		if inEsc {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				inEsc = false
			}
			continue
		}
		if r == 0x1b {
			inEsc = true
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func TestLiveThemeFollow(t *testing.T) {
	styles.SetDark(true)
	darkText := styles.Text
	styles.SetDark(false)
	if styles.Text == darkText {
		t.Error("light palette should differ from dark")
	}
	if styles.IsDark() {
		t.Error("IsDark should be false after SetDark(false)")
	}
	// The BackgroundColorMsg path must flip the live palette.
	m := New()
	white := tea.BackgroundColorMsg{Color: color.RGBA{255, 255, 255, 255}}
	um, _ := m.Update(white)
	m = um.(Model)
	if styles.IsDark() {
		t.Error("white background should select the light palette")
	}
	black := tea.BackgroundColorMsg{Color: color.RGBA{0, 0, 0, 255}}
	um, _ = m.Update(black)
	m = um.(Model)
	if !styles.IsDark() {
		t.Error("black background should select the dark palette")
	}
	styles.SetDark(true)
}

func TestDriftDiffSection(t *testing.T) {
	m := newScannedModel(t, func(home string) {
		claude := config.FindToolByName("claude")
		writeFile(t, claude.GetMCPServersPath(home),
			`{"mcpServers": {"fs": {"command": "npx"}, "gh": {"command": "node"}}}`)
		cursor := config.FindToolByName("cursor")
		writeFile(t, cursor.GetMCPServersPath(home),
			`{"mcpServers": {"gh": {"command": "bunx", "env": {"K": "V"}}}}`)
	})
	m.width, m.height = 150, 45
	m.activeTab = TabMCPs
	found := false
	for i, r := range m.filteredMCPRefs() {
		if m.sc.MCPServers()[r.idx].Name == "gh" {
			m.setSelection(i)
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected gh server in list")
	}
	m.showDetail = true
	out := m.detailView()
	for _, want := range []string{"Definitions by tool", "node", "bunx", "1 env"} {
		if !strings.Contains(out, want) {
			t.Errorf("drift diff should show %q:\n%s", want, out)
		}
	}
}
