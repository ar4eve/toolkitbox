package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newScannedModel(t *testing.T, extra func(home string)) Model {
	t.Helper()
	home := t.TempDir()
	claude := config.FindToolByName("claude")
	writeFile(t, claude.GetMCPServersPath(home),
		`{"mcpServers": {"fs": {"command": "npx"}, "gh": {"command": "node"}}}`)
	if extra != nil {
		extra(home)
	}
	sc := scanner.NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	return Model{sc: sc, width: 120, height: 40}
}

func TestMatchQuery(t *testing.T) {
	m := newScannedModel(t, nil)
	m.searchQuery = "fs"
	if !m.matchQuery("fs", "claude") {
		t.Error("match failed")
	}
	m.searchQuery = "zzz"
	if m.matchQuery("Claude Code") {
		t.Error("false positive match")
	}
	m.searchQuery = ""
	if !m.matchQuery() {
		t.Error("empty query must match everything")
	}
}

func TestFilteredRefsRespectSearch(t *testing.T) {
	m := newScannedModel(t, nil)

	if got := len(m.filteredMCPRefs()); got != 2 {
		t.Fatalf("expected 2 refs, got %d", got)
	}
	m.searching = true
	m.searchQuery = "gh"
	if got := len(m.filteredMCPRefs()); got != 1 {
		t.Fatalf("search filter broken: got %d", got)
	}
	m.searchQuery = "nomatchxyz"
	if got := len(m.filteredMCPRefs()); got != 0 {
		t.Fatalf("expected 0 refs, got %d", got)
	}

	m.clampSelections()
	if m.sel[TabMCPs] != 0 || m.scroll[TabMCPs] != 0 {
		t.Errorf("selections not reset for empty filter: sel=%d scroll=%d", m.sel[TabMCPs], m.scroll[TabMCPs])
	}
}

func TestClampSelectionsBounds(t *testing.T) {
	m := newScannedModel(t, func(home string) {
		cursor := config.FindToolByName("cursor")
		writeFile(t, cursor.GetMCPServersPath(home),
			`{"mcpServers": {"db": {"command": "pg"}}}`)
	})

	m.sel[TabMCPs] = 99
	m.clampSelections()
	if m.sel[TabMCPs] != 2 {
		t.Errorf("upper bound clamp failed: %d", m.sel[TabMCPs])
	}
	m.sel[TabSkills] = -5
	m.clampSelections()
	if m.sel[TabSkills] < 0 {
		t.Errorf("negative selection survived: %d", m.sel[TabSkills])
	}
}

func TestVisibleItemsAndScroll(t *testing.T) {
	m := newScannedModel(t, nil)
	m.width = 80 // narrow chrome: header + nav + filter + rule + title

	// height 20: chrome(5) + status/footer(2) -> 13 panel rows, minus
	// top gap + title + gap + table header -> 9 visible rows.
	m.height = 20
	if got := m.visibleItems(); got != 9 {
		t.Errorf("height budget mismatch: want 9, got %d", got)
	}

	// height 10: 3 panel rows -> 1 visible after title + table header.
	m.height = 10
	if got := m.visibleItems(); got != 1 {
		t.Errorf("small height budget mismatch: want 1, got %d", got)
	}

	m.height = 20
	m.activeTab = TabMCPs

	m.setSelection(1)
	m.move(1)
	if m.sel[TabMCPs] != 2 && len(m.filteredMCPRefs()) > 2 {
		t.Errorf("move beyond end should clamp: sel=%d", m.sel[TabMCPs])
	}

	m.setSelection(0)
	m.clampScroll()
	if m.scroll[TabMCPs] != 0 {
		t.Errorf("scroll should be 0 at top: %d", m.scroll[TabMCPs])
	}
}
