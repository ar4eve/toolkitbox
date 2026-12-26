package app

import (
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func TestRemoteSkillsOverlayAndPluginsInventory(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.width, m.height = 120, 40
	m.activeTab = TabMCPs
	idx := findMCPServerIndex(m, "gh")
	srv := m.sc.MCPServers()[idx]
	m.sc.SetProbeResult(srv, scanner.ProbeResult{
		Status: "ok", ProtocolVersion: "2026-07-28",
		Extensions:   []string{"io.modelcontextprotocol/skills"},
		RemoteSkills: []scanner.RemoteSkill{{Name: "deploy", Description: "ship releases", URI: "skill://deploy"}},
	})
	m.sel[TabMCPs] = idx
	m.openRemoteSkills()
	if !m.showRemoteSkills {
		t.Fatal("remote skills overlay should open for cached remote skills")
	}
	if view := m.remoteSkillsView(); !strings.Contains(view, "deploy") || !strings.Contains(view, "skill://deploy") {
		t.Errorf("remote skills view missing content:\n%s", view)
	}

	pm := graftFull(newScannedModel(t, func(home string) {
		writeFile(t, home+"/.claude/plugins/cache/demo/super/.claude-plugin/plugin.json", `{"name":"super","version":"1.0","mcpServers":{"srv":{}}}`)
		writeFile(t, home+"/.claude/plugins/cache/demo/super/skills/triage/SKILL.md", "# triage\n")
	}))
	pm.width, pm.height = 120, 40
	pm.openPlugins()
	if !pm.showPlugins {
		t.Fatal("plugins overlay should open when plugins exist")
	}
	if view := pm.pluginsView(); !strings.Contains(view, "super") || !strings.Contains(view, "triage") {
		t.Errorf("plugins view missing content:\n%s", view)
	}
}

func TestWelcomeOverlayDismissAndDemoModel(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.width, m.height = 100, 30
	if view := m.welcomeView(); !strings.Contains(view, "--demo") || !strings.Contains(view, "Welcome to toolkitbox") {
		t.Errorf("welcome view incomplete:\n%s", view)
	}
	m.showWelcome = true
	m.overlays = []overlayFrame{{kind: overlayHelp}}
	um, _ := m.Update(keyMsg("x"))
	m = um.(Model)
	if m.showWelcome {
		t.Error("any key should dismiss welcome overlay")
	}
}
