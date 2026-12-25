package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func TestSyncOverlayCtrlSInvokesApply(t *testing.T) {
	m := New()
	m.loading = false
	m.width, m.height = 120, 40
	m.sc = scanner.NewWithHome(t.TempDir())
	m.showSync = true
	m.overlays = []overlayFrame{{kind: overlaySync}}

	um, _ := m.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	m = um.(Model)
	if m.showSync {
		t.Fatal("ctrl+s should close the sync preview when applying")
	}
	if !strings.Contains(m.errorMsg, "canonical") {
		t.Errorf("ctrl+s should have invoked syncApply (missing canonical error), got error=%q status=%q", m.errorMsg, m.statusMsg)
	}
}

func TestMarkKeyIncludesScopeAndSource(t *testing.T) {
	a := config.MCPServer{Tool: "claude", Name: "shared", Scope: "global", SourcePath: "/home/u/.claude.json"}
	b := config.MCPServer{Tool: "claude", Name: "shared", Scope: "project", SourcePath: "/repo/.mcp.json"}
	c := config.MCPServer{Tool: "claude", Name: "shared", Scope: "local", SourcePath: "/home/u/.claude.json"}
	keys := map[string]bool{markKey(a): true, markKey(b): true, markKey(c): true}
	if len(keys) != 3 {
		t.Errorf("mark identity must distinguish scope/source: %v", keys)
	}
}

func TestMarketplaceEnterOpensInstallConfirm(t *testing.T) {
	m := graftFull(New())
	m.loading = false
	m.width, m.height = 120, 40
	m.showMarket = true
	m.overlays = []overlayFrame{{kind: overlayMarket}}
	m.marketItems = []scanner.MarketplaceItem{{
		Name: "git-commit", Source: "owner/repo", SkillID: "git-commit",
		InstallCmd: "npx skills add owner/repo --skill git-commit",
	}}
	um, _ := m.Update(keyMsg("enter"))
	m = um.(Model)
	if m.showMarket || !m.showInstall {
		t.Errorf("enter should replace market with install options: showMarket=%v showInstall=%v", m.showMarket, m.showInstall)
	}
	um, _ = m.Update(keyMsg("enter"))
	m = um.(Model)
	if m.showInstall {
		t.Error("enter in install options should close the picker")
	}
	if !m.showConfirm || m.pending.kind != confirmInstallMarket {
		t.Errorf("enter should open install confirm: showConfirm=%v kind=%v", m.showConfirm, m.pending.kind)
	}
	if m.pending.marketSource != "owner/repo" || m.pending.marketSkill != "git-commit" {
		t.Errorf("install target wrong: %+v", m.pending)
	}
	if m.pending.installGlobal || len(m.pending.installAgents) != 0 {
		t.Errorf("default install should be project + auto agents: %+v", m.pending)
	}
}

func TestRescanCmdReusesScanner(t *testing.T) {
	home := t.TempDir()
	sc := scanner.NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	m := New()
	m.sc = sc
	msg := m.rescanCmd()()
	done, ok := msg.(scanDoneMsg)
	if !ok {
		t.Fatalf("rescan returned %T", msg)
	}
	if done.sc != sc {
		t.Error("rescan must reuse the existing scanner so undo/health survive")
	}
}
