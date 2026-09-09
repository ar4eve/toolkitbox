package app

import (
	"strings"
	"testing"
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

func TestCompactBreakpoint(t *testing.T) {
	m := Model{width: 99}
	if !m.compact() {
		t.Error("width 99 should be compact")
	}
	m.width = 100
	if m.compact() {
		t.Error("width 100 should not be compact")
	}
}

func TestDetailViewRendersAllTabs(t *testing.T) {
	m := newScannedModel(t, nil)
	m.width, m.height = 120, 40
	for _, tab := range []Tab{TabTools, TabMCPs, TabSkills, TabErrors} {
		m.activeTab = tab
		m.showDetail = true
		out := m.View()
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
	if f := m.spinFrame(); f == "" {
		t.Error("spin frame must not be empty")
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
	if out := m.View(); !strings.Contains(out, "plan") {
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
	if out := m.View(); !strings.Contains(out, "Details") {
		t.Error("wide+tall terminal should show the live detail pane")
	}
	m.width, m.height = 100, 40
	if out := m.View(); strings.Contains(out, "Details") {
		t.Error("narrow terminal must not show the side pane")
	}
	m.width, m.height = 140, 20
	if out := m.View(); strings.Contains(out, "Details") {
		t.Error("short terminal must not show the side pane")
	}
}
