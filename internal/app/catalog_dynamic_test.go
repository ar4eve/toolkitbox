package app

import (
	"strings"
	"testing"
	"time"

	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func TestCatalogRecentAndOfflineControls(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.width, m.height = 120, 40
	_ = m.openCatalog()
	for _, want := range []string{"Docker MCP", "GitHub MCP", "Recent"} {
		if !strings.Contains(stripANSI(m.catalogView()), want) {
			t.Errorf("catalog tabs missing %q", want)
		}
	}
	m.setCatalogSource("recent")
	m.catalogRecent = []scanner.CatalogRecentSearch{{Source: "docker-mcp", Query: "docs", Limit: 12, Items: 2, FetchedAt: time.Now()}}
	m.catalogSel = 0
	view := stripANSI(m.catalogView())
	if !strings.Contains(view, "Docker MCP") || !strings.Contains(view, `"docs"`) || !strings.Contains(view, "2 item(s)") {
		t.Fatalf("recent view incomplete:\n%s", view)
	}
	um, cmd := m.Update(keyMsg("enter"))
	m = um.(Model)
	if m.catalogSource != "docker-mcp" || m.catalogQuery != "docs" || cmd == nil {
		t.Fatalf("enter on recent should load query and search: source=%q query=%q cmd=%v", m.catalogSource, m.catalogQuery, cmd != nil)
	}
	m = graftFull(newScannedModel(t, nil))
	m.width, m.height = 120, 40
	_ = m.openCatalog()
	um, _ = m.Update(keyMsg("ctrl+o"))
	m = um.(Model)
	if !m.catalogOffline {
		t.Fatal("ctrl+o should enable offline catalog mode")
	}
	if view := stripANSI(m.catalogView()); !strings.Contains(view, "offline") {
		t.Errorf("offline mode should be visible:\n%s", view)
	}
}
