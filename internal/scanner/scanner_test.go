package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toolkitbox/toolkitbox/internal/config"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const claudeConfig = `{
  "mcpServers": {
    "fs": {"command": "npx", "args": ["-y", "server-fs"], "env": {"ROOT": "/tmp"}},
    "gh": {"command": "node", "args": ["gh.js"]}
  },
  "themeSetting": "dark"
}
`

func setupHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	claude := config.FindToolByName("claude")
	writeTestFile(t, claude.GetMCPServersPath(home), claudeConfig)
	skillsDir := filepath.Join(home, ".claude", "skills")
	writeTestFile(t, filepath.Join(skillsDir, "web-design", "SKILL.md"),
		"---\ndescription: Design polished web UIs\n---\n# web-design\n")
	writeTestFile(t, filepath.Join(skillsDir, "legacy-skill", "SKILL.md.disabled"), "# old skill\n")
	return home
}

func TestScanAllDetectsServersAndSkills(t *testing.T) {
	home := setupHome(t)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}

	var claude *config.Tool
	for i := range sc.Tools() {
		if sc.Tools()[i].Name == "claude" {
			claude = &sc.Tools()[i]
		}
	}
	if claude == nil || !claude.Installed {
		t.Fatalf("claude tool not detected: %+v", claude)
	}
	if len(claude.MCPServers) != 2 || claude.EnabledMCPCount != 2 {
		t.Errorf("mcp detection wrong: %+v", claude.MCPServers)
	}
	if claude.EnabledSkillCount != 1 || len(claude.Skills) != 2 {
		t.Errorf("skill detection wrong: enabled=%d total=%d", claude.EnabledSkillCount, len(claude.Skills))
	}

	var legacy *config.Skill
	for i := range sc.Skills() {
		if sc.Skills()[i].Name == "legacy-skill" {
			legacy = &sc.Skills()[i]
		}
	}
	if legacy == nil || legacy.Enabled {
		t.Errorf("disabled skill misdetected: %+v", legacy)
	}
	if sc.Snapshot().Errors == nil {
		t.Error("errors slice should be initialized")
	}
}

func TestScanAllMalformedEntryDoesNotPanic(t *testing.T) {
	home := t.TempDir()
	cursor := config.FindToolByName("cursor")
	writeTestFile(t, cursor.GetMCPServersPath(home),
		`{"mcpServers": {"broken": "not-an-object", "ok": {"command": "x"}}}`)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range sc.MCPServers() {
		if m.Name == "ok" && m.Command == "x" {
			found = true
		}
		if m.Name == "broken" {
			t.Error("malformed entry should be skipped")
		}
	}
	if !found {
		t.Error("valid entry lost alongside malformed one")
	}
}

func TestApplyMCPToggleJSONPreservesSiblings(t *testing.T) {
	home := setupHome(t)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}

	if err := sc.ApplyMCPToggle("claude", "fs", false); err != nil {
		t.Fatalf("toggle failed: %v", err)
	}

	out := readTestFile(t, config.FindToolByName("claude").GetMCPServersPath(home))
	if !strings.Contains(out, `"enabled": false`) {
		t.Errorf("fs should be disabled in file:\n%s", out)
	}
	if !strings.Contains(out, `"themeSetting": "dark"`) {
		t.Errorf("sibling root key lost:\n%s", out)
	}
	if !strings.Contains(out, `"gh"`) {
		t.Errorf("sibling server lost:\n%s", out)
	}

	for _, m := range sc.MCPServers() {
		if m.Tool == "claude" && m.Name == "fs" && m.Enabled {
			t.Error("in-memory state not updated")
		}
	}
	for _, tool := range sc.Tools() {
		if tool.Name == "claude" && tool.EnabledMCPCount != 1 {
			t.Errorf("count not updated: %d", tool.EnabledMCPCount)
		}
	}

	desc, ok := sc.HistoryTopDesc()
	if !ok || !strings.Contains(desc, "Disable fs") {
		t.Errorf("history desc wrong: %q ok=%v", desc, ok)
	}
	if _, err := sc.UndoLast(); err != nil {
		t.Fatalf("undo failed: %v", err)
	}
	restored := readTestFile(t, config.FindToolByName("claude").GetMCPServersPath(home))
	if restored != claudeConfig {
		t.Errorf("undo did not restore original bytes:\ngot:  %s\nwant: %s", restored, claudeConfig)
	}
}

func TestApplyMCPToggleDisabledKeyConvention(t *testing.T) {
	home := t.TempDir()
	cursor := config.FindToolByName("cursor")
	path := cursor.GetMCPServersPath(home)
	writeTestFile(t, path, `{"mcpServers": {"db": {"command": "pg"}}}`)

	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	if err := sc.ApplyMCPToggle("cursor", "db", false); err != nil {
		t.Fatal(err)
	}
	out := readTestFile(t, path)
	if !strings.Contains(out, `"disabled": true`) {
		t.Errorf("expected disabled:true convention written:\n%s", out)
	}
	if strings.Contains(out, `"enabled"`) {
		t.Errorf("opposing key should be removed:\n%s", out)
	}
}

func TestApplyMCPToggleYAMLPreservesComments(t *testing.T) {
	home := t.TempDir()
	continueDef := config.FindToolByName("continue")
	path := continueDef.GetMCPServersPath(home)
	content := "# team defaults live here\nmcpServers:\n  git:\n    command: uvx\n    args:\n      - mcp-server-git\n"
	writeTestFile(t, path, content)

	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	if err := sc.ApplyMCPToggle("continue", "git", false); err != nil {
		t.Fatal(err)
	}
	out := readTestFile(t, path)
	if !strings.Contains(out, "# team defaults live here") {
		t.Errorf("yaml comment destroyed:\n%s", out)
	}
	if !strings.Contains(out, "enabled: false") {
		t.Errorf("yaml toggle missing:\n%s", out)
	}
}

func TestApplyMCPToggleTOML(t *testing.T) {
	home := t.TempDir()
	codex := config.FindToolByName("codex")
	path := codex.GetMCPServersPath(home)
	writeTestFile(t, path, "model = \"gpt-5\"\n\n[mcp_servers.files]\ncommand = \"python\"\n")

	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	if err := sc.ApplyMCPToggle("codex", "files", false); err != nil {
		t.Fatal(err)
	}
	out := readTestFile(t, path)
	if !strings.Contains(out, "gpt-5") {
		t.Errorf("toml sibling lost:\n%s", out)
	}
	if !strings.Contains(out, "enabled = false") {
		t.Errorf("toml toggle missing:\n%s", out)
	}
}

func TestToggleRefusesCommentedJSON(t *testing.T) {
	home := t.TempDir()
	opencode := config.FindToolByName("opencode")
	path := opencode.GetMCPServersPath(home)
	content := "{\n // precious comment\n \"mcpServers\": {\"a\": {\"command\": \"x\"}}\n}"
	writeTestFile(t, path, content)

	_, err := ToggleMCPServerInFile(home, path, opencode.Format, "a", false, false)
	if err == nil {
		t.Fatal("expected refusal for commented config")
	}
	if readTestFile(t, path) != content {
		t.Error("refused toggle must not modify the file")
	}
}

func TestApplySkillToggleAndUndo(t *testing.T) {
	home := setupHome(t)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}

	var skill config.Skill
	for _, s := range sc.Skills() {
		if s.Name == "web-design" && s.Enabled {
			skill = s
		}
	}
	if err := sc.ApplySkillToggle(skill, false); err != nil {
		t.Fatalf("disable skill failed: %v", err)
	}
	disabledPath := filepath.Join(filepath.Dir(skill.Path), "SKILL.md.disabled")
	if !fileExists(disabledPath) {
		t.Error("SKILL.md.disabled not created")
	}
	if fileExists(skill.Path) {
		t.Error("original SKILL.md still present after disable")
	}

	if _, err := sc.UndoLast(); err != nil {
		t.Fatalf("undo failed: %v", err)
	}
	if !fileExists(skill.Path) {
		t.Error("undo did not restore SKILL.md")
	}
	if fileExists(disabledPath) {
		t.Error("disabled variant left behind after undo")
	}
}

func TestComputeDrift(t *testing.T) {
	home := t.TempDir()
	claude := config.FindToolByName("claude")
	cursor := config.FindToolByName("cursor")
	writeTestFile(t, claude.GetMCPServersPath(home),
		`{"mcpServers": {"shared": {"command": "npx"}, "only-claude": {"command": "a"}}}`)
	writeTestFile(t, cursor.GetMCPServersPath(home),
		`{"mcpServers": {"shared": {"command": "bunx"}}}`)

	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}

	drifted := map[string]bool{}
	for _, m := range sc.MCPServers() {
		drifted[m.Name] = m.Drift
	}
	if !drifted["shared"] {
		t.Error("shared server with differing definitions must be flagged")
	}
	if drifted["only-claude"] {
		t.Error("unique server must not be flagged")
	}
	for _, tool := range sc.Tools() {
		switch tool.Name {
		case "claude", "cursor":
			if !tool.HasConfigDrift {
				t.Errorf("%s should carry drift flag", tool.Name)
			}
		default:
			if tool.HasConfigDrift {
				t.Errorf("%s unexpectedly flagged", tool.Name)
			}
		}
	}
}

func TestBackupPruning(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "cfg.json")
	writeTestFile(t, path, "{}")

	for i := 0; i < 14; i++ {
		if _, err := backupFile(home, path); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(config.BackupsDir(home))
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".bak") {
			count++
		}
	}
	if count > maxBackups {
		t.Errorf("backup pruning failed: %d backups kept", count)
	}
}

func TestApplyToolWideToggle(t *testing.T) {
	home := setupHome(t)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	changed, err := sc.ApplyToolWideToggle("claude", false)
	if err != nil || changed != 2 {
		t.Fatalf("tool-wide disable: changed=%d err=%v", changed, err)
	}
	for _, tool := range sc.Tools() {
		if tool.Name == "claude" && tool.EnabledMCPCount != 0 {
			t.Errorf("count wrong after wide toggle: %d", tool.EnabledMCPCount)
		}
	}
}
