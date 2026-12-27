package app

import (
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func catalogResultFixture() []scanner.CatalogResult {
	return []scanner.CatalogResult{
		{
			Source: scanner.CatalogSources()[0],
			Items: []scanner.CatalogItem{{
				Source: "mcp-registry", Kind: "mcp", ID: "io.test/demo", Name: "demo", Title: "Demo MCP", Version: "1.2.3",
				Description: "demo server", Command: "npx", Args: []string{"-y", "@test/demo@1.2.3"}, Installable: true, InstallHint: "npx -y @test/demo@1.2.3",
			}},
		},
		{
			Source: scanner.CatalogSources()[1],
			Items: []scanner.CatalogItem{{
				Source: "skills.sh", Kind: "skill", ID: "owner/repo/demo-skill", Name: "Demo Skill", Repo: "owner/repo", SkillID: "demo-skill", Installs: 10, Installable: true,
			}},
		},
	}
}

func TestCatalogOverlaySearchAndActivateMCP(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.width, m.height = 120, 40
	um, _ := m.Update(keyMsg("K"))
	m = um.(Model)
	if !m.showCatalog {
		t.Fatal("K should open catalog search")
	}
	m.catalogQuery = "demo"
	m.catalogInput.SetValue("demo")
	m.catalogSearched = "demo"
	um, _ = m.Update(catalogDoneMsg{query: "demo", source: "all", results: catalogResultFixture()})
	m = um.(Model)
	view := stripANSI(m.catalogView())
	for _, want := range []string{"Catalog search", "MCP Registry", "skills.sh", "demo 1.2.3", "Demo Skill"} {
		if !strings.Contains(view, want) {
			t.Errorf("catalog view missing %q:\n%s", want, view)
		}
	}
	// First item is the MCP server: Enter opens the prefilled editor.
	um, _ = m.Update(keyMsg("enter"))
	m = um.(Model)
	if !m.showServerEdit || m.showCatalog {
		t.Fatalf("enter on MCP result should open server editor (catalog=%v editor=%v)", m.showCatalog, m.showServerEdit)
	}
	if got := m.serverFields[0].Value(); got != "demo" {
		t.Errorf("server editor name = %q, want demo", got)
	}
}

func TestCatalogLinksCommandOpensExternalTab(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.width, m.height = 120, 40
	found := false
	for _, c := range commandsForTab(TabTools) {
		if c.name == "catalog.links" {
			found = true
			_ = c.run(&m)
		}
	}
	if !found || !m.showCatalog || m.catalogSource != "links" {
		t.Fatalf("catalog.links should open catalog on links tab (found=%v show=%v src=%q)", found, m.showCatalog, m.catalogSource)
	}
}

func TestCatalogOverlaySkillActivationAndLinks(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.width, m.height = 120, 40
	_ = m.openCatalog()
	m.catalogQuery = "demo"
	m.catalogSearched = "demo"
	m.catalogSource = "all"
	res := catalogResultFixture()
	res[0].Items = nil
	um, _ := m.Update(catalogDoneMsg{query: "demo", source: "all", results: res})
	m = um.(Model)
	m.catalogInput.Blur()
	um, _ = m.Update(keyMsg("down"))
	m = um.(Model)
	// There is one item (the skill) so selection wraps to itself.
	um, _ = m.Update(keyMsg("enter"))
	m = um.(Model)
	if !m.showInstall || m.showCatalog {
		t.Fatalf("enter on skill result should open install picker (catalog=%v install=%v)", m.showCatalog, m.showInstall)
	}

	lm := graftFull(newScannedModel(t, nil))
	lm.width, lm.height = 120, 40
	_ = lm.openCatalog()
	lm.setCatalogSource("links")
	lv := stripANSI(lm.catalogView())
	for _, want := range []string{"Agensi", "https://www.agensi.io/", "Glama", "mcp.so", "PulseMCP", "ClawHub"} {
		if !strings.Contains(lv, want) {
			t.Errorf("links view missing %q:\n%s", want, lv)
		}
	}
	// Tab cycles back to a provider and focuses the input; selection wraps on links.
	lm.catalogSel = 0
	um, _ = lm.Update(keyMsg("down"))
	lm = um.(Model)
	if lm.catalogSel != 1 {
		t.Errorf("down on links sel = %d, want 1", lm.catalogSel)
	}
	um, _ = lm.Update(keyMsg("tab"))
	lm = um.(Model)
	if lm.catalogSource != "all" {
		t.Errorf("tab from links should wrap to all, got %q", lm.catalogSource)
	}
}
