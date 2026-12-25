package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func canonicalFixtureModel(t *testing.T) Model {
	t.Helper()
	m := graftFull(newScannedModel(t, func(home string) {
		writeFile(t, home+"/.toolkitbox/canonical.json",
			`{"servers":{"fs":{"name":"fs","command":"npx"},"gh":{"name":"gh","command":"node"}}}`)
	}))
	m.loading = false
	m.width, m.height = 140, 40
	return m
}

func TestProfileOverlayCreateAndActivate(t *testing.T) {
	// No canonical.json yet: creating a profile from listed MCPs seeds the
	// entries, so the flow works on a fresh setup.
	m := graftFull(newScannedModel(t, nil))
	m.loading = false
	m.width, m.height = 140, 40
	m.activeTab = TabMCPs
	um, _ := m.Update(keyMsg("P"))
	m = um.(Model)
	if !m.showProfiles || !m.overlayOpen() {
		t.Fatalf("P should open profiles overlay: %v", m.showProfiles)
	}
	if out := m.profilesView(); !strings.Contains(out, "Profiles") || !strings.Contains(out, "all servers") {
		t.Errorf("profiles view missing rows:\n%s", out)
	}

	um, _ = m.Update(keyMsg("n"))
	m = um.(Model)
	if !m.profileCreating {
		t.Fatal("n should start profile creation")
	}
	for _, r := range "work" {
		um, _ = m.Update(keyMsg(string(r)))
		m = um.(Model)
	}
	um, _ = m.Update(keyMsg("enter"))
	m = um.(Model)
	if m.profileCreating {
		t.Errorf("enter should save profile, err=%q", m.profileErr)
	}
	profiles, active, err := m.sc.CanonicalProfiles()
	if err != nil || len(profiles) != 1 || profiles[0].Name != "work" || active != "" {
		t.Fatalf("profiles=%+v active=%q err=%v", profiles, active, err)
	}
	if len(profiles[0].Servers) != 2 {
		t.Errorf("profile should capture filtered/listed MCPs: %v", profiles[0].Servers)
	}

	// Select the profile row and activate it.
	um, _ = m.Update(keyMsg("j"))
	m = um.(Model)
	um, _ = m.Update(keyMsg("enter"))
	m = um.(Model)
	_, active, _ = m.sc.CanonicalProfiles()
	if active != "work" {
		t.Errorf("active profile = %q, want work", active)
	}
	if m.showProfiles {
		t.Error("enter on a profile should close the overlay")
	}
}

func TestToolFilterOverlaySavesCanonical(t *testing.T) {
	m := auditFixtureModel(t)
	m.activeTab = TabMCPs
	m.setSelection(0)
	um, _ := m.Update(keyMsg("f"))
	m = um.(Model)
	if !m.showToolFilter {
		t.Fatal("f on MCPs should open tool filter overlay")
	}
	if out := m.toolFilterView(); !strings.Contains(out, "Allowlist") || !strings.Contains(out, "Denylist") {
		t.Errorf("tool filter view:\n%s", out)
	}
	m.toolFilterAllow.SetValue("read, write")
	m.toolFilterDeny.SetValue("danger")
	um, _ = m.Update(keyMsg("enter"))
	m = um.(Model)
	if m.showToolFilter {
		t.Errorf("enter should save and close, err=%q", m.toolFilterErr)
	}
	if !strings.Contains(m.statusMsg, "Saved tool filter") {
		t.Errorf("status = %q", m.statusMsg)
	}
	name := m.sc.MCPServers()[0].Name
	cs, err := m.sc.CanonicalServer(name)
	if err != nil || cs == nil {
		t.Fatalf("canonical server missing: %v", err)
	}
	if len(cs.Tools) != 2 || len(cs.ExcludeTools) != 1 {
		t.Errorf("saved filters = %+v", cs)
	}
}

func TestHealthAllConfirmAndDone(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.loading = false
	m.width, m.height = 140, 40
	m.activeTab = TabMCPs
	um, _ := m.Update(tea.KeyPressMsg{Code: 'h', Mod: tea.ModCtrl})
	m = um.(Model)
	if m.pending.kind != confirmHealthAll || len(m.pending.healthServers) != 2 {
		t.Fatalf("ctrl+h should arm batch health confirm: kind=%v servers=%d", m.pending.kind, len(m.pending.healthServers))
	}
	if !strings.Contains(m.pending.label, "Health check 2") {
		t.Errorf("batch confirm label = %q", m.pending.label)
	}
	um, _ = m.Update(keyMsg("esc"))
	m = um.(Model)
	if m.showConfirm {
		t.Error("esc should dismiss batch confirm")
	}

	servers := m.sc.MCPServers()
	m.healthPending = true
	um, _ = m.Update(healthAllDoneMsg{
		servers: servers,
		results: []scanner.ProbeResult{
			{Status: "ok", Message: "20 tools · big", Tools: 20},
			{Status: "fail", Message: "boom"},
		},
	})
	m = um.(Model)
	if m.healthPending {
		t.Error("healthPending should clear")
	}
	if !strings.Contains(m.statusMsg, "1 ok") || !strings.Contains(m.statusMsg, "1 failed") {
		t.Errorf("batch health status = %q", m.statusMsg)
	}
	if got := m.sc.CachedProbe(servers[0]); got.Tools != 20 {
		t.Errorf("cached tools = %d", got.Tools)
	}
	// Audit tab now surfaces the cached health findings.
	foundHealth := false
	for _, f := range m.auditFindings() {
		if f.Kind == "health" && f.Severity == "error" {
			foundHealth = true
		}
	}
	if !foundHealth {
		t.Errorf("cached health failure missing from audit findings: %+v", m.auditFindings())
	}
}

func TestRedoLogOverlaysAndStatus(t *testing.T) {
	m := auditFixtureModel(t)
	m.activeTab = TabMCPs
	m.setSelection(0)
	srv := m.sc.MCPServers()[m.filteredMCPRefs()[0].idx]
	if err := m.sc.ApplyServerToggle(srv, false); err != nil {
		t.Fatal(err)
	}
	if _, err := m.sc.UndoLast(); err != nil {
		t.Fatal(err)
	}
	if out := m.View().Content; !strings.Contains(out, "redo (1)") {
		t.Errorf("status should advertise redo depth:\n%s", out)
	}

	// Ctrl+R arms redo confirmation.
	um, _ := m.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	m = um.(Model)
	if m.pending.kind != confirmRedo || !strings.Contains(m.pending.label, "Redo:") {
		t.Fatalf("ctrl+r should arm redo confirm: kind=%v label=%q", m.pending.kind, m.pending.label)
	}
	um, _ = m.Update(keyMsg("esc"))
	m = um.(Model)

	// Command log overlay lists apply + undo rows and scrolls.
	um, _ = m.Update(keyMsg("l"))
	m = um.(Model)
	if !m.showLog {
		t.Fatal("l should open command log")
	}
	out := m.logView()
	if !strings.Contains(out, "APPLY") || !strings.Contains(out, "UNDO") {
		t.Errorf("log view missing actions:\n%s", out)
	}
	um, _ = m.Update(keyMsg("esc"))
	m = um.(Model)
	if m.showLog {
		t.Error("esc should close log")
	}
}

func TestOverlaysFitNarrowTerminal(t *testing.T) {
	m := canonicalFixtureModel(t)
	m.width, m.height = 80, 24
	m.activeTab = TabMCPs
	m.setSelection(0)
	openers := []struct {
		name string
		msg  tea.KeyPressMsg
	}{
		{"profiles", keyMsg("P")},
		{"log", keyMsg("l")},
		{"toolfilter", keyMsg("f")},
	}
	for _, oc := range openers {
		um, _ := m.Update(oc.msg)
		sub := um.(Model)
		out := sub.View().Content
		for i, ln := range strings.Split(out, "\n") {
			if w := lipgloss.Width(ln); w > 80 {
				t.Errorf("%s overlay line %d is %d cols at width 80: %q", oc.name, i, w, ln)
			}
		}
		um, _ = sub.Update(keyMsg("esc"))
		m = um.(Model)
	}
	// ensure esc closed back to base (no overlay left open)
	if m.showProfiles || m.showLog || m.showToolFilter {
		t.Errorf("overlay left open after esc: profiles=%v log=%v filter=%v", m.showProfiles, m.showLog, m.showToolFilter)
	}
}

func TestToolFilterDetailShownOnMCPInspect(t *testing.T) {
	m := auditFixtureModel(t)
	m.activeTab = TabMCPs
	m.setSelection(0)
	srv := m.sc.MCPServers()[m.filteredMCPRefs()[0].idx]
	srv.Tools = []string{"read", "write"}
	srv.ExcludeTools = []string{"danger"}
	idx := m.filteredMCPRefs()[0].idx
	m.sc.MCPServers()[idx] = srv
	lines := strings.Join(detailMCP(m, idx, 80), "\n")
	if !strings.Contains(lines, "Tool allow") || !strings.Contains(lines, "Tool deny") {
		t.Errorf("inspect should show tool filters:\n%s", lines)
	}
}

func TestFootersKeepHelpAndQuit(t *testing.T) {
	m := canonicalFixtureModel(t)
	m.activeTab = TabMCPs
	for _, w := range []int{80, 100, 120, 140, 160} {
		m.width = w
		for _, tab := range []Tab{TabTools, TabMCPs, TabSkills, TabAgents, TabErrors, TabAudit} {
			m.activeTab = tab
			out := m.renderFooter()
			if !strings.Contains(out, "help") || !strings.Contains(out, "quit") {
				t.Errorf("width %d tab %d footer dropped help/quit: %q", w, tab, out)
			}
		}
	}
}
