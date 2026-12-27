package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func manyServerModel(t *testing.T) Model {
	t.Helper()
	m := graftFull(newScannedModel(t, func(home string) {
		servers := map[string]any{}
		for i := 0; i < 28; i++ {
			servers[fmt.Sprintf("server-%02d", i)] = map[string]any{"command": "echo", "args": []string{fmt.Sprintf("%d", i)}}
		}
		raw, _ := json.Marshal(map[string]any{"mcpServers": servers})
		writeFile(t, config.FindToolByName("claude").GetMCPServersPath(home), string(raw))
	}))
	m.width, m.height = 140, 40
	m.activeTab = TabTools
	refs := m.filteredToolRefs()
	for i, r := range refs {
		if m.sc.Tools()[r.idx].Name == "claude" {
			m.sel[TabTools] = i
			break
		}
	}
	return m
}

func TestToolInspectShowsAllServersAndScrolls(t *testing.T) {
	m := manyServerModel(t)
	um, _ := m.Update(keyMsg("i"))
	m = um.(Model)
	if !m.showDetail {
		t.Fatal("i should open inspect overlay")
	}
	content := m.inspectVP.GetContent()
	if !strings.Contains(content, "server-27") {
		t.Fatalf("inspect content truncated; server-27 missing:\n%s", content)
	}
	if strings.Contains(content, "more") && strings.Contains(content, "+20") {
		t.Fatalf("inspect content still contains truncation marker")
	}
	m.syncInspectViewport()
	if m.inspectVP.Height() <= 0 {
		t.Fatal("inspect viewport height should be set before scrolling")
	}
	if m.inspectVP.AtBottom() {
		t.Fatal("fixture should overflow the inspect viewport")
	}
	um, _ = m.Update(keyMsg("G"))
	m = um.(Model)
	if !m.inspectVP.AtBottom() {
		t.Fatalf("G should jump to the bottom; y=%d h=%d", m.inspectVP.YOffset(), m.inspectVP.Height())
	}
	if view := stripANSI(m.detailView()); !strings.Contains(view, "server-27") {
		t.Errorf("detail view after G does not show last server:\n%s", view)
	}
	if view := stripANSI(m.detailView()); !strings.Contains(view, "of ") {
		t.Errorf("detail view should show scroll position:\n%s", view)
	}
	// pgup goes back up; esc/i closes.
	um, _ = m.Update(keyMsg("pgup"))
	m = um.(Model)
	if m.inspectVP.YOffset() >= m.inspectVP.TotalLineCount() {
		t.Errorf("pgup did not move viewport")
	}
	um, _ = m.Update(keyMsg("i"))
	m = um.(Model)
	if m.showDetail {
		t.Fatal("i should close inspect overlay")
	}
}

func TestDetailsPaneClickOpensInspect(t *testing.T) {
	m := manyServerModel(t)
	um, _ := m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: m.width - 8, Y: 12})
	m = um.(Model)
	if !m.showDetail {
		t.Fatal("clicking the details pane should open full inspect")
	}
}

func TestSettingsHintVisibleInFooter(t *testing.T) {
	for _, w := range []int{80, 110, 140} {
		m := graftFull(newScannedModel(t, nil))
		m.width, m.height = w, 32
		m.activeTab = TabTools
		view := stripANSI(m.renderFooter())
		if !strings.Contains(view, ", settings") {
			t.Errorf("footer at width %d missing settings hint: %q", w, view)
		}
		if !strings.Contains(view, "? help") || !strings.Contains(view, "q quit") {
			t.Errorf("footer at width %d lost help/quit: %q", w, view)
		}
	}
}

func TestPaletteAndMarketplaceWindowAroundSelection(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.width, m.height = 100, 28
	m.showPalette = true
	m.paletteQuery = ""
	entries := m.paletteEntries()
	if len(entries) < 5 {
		t.Skipf("need several palette commands, got %d", len(entries))
	}
	m.paletteSel = len(entries) - 1
	pv := stripANSI(m.paletteView())
	lastLabel := labelText(entries[len(entries)-1])
	if !strings.Contains(pv, lastLabel) {
		t.Errorf("palette view missing selected last command %q:\n%s", lastLabel, pv)
	}
	if strings.Contains(pv, "… +") {
		t.Errorf("palette should window around selection, not show overflow marker:\n%s", pv)
	}

	mk := graftFull(newScannedModel(t, nil))
	mk.width, mk.height = 100, 28
	mk.showMarket = true
	for i := 0; i < 24; i++ {
		mk.marketItems = append(mk.marketItems, scanner.MarketplaceItem{Name: fmt.Sprintf("skill-%02d", i), Description: "demo"})
	}
	mk.marketSel = 23
	mv := stripANSI(mk.marketView())
	if !strings.Contains(mv, "skill-23") {
		t.Errorf("market view missing selected item 23:\n%s", mv)
	}
	if strings.Contains(mv, "widen terminal") {
		t.Errorf("market view still has widen-terminal truncation:\n%s", mv)
	}
	if !strings.Contains(mv, "more above") {
		t.Errorf("market view should show above indicator:\n%s", mv)
	}
}

func TestHelpScrollKeysDoNotDismiss(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.width, m.height = 80, 24
	um, _ := m.Update(keyMsg("?"))
	m = um.(Model)
	if !m.showHelp {
		t.Fatal("? should open help")
	}
	m.syncHelpViewport()
	before := m.helpVP.YOffset()
	um, _ = m.Update(keyMsg("pgdown"))
	m = um.(Model)
	if !m.showHelp {
		t.Fatal("pgdown should scroll help, not close it")
	}
	if m.helpVP.YOffset() <= before {
		t.Fatalf("pgdown did not scroll help (y=%d before=%d)", m.helpVP.YOffset(), before)
	}
	um, _ = m.Update(keyMsg("esc"))
	m = um.(Model)
	if m.showHelp {
		t.Fatal("esc should close help")
	}
}

func TestSidePanelShowsOverflowAffordance(t *testing.T) {
	m := manyServerModel(t)
	w := m.width * 36 / 100
	if w < 32 {
		w = 32
	}
	if w > 52 {
		w = 52
	}
	view := stripANSI(m.renderSidePanel(w))
	if !strings.Contains(view, "more (i or click)") {
		t.Fatalf("side details overflow hint missing:\n%s", view)
	}
	if !strings.Contains(view, "server-00") {
		t.Fatalf("side details missing first server:\n%s", view)
	}
	lines := strings.Split(strings.TrimRight(view, "\n"), "\n")
	if len(lines) != m.panelRows() {
		t.Fatalf("side panel rows = %d, want %d", len(lines), m.panelRows())
	}
}

func TestInspectWheelScrollUsesSyncedViewport(t *testing.T) {
	m := manyServerModel(t)
	um, _ := m.Update(keyMsg("i"))
	m = um.(Model)
	um, _ = m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 10, Y: 10})
	m = um.(Model)
	if m.inspectVP.YOffset() == 0 {
		t.Fatal("mouse wheel did not scroll inspect viewport")
	}
}

func TestLongSkillPreviewShowsEndInInspect(t *testing.T) {
	m := graftFull(newScannedModel(t, func(home string) {
		var b strings.Builder
		b.WriteString("---\nname: long-skill\ndescription: long demo\n---\n# Long skill\n\n")
		for i := 0; i < 120; i++ {
			fmt.Fprintf(&b, "section %02d content for the preview\n\n", i)
		}
		b.WriteString("SKILL-END-MARKER\n")
		writeFile(t, home+"/.claude/skills/long-skill/SKILL.md", b.String())
	}))
	m.width, m.height = 120, 40
	m.activeTab = TabSkills
	refs := m.filteredSkillRefs()
	for i, r := range refs {
		if m.sc.Skills()[r.idx].Name == "long-skill" {
			m.sel[TabSkills] = i
			break
		}
	}
	um, _ := m.Update(keyMsg("i"))
	m = um.(Model)
	if !strings.Contains(m.inspectVP.GetContent(), "SKILL-END-MARKER") {
		t.Fatal("inspect overlay truncated the markdown preview")
	}
}
