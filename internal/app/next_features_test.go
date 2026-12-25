package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func TestServerEditorAddEditDeleteAndAdopt(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.loading = false
	m.width, m.height = 140, 40
	m.activeTab = TabMCPs
	m.setSelection(0)

	um, _ := m.Update(keyMsg("n"))
	m = um.(Model)
	if !m.showServerEdit || len(m.serverFields) != len(serverFieldNames) {
		t.Fatalf("n should open server editor: show=%v fields=%d", m.showServerEdit, len(m.serverFields))
	}
	values := []string{"newfs", "npx", "-y @modelcontextprotocol/server-filesystem /tmp", "", "TOKEN=${TOKEN}", "", "read, list", "write"}
	for i, v := range values {
		m.serverFields[i].SetValue(v)
	}
	um, _ = m.Update(keyMsg("enter"))
	m = um.(Model)
	if m.showServerEdit {
		t.Fatalf("enter should save server, err=%q", m.serverEditErr)
	}
	got, err := m.sc.CanonicalServer("newfs")
	if err != nil || got.Command != "npx" || len(got.Args) != 3 || got.Env["TOKEN"] != "${TOKEN}" ||
		len(got.Tools) != 2 || len(got.ExcludeTools) != 1 || got.URL != "" {
		t.Fatalf("saved canonical server wrong: %+v err=%v", got, err)
	}
	if out := m.View().Content; out == "" {
		t.Error("view should render after save")
	}

	// Edit the selected fs server via e, rename it and validate.
	m = graftFull(newScannedModel(t, nil))
	m.width, m.height = 140, 40
	m.activeTab = TabMCPs
	m.setSelection(0)
	um, _ = m.Update(keyMsg("e"))
	m = um.(Model)
	if !m.showServerEdit || m.serverEditOriginal == "" {
		t.Fatal("e on MCPs should open editor for selected server")
	}
	m.serverFields[0].SetValue("fs-renamed")
	um, _ = m.Update(keyMsg("enter"))
	m = um.(Model)
	if _, err := m.sc.CanonicalServer("fs-renamed"); err != nil {
		t.Errorf("renamed server missing: %v", err)
	}
	if _, err := m.sc.CanonicalServer(m.serverEditOriginal); m.serverEditOriginal != "" && err == nil && m.serverEditOriginal != "fs-renamed" {
		t.Errorf("old canonical name %q should be removed", m.serverEditOriginal)
	}

	// Adopt selected definition into canonical.json.
	m = graftFull(newScannedModel(t, nil))
	m.width, m.height = 140, 40
	m.activeTab = TabMCPs
	refs := m.filteredMCPRefs()
	for i, r := range refs {
		if m.sc.MCPServers()[r.idx].Name == "gh" {
			m.sel[TabMCPs] = i
			break
		}
	}
	um, _ = m.Update(keyMsg("c"))
	m = um.(Model)
	got, err = m.sc.CanonicalServer("gh")
	if err != nil || got.Command != "node" {
		t.Errorf("c should adopt selected definition: %+v err=%v", got, err)
	}

	// Delete canonical entry (d + confirm y).
	um, _ = m.Update(keyMsg("d"))
	m = um.(Model)
	if !m.showConfirm || m.pending.kind != confirmServerDelete {
		t.Fatalf("d should open delete confirm: show=%v kind=%v", m.showConfirm, m.pending.kind)
	}
	// Resolve directly via execPending (huh form not needed for logic).
	um, _ = m.execPending()
	m = um.(Model)
	if _, err := m.sc.CanonicalServer("gh"); err == nil {
		t.Error("confirmed delete should remove canonical server")
	}
}

func TestAuditCanonicalSecretAndSecretFix(t *testing.T) {
	home := t.TempDir()
	claudePath := config.FindToolByName("claude").GetMCPServersPath(home)
	writeFile(t, claudePath, `{"mcpServers":{}}`)
	writeFile(t, home+"/.toolkitbox/canonical.json", `{
		"servers":{"gh":{"name":"gh","command":"npx","env":{"GITHUB_TOKEN":"ghp_literalvalue1234567890"}}}
	}`)
	sc := scanner.NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	m := graftFull(Model{sc: sc, width: 140, height: 40})
	m.auditMemo = &auditMemo{}
	m.activeTab = TabAudit
	findings := m.auditFindings()
	secretIdx := -1
	for i, f := range findings {
		if f.Kind == "secret" && f.Tool == "canonical" {
			secretIdx = i
			break
		}
	}
	if secretIdx < 0 {
		t.Fatalf("canonical secret finding missing: %+v", findings)
	}
	m.searchQuery = "canonical"
	m.sel[TabAudit] = 0
	um, _ := m.Update(keyMsg("v"))
	m = um.(Model)
	if !m.showConfirm || m.pending.kind != confirmSecretFix {
		t.Fatalf("v should open secret fix confirm: show=%v kind=%v status=%q", m.showConfirm, m.pending.kind, m.statusMsg)
	}
	if m.pending.envVar != "GITHUB_TOKEN" || m.pending.secretSource != "env" || m.pending.serverName != "gh" {
		t.Errorf("secret fix pending wrong: %+v", m.pending)
	}
	if strings.Contains(m.pending.desc, "ghp_") {
		t.Error("secret value leaked into confirm description")
	}
	um, _ = m.execPending()
	m = um.(Model)
	got, err := m.sc.CanonicalServer("gh")
	if err != nil || got.Env["GITHUB_TOKEN"] != "${GITHUB_TOKEN}" {
		t.Errorf("secret should be replaced with env ref: %+v err=%v", got, err)
	}
}

func TestSyncPreviewPerServerChangesAndProjectScope(t *testing.T) {
	home := t.TempDir()
	claude := config.FindToolByName("claude")
	writeFile(t, claude.GetMCPServersPath(home), `{"mcpServers":{"fs":{"command":"old"}}}`)
	writeFile(t, home+"/.toolkitbox/canonical.json", `{
		"servers":{"fs":{"name":"fs","command":"npx"},"gh":{"name":"gh","command":"node"}}
	}`)
	sc := scanner.NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	m := graftFull(Model{sc: sc, width: 140, height: 40})
	m.auditMemo = &auditMemo{}
	m.activeTab = TabMCPs
	um, _ := m.Update(keyMsg("S"))
	m = um.(Model)
	if !m.showSync {
		t.Fatal("S should open sync preview")
	}
	if len(m.syncLines) == 0 || !strings.Contains(strings.Join(m.syncLines, " "), "~fs") || !strings.Contains(strings.Join(m.syncLines, " "), "+gh") {
		t.Errorf("sync preview should list per-server changes: %+v", m.syncLines)
	}
	out := m.syncView()
	if !strings.Contains(out, "Changes") || !strings.Contains(out, "Canonical sync (global)") {
		t.Errorf("sync view missing changes/scope:\n%s", out)
	}

	// Project canonical: scope label appears in preview.
	root := t.TempDir()
	writeFile(t, filepath.Join(root, ".toolkitbox", "canonical.json"), `{"servers":{"fs":{"name":"fs","command":"npx"}}}`)
	writeFile(t, filepath.Join(root, ".mcp.json"), `{"mcpServers":{}}`)
	sc.SetProjectRoot(root)
	m.sc = sc
	m.showSync = false
	um, _ = m.Update(keyMsg("S"))
	m = um.(Model)
	if out := m.syncView(); !strings.Contains(out, "Canonical sync (project)") {
		t.Errorf("project sync preview should name its scope:\n%s", out)
	}
}

func TestInstallPickerScopeAndAgents(t *testing.T) {
	if got := marketInstallArgs("owner/repo", "skill", true, []string{"claude-code", "cursor"}); strings.Join(got, " ") != "skills add owner/repo --skill skill -g -a claude-code -a cursor -y" {
		t.Errorf("install args = %v", got)
	}
	if got := skillRemoveArgs("skill", false, "cursor"); strings.Join(got, " ") != "skills remove skill -a cursor -y" {
		t.Errorf("remove args = %v", got)
	}
	m := graftFull(newScannedModel(t, nil))
	m.width, m.height = 140, 40
	m.installItem = scanner.MarketplaceItem{Name: "git-commit", Source: "owner/repo", SkillID: "git-commit"}
	m.installAgents = map[string]bool{}
	// openInstallOptions closes market overlay; start with market open in stack.
	m.showMarket = true
	m.overlays = []overlayFrame{{kind: overlayMarket}}
	m.openInstallOptions(m.installItem)
	if !m.showInstall || m.showMarket {
		t.Fatalf("install picker should open: install=%v market=%v", m.showInstall, m.showMarket)
	}
	um, _ := m.Update(keyMsg("g"))
	m = um.(Model)
	if !m.installGlobal {
		t.Error("g should toggle global scope")
	}
	um, _ = m.Update(keyMsg("down"))
	m = um.(Model)
	if m.installSel != 1 {
		t.Errorf("down should select first agent, got %d", m.installSel)
	}
	um, _ = m.Update(keyMsg(" "))
	m = um.(Model)
	if !m.installAgents["claude-code"] {
		t.Error("space should select claude-code")
	}
	if out := m.installView(); !strings.Contains(out, "-g") || !strings.Contains(out, "-a claude-code") {
		t.Errorf("install view should preview command:\n%s", out)
	}
	um, _ = m.Update(keyMsg("enter"))
	m = um.(Model)
	if !m.showConfirm || m.pending.kind != confirmInstallMarket || !m.pending.installGlobal || len(m.pending.installAgents) != 1 {
		t.Errorf("install confirm wrong: show=%v pending=%+v", m.showConfirm, m.pending)
	}
}

func TestSkillRemoveAndUpdateCommands(t *testing.T) {
	m := graftFull(newScannedModel(t, func(home string) {
		writeFile(t, filepath.Join(home, ".claude", "skills", "lint", "SKILL.md"), "---\nname: lint\ndescription: Lint\n---\n# Lint\n")
	}))
	m.width, m.height = 140, 40
	m.activeTab = TabSkills
	m.setSelection(0)
	if len(m.filteredSkillRefs()) == 0 {
		t.Fatal("fixture skill not scanned")
	}
	um, _ := m.Update(keyMsg("R"))
	m = um.(Model)
	if !m.showConfirm || m.pending.kind != confirmSkillRemove {
		t.Fatalf("R should open skill remove confirm: show=%v kind=%v status=%q", m.showConfirm, m.pending.kind, m.statusMsg)
	}
	if !m.pending.installGlobal || len(m.pending.installAgents) != 1 || m.pending.installAgents[0] != "claude-code" {
		t.Errorf("remove pending wrong: %+v", m.pending)
	}
	um, _ = m.Update(keyMsg("esc"))
	m = um.(Model)
	if m.showConfirm {
		t.Error("esc should cancel remove confirm")
	}
	m.height, m.width = 40, 140
	um, _ = m.Update(keyMsg("U"))
	m = um.(Model)
	if !m.showConfirm || m.pending.kind != confirmSkillsUpdate {
		t.Fatalf("U should open skills update confirm: show=%v kind=%v", m.showConfirm, m.pending.kind)
	}
}

func TestHealthBaselineRegressionsAndAuditCache(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.auditMemo = &auditMemo{}
	m.width, m.height = 140, 40
	m.activeTab = TabMCPs
	srv := m.sc.MCPServers()[0]
	m.sc.SetHealthResult(srv, "ok", "handshake", 5)
	_ = m.auditReport()
	if m.auditMemo == nil || !m.auditMemo.valid {
		t.Fatal("audit cache should populate")
	}
	cachedRev := m.auditMemo.rev
	// Same revision returns cached report.
	_ = m.auditReport()
	if m.auditMemo.rev != cachedRev {
		t.Error("audit cache should reuse same revision")
	}
	// Health changes invalidate the cache.
	m.sc.SetHealthResult(srv, "ok", "handshake", 4)
	_ = m.auditReport()
	if m.auditMemo.rev != m.sc.Revision() {
		t.Error("health change should invalidate audit cache")
	}

	// Baseline: one good probe establishes tools, then two consecutive
	// failures produce a health_regression warning.
	m.regressions = nil
	m.recordHealthBaseline([]config.MCPServer{srv}, []scanner.ProbeResult{{Status: "ok", Message: "ok", Tools: 5}})
	if len(m.regressions) != 0 {
		t.Errorf("first good probe should not regress: %+v", m.regressions)
	}
	fail := []scanner.ProbeResult{{Status: "fail", Message: "down"}}
	m.recordHealthBaseline([]config.MCPServer{srv}, fail)
	m.recordHealthBaseline([]config.MCPServer{srv}, fail)
	if len(m.regressions) != 1 || m.regressions[0].Kind != "health_regression" {
		t.Fatalf("expected one regression finding, got %+v", m.regressions)
	}
	if _, err := os.Stat(filepath.Join(m.sc.Home(), ".toolkitbox", "health-baseline.json")); err != nil {
		t.Errorf("baseline file not saved: %v", err)
	}
	rep := m.auditReport()
	if rep.Summary.Regressions != 1 {
		t.Errorf("audit report regressions = %d", rep.Summary.Regressions)
	}
	found := false
	for _, f := range rep.Findings {
		if f.Kind == "health_regression" {
			found = true
		}
	}
	if !found {
		t.Error("health_regression should appear in Audit findings")
	}
}

func TestServerEditorViewFitsNarrowTerminal(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.width, m.height = 80, 30
	m.activeTab = TabMCPs
	um, _ := m.Update(keyMsg("n"))
	m = um.(Model)
	out := m.serverEditView()
	for _, line := range strings.Split(out, "\n") {
		if w := lipgloss.Width(line); m.width > 0 && w > m.width {
			t.Errorf("server editor line exceeds terminal width (%d > %d): %q", w, m.width, line)
		}
	}
	if !strings.Contains(out, "canonical.json") {
		t.Errorf("editor should explain write scope:\n%s", out)
	}
}
