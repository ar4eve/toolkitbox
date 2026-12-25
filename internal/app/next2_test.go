package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ar4eve/toolkitbox/internal/baseline"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func TestToolNamesSearchDetailPickerAndWarnings(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.width, m.height = 140, 40
	m.activeTab = TabMCPs
	m.setSelection(0)
	srv := m.sc.MCPServers()[findMCPServerIndex(m, "gh")]
	m.sc.SetHealthResultNames(srv, "ok", "2 tools", 2, []string{"create_issue", "search_repos"})
	m.searchQuery = "create_issue"
	if refs := m.filteredMCPRefs(); len(refs) != 1 || m.sc.MCPServers()[refs[0].idx].Name != "gh" {
		t.Fatalf("search by discovered tool name failed: %+v", refs)
	}
	m.searchQuery = ""
	detail := strings.Join(detailMCP(m, findMCPServerIndex(m, "gh"), 100), "\n")
	if !strings.Contains(detail, "create_issue") || !strings.Contains(detail, "Tool list") {
		t.Errorf("MCP detail missing tool names:\n%s", detail)
	}

	// Filter picker: focus known list, toggle first tool into allowlist.
	m.activeTab = TabMCPs
	m.setSelection(findMCPServerIndex(m, "gh"))
	um, _ := m.Update(keyMsg("f"))
	m = um.(Model)
	if !m.showToolFilter || len(m.toolFilterKnown) != 2 {
		t.Fatalf("tool filter picker missing known names: %+v", m.toolFilterKnown)
	}
	um, _ = m.Update(keyMsg("tab"))
	m = um.(Model)
	um, _ = m.Update(keyMsg("tab"))
	m = um.(Model)
	if m.toolFilterFocus != 2 {
		t.Fatalf("tab should focus known list, focus=%d", m.toolFilterFocus)
	}
	um, _ = m.Update(keyMsg(" "))
	m = um.(Model)
	if got := m.toolFilterAllow.Value(); got != "create_issue" {
		t.Errorf("space should add first known tool to allowlist, got %q", got)
	}
	view := m.toolFilterView()
	if !strings.Contains(view, "[x] create_issue") {
		t.Errorf("picker should show checked tool:\n%s", view)
	}
	// Unknown name warns live and on save.
	m.toolFilterAllow.SetValue("create_issue, bogus_tool")
	if view := m.toolFilterView(); !strings.Contains(view, "unknown tool") || !strings.Contains(view, "bogus_tool") {
		t.Errorf("unknown tool warning missing:\n%s", view)
	}
	um, _ = m.Update(keyMsg("enter"))
	m = um.(Model)
	if m.showToolFilter {
		t.Fatal("enter should save and close filter editor")
	}
	if !strings.Contains(m.statusMsg, "unknown tool") {
		t.Errorf("save status should warn about unknown tool: %q", m.statusMsg)
	}
	cs, err := m.sc.CanonicalServer("gh")
	if err != nil || len(cs.Tools) != 2 {
		t.Errorf("canonical filter not saved: %+v err=%v", cs, err)
	}
}

func findMCPServerIndex(m Model, name string) int {
	for i, s := range m.sc.MCPServers() {
		if s.Name == name {
			return i
		}
	}
	return 0
}

func TestToolDetailBudgetBreakdown(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.width, m.height = 140, 40
	for _, s := range m.sc.MCPServers() {
		switch s.Name {
		case "fs":
			m.sc.SetHealthResultNames(s, "ok", "12 tools", 12, nil)
		case "gh":
			m.sc.SetHealthResultNames(s, "ok", "20 tools", 20, nil)
		}
	}
	idx := 0
	for i, t := range m.sc.Snapshot().Tools {
		if t.Name == "claude" {
			idx = i
			break
		}
	}
	out := strings.Join(detailTool(m, idx, 100), "\n")
	for _, want := range []string{"By server", "gh 20", "fs 12", "over budget"} {
		if !strings.Contains(out, want) {
			t.Errorf("tool detail missing %q:\n%s", want, out)
		}
	}
}

func TestSyncPreviewFullDiffAndCtrlSRequiresPreview(t *testing.T) {
	home := t.TempDir()
	claudePath := config.FindToolByName("claude").GetMCPServersPath(home)
	writeFile(t, claudePath, `{"mcpServers":{}}`)
	writeFile(t, home+"/.toolkitbox/canonical.json", `{"servers":{"fs":{"name":"fs","command":"npx"}}}`)
	sc := scanner.NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	m := graftFull(Model{sc: sc, width: 140, height: 40, auditMemo: &auditMemo{}})

	// Direct ctrl+s now previews first instead of applying blindly.
	um, _ := m.Update(keyMsg("ctrl+s"))
	m = um.(Model)
	if !m.showSync {
		t.Fatal("ctrl+s without preview should open preview")
	}
	if strings.Contains(readFileT(t, claudePath), `"fs"`) {
		t.Fatal("preview step must not write configs")
	}
	um, _ = m.Update(keyMsg("d"))
	m = um.(Model)
	if !m.syncFull || !strings.Contains(m.syncView(), "Changes (full)") {
		t.Errorf("d should toggle full diff view:\n%s", m.syncView())
	}
	um, _ = m.Update(keyMsg("ctrl+s"))
	m = um.(Model)
	if m.showSync {
		t.Fatal("second ctrl+s should apply and close preview")
	}
	if !strings.Contains(readFileT(t, claudePath), `"fs"`) {
		t.Errorf("apply did not write claude config:\n%s", readFileT(t, claudePath))
	}
	if !strings.Contains(m.statusMsg, "whole sync") {
		t.Errorf("apply status should mention batch undo: %q", m.statusMsg)
	}
}

func readFileT(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestClientOnlySecretFixRoutingAndUndo(t *testing.T) {
	home := t.TempDir()
	claudePath := config.FindToolByName("claude").GetMCPServersPath(home)
	writeFile(t, claudePath, `{"mcpServers":{"gh":{"command":"npx","env":{"GITHUB_TOKEN":"token-value-abc"}}}}`)
	sc := scanner.NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	m := graftFull(Model{sc: sc, width: 140, height: 40, auditMemo: &auditMemo{}})
	m.activeTab = TabAudit
	findings := m.auditFindings()
	secretIdx := -1
	for i, f := range findings {
		if f.Kind == "secret" && f.Tool == "claude" {
			secretIdx = i
			break
		}
	}
	if secretIdx < 0 {
		t.Fatalf("secret finding missing: %+v", findings)
	}
	// point selection at the secret finding via filtering
	m.searchQuery = "claude"
	m.sel[TabAudit] = 0
	detail := detailAudit(m, secretIdx, 100)
	if !strings.Contains(strings.Join(detail, "\n"), "claude config") {
		t.Errorf("detail should name client target:\n%s", strings.Join(detail, "\n"))
	}
	um, _ := m.Update(keyMsg("v"))
	m = um.(Model)
	if !m.showConfirm || m.pending.kind != confirmClientSecretFix || !m.pending.secretClient {
		t.Fatalf("v should route to client fix: show=%v kind=%v status=%q", m.showConfirm, m.pending.kind, m.statusMsg)
	}
	if strings.Contains(m.pending.label+m.pending.desc, "token-value-abc") {
		t.Errorf("secret leaked in confirm: %s %s", m.pending.label, m.pending.desc)
	}
	um, _ = m.execPending()
	m = um.(Model)
	out := readFileT(t, claudePath)
	if strings.Contains(out, "token-value-abc") || !strings.Contains(out, `${GITHUB_TOKEN}`) {
		t.Fatalf("client config not sanitized:\n%s", out)
	}
	if _, err := m.sc.UndoLast(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readFileT(t, claudePath), "token-value-abc") {
		t.Errorf("undo should restore client literal")
	}
}

func TestProfileEditRenameToolsAndActive(t *testing.T) {
	home := t.TempDir()
	writeFile(t, home+"/.toolkitbox/canonical.json", `{
		"servers":{"fs":{"name":"fs","command":"npx"},"gh":{"name":"gh","command":"node"}},
		"profiles":{"work":{"servers":["fs"],"tools":["claude"],"description":"old"}},
		"active_profile":"work"
	}`)
	claudePath := config.FindToolByName("claude").GetMCPServersPath(home)
	writeFile(t, claudePath, `{"mcpServers":{}}`)
	sc := scanner.NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	m := graftFull(Model{sc: sc, width: 140, height: 40, auditMemo: &auditMemo{}})
	um, _ := m.Update(keyMsg("P"))
	m = um.(Model)
	if !m.showProfiles {
		t.Fatal("P should open profiles")
	}
	um, _ = m.Update(keyMsg("j"))
	m = um.(Model)
	um, _ = m.Update(keyMsg("e"))
	m = um.(Model)
	if !m.profileEditing || len(m.profileEditFields) != 4 {
		t.Fatalf("e should open profile editor: editing=%v fields=%d err=%q", m.profileEditing, len(m.profileEditFields), m.profileErr)
	}
	m.profileEditFields[0].SetValue("day")
	m.profileEditFields[1].SetValue("day job")
	m.profileEditFields[2].SetValue("fs, gh")
	m.profileEditFields[3].SetValue("claude, cursor")
	um, _ = m.Update(keyMsg("enter"))
	m = um.(Model)
	if m.profileEditing {
		t.Fatalf("enter should save profile edit, err=%q", m.profileErr)
	}
	profiles, active, err := m.sc.CanonicalProfiles()
	if err != nil || len(profiles) != 1 || profiles[0].Name != "day" || active != "day" {
		t.Fatalf("profile edit wrong: %+v active=%q err=%v", profiles, active, err)
	}
	if len(profiles[0].Servers) != 2 || len(profiles[0].Tools) != 2 || profiles[0].Description != "day job" {
		t.Errorf("profile fields wrong: %+v", profiles[0])
	}
	if view := m.profilesView(); !strings.Contains(view, "tools: claude,cursor") {
		t.Errorf("profiles view should show target tools:\n%s", view)
	}
}

func TestProjectInitCommandAndScopeBadge(t *testing.T) {
	home := t.TempDir()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, ".mcp.json"), `{"mcpServers":{"proj":{"command":"npx","args":["proj"]}}}`)
	sc := scanner.NewWithHome(home)
	sc.SetProjectRoot(root)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	m := graftFull(Model{sc: sc, width: 140, height: 40, auditMemo: &auditMemo{}})
	um, _ := m.Update(keyMsg("C"))
	m = um.(Model)
	if !m.showConfirm || m.pending.kind != confirmProjectInit {
		t.Fatalf("C should open project init confirm: show=%v kind=%v status=%q", m.showConfirm, m.pending.kind, m.statusMsg)
	}
	if !strings.Contains(m.pending.desc, "1 project-scope server") {
		t.Errorf("confirm desc = %q", m.pending.desc)
	}
	um, _ = m.execPending()
	m = um.(Model)
	path := filepath.Join(root, ".toolkitbox", "canonical.json")
	if out := readFileT(t, path); !strings.Contains(out, `"proj"`) {
		t.Errorf("project canonical not created:\n%s", out)
	}
	if scope := m.sc.CanonicalScope(); scope != "project" {
		t.Fatalf("scope = %q", scope)
	}
	left, _ := m.statusContext()
	if !strings.Contains(left, "canonical:project") {
		t.Errorf("status context missing scope badge: %q", left)
	}
}

func TestServerJSONImportEditorTestAndDuplicateWarning(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.width, m.height = 140, 40
	m.activeTab = TabMCPs
	if err := m.sc.SaveCanonicalServer("dup", config.MCPServer{Command: "npx"}); err != nil {
		t.Fatal(err)
	}
	um, _ := m.Update(keyMsg("I"))
	m = um.(Model)
	if !m.showServerImport {
		t.Fatal("I should open import overlay")
	}
	m.serverImportInput.SetValue(`{"mcpServers":{"imported":{"command":"npx","args":["-y","imp"],"env":{"TOKEN":"${TOKEN}"}}}}`)
	um, _ = m.Update(keyMsg("enter"))
	m = um.(Model)
	if !m.showServerEdit || m.serverFields[0].Value() != "imported" {
		t.Fatalf("import should open editor prefilled: show=%v name=%q err=%q", m.showServerEdit, m.serverFields[0].Value(), m.statusMsg)
	}
	m.serverFields[0].SetValue("gh")
	if !strings.Contains(m.serverEditView(), "exists in 1 client copy") {
		t.Errorf("duplicate snapshot warning missing:\n%s", m.serverEditView())
	}
	m.serverFields[0].SetValue("imported")
	// Save imported server.
	um, _ = m.Update(keyMsg("enter"))
	m = um.(Model)
	if got, err := m.sc.CanonicalServer("imported"); err != nil || len(got.Args) != 2 || got.Env["TOKEN"] != "${TOKEN}" {
		t.Errorf("imported server not saved correctly: %+v err=%v", got, err)
	}

	// Duplicate canonical warning + test connection result rendering.
	um, _ = m.Update(keyMsg("n"))
	m = um.(Model)
	m.serverFields[0].SetValue("dup")
	m.serverFields[1].SetValue("npx")
	if note := m.serverDuplicateNote(); !strings.Contains(note, "replaces existing canonical entry") {
		t.Errorf("duplicate canonical warning = %q", note)
	}
	um, _ = m.Update(keyMsg("ctrl+t"))
	m = um.(Model)
	if !m.serverTestPending {
		t.Error("ctrl+t should mark test pending")
	}
	um, m2 := m.Update(serverEditTestMsg{res: scanner.ProbeResult{Status: "ok", Message: "3 tools · fake"}})
	m = um.(Model)
	_ = m2
	if !strings.Contains(m.serverEditView(), "Test: ok · 3 tools") {
		t.Errorf("test result not shown:\n%s", m.serverEditView())
	}

	// Invalid JSON keeps overlay open with error.
	m.showServerEdit = false
	m.serverFields = nil
	m.openServerImport()
	m.serverImportInput.SetValue("{bad")
	um, _ = m.Update(keyMsg("enter"))
	m = um.(Model)
	if !m.showServerImport || !strings.Contains(m.serverImportErr, "invalid JSON") {
		t.Errorf("invalid import should error: show=%v err=%q", m.showServerImport, m.serverImportErr)
	}
}

func TestServerPresetsPrefillAndSave(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.width, m.height = 140, 40
	m.activeTab = TabMCPs
	um, _ := m.Update(keyMsg("N"))
	m = um.(Model)
	if !m.showPresets {
		t.Fatal("N should open presets overlay")
	}
	view := m.presetsView()
	if !strings.Contains(view, "pinned npx packages") || !strings.Contains(view, "server-github@2025.4.8") {
		t.Errorf("preset view missing pinned details:\n%s", view)
	}
	um, _ = m.Update(keyMsg("down"))
	m = um.(Model)
	if m.presetSel != 1 {
		t.Fatalf("preset selection = %d", m.presetSel)
	}
	um, _ = m.Update(keyMsg("enter"))
	m = um.(Model)
	if !m.showServerEdit || m.serverFields[0].Value() != "github" {
		t.Fatalf("preset enter should open prefilled editor: show=%v name=%q", m.showServerEdit, m.serverFields[0].Value())
	}
	if got, err := m.sc.CanonicalServer("github"); err == nil || got != nil {
		t.Error("preset must not save before explicit editor save")
	}
	um, _ = m.Update(keyMsg("enter"))
	m = um.(Model)
	got, err := m.sc.CanonicalServer("github")
	if err != nil || got.Command != "npx" || got.Env["GITHUB_PERSONAL_ACCESS_TOKEN"] != "${GITHUB_PERSONAL_ACCESS_TOKEN}" {
		t.Errorf("saved preset wrong: %+v err=%v", got, err)
	}
}

func TestBaselineRegressionsLoadWithoutProbe(t *testing.T) {
	home := t.TempDir()
	writeFile(t, config.FindToolByName("claude").GetMCPServersPath(home), `{"mcpServers":{"a":{"command":"x"}}}`)
	sc := scanner.NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	srv := sc.MCPServers()[0]
	b := baseline.New()
	b.ObserveKey(srv.Key(), scanner.ProbeResult{Status: "ok", Tools: 3, ToolNames: []string{"read", "write"}}, time.Now())
	b.ObserveKey(srv.Key(), scanner.ProbeResult{Status: "fail", Message: "down"}, time.Now())
	b.ObserveKey(srv.Key(), scanner.ProbeResult{Status: "fail", Message: "down"}, time.Now())
	if err := baseline.Save(home, b); err != nil {
		t.Fatal(err)
	}
	m := graftFull(Model{sc: sc, width: 140, height: 40, auditMemo: &auditMemo{}})
	m.loadBaselineRegressions()
	if len(m.regressions) != 1 || m.regressions[0].Kind != "health_regression" {
		t.Fatalf("regressions not loaded: %+v", m.regressions)
	}
	if rep := m.auditReport(); rep.Summary.Regressions != 1 {
		t.Errorf("audit summary regressions = %d", rep.Summary.Regressions)
	}
	loaded, err := baseline.Load(home)
	if err != nil || len(loaded.Servers[srv.Key()].ToolNames) != 2 {
		t.Errorf("baseline tool names not persisted: %+v err=%v", loaded, err)
	}
}

func TestInvalidSettingsWarningInNew(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".toolkitbox"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".toolkitbox", "config.json"), []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := New()
	if !strings.Contains(m.statusMsg, "config.json invalid") {
		t.Errorf("invalid settings should surface startup warning: %q", m.statusMsg)
	}
}
