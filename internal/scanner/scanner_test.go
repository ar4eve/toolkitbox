package scanner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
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
	if !strings.Contains(out, `"disabledMcpServers": [
    "fs"
  ]`) {
		t.Errorf("claude state-list toggle missing:\n%s", out)
	}
	if strings.Contains(out, `"enabled"`) {
		t.Errorf("claude entries must not gain per-entry state keys:\n%s", out)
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
	if !strings.Contains(out, "disabled: true") {
		t.Errorf("yaml toggle missing (continue uses the disabled convention):\n%s", out)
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

	_, err := ToggleMCPServerInFile(home, path, opencode.Format, opencode.Name, "a", false, false, nil)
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
	if count > backupRetention {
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

func TestOpenCodeJSONCFallbackDetected(t *testing.T) {
	home := t.TempDir()
	writeTestFile(t, filepath.Join(home, ".config", "opencode", "opencode.jsonc"), `{
	// opencode config with comments
	"mcp": {
		"vercel": {"type": "remote", "url": "https://mcp.vercel.com", "enabled": true},
		"broken": {"type": "remote", "url": "https://x.example", "enabled": false}
	}
}`)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}

	var oc *config.Tool
	for i := range sc.Tools() {
		if sc.Tools()[i].Name == "opencode" {
			oc = &sc.Tools()[i]
		}
	}
	if oc == nil || !oc.Installed {
		t.Fatalf("opencode.jsonc fallback not detected")
	}
	if !strings.HasSuffix(oc.ConfigPath, "opencode.jsonc") {
		t.Errorf("config path not resolved to jsonc: %s", oc.ConfigPath)
	}
	if len(oc.MCPServers) != 2 || oc.EnabledMCPCount != 1 {
		t.Fatalf("remote servers misdetected: %+v", oc.MCPServers)
	}
	byName := map[string]config.MCPServer{}
	for _, s := range oc.MCPServers {
		byName[s.Name] = s
	}
	if byName["vercel"].URL != "https://mcp.vercel.com" || !byName["vercel"].Enabled {
		t.Errorf("vercel url/enabled wrong: %+v", byName["vercel"])
	}
	if byName["broken"].Enabled {
		t.Errorf("disabled remote server should be disabled: %+v", byName["broken"])
	}
}

func TestSkillsFoundWithoutToolConfig(t *testing.T) {
	home := t.TempDir()
	// This test is about skills being found without a config file. Isolate PATH
	// so a locally installed gemini binary can't mark the tool as installed.
	t.Setenv("PATH", t.TempDir())
	config.ResetPathIndex()
	defer config.ResetPathIndex()
	// gemini has no settings.json, but a skills dir exists
	writeTestFile(t, filepath.Join(home, ".gemini", "skills", "helper", "SKILL.md"),
		"# helper\nDoes small things\n")
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	var gemini *config.Tool
	for i := range sc.Tools() {
		if sc.Tools()[i].Name == "gemini" {
			gemini = &sc.Tools()[i]
		}
	}
	if gemini == nil {
		t.Fatal("gemini tool missing")
	}
	if gemini.Installed {
		t.Error("gemini should not be marked installed without a config file")
	}
	if len(gemini.Skills) != 1 || gemini.EnabledSkillCount != 1 {
		t.Errorf("skills should be found even without config: %+v", gemini.Skills)
	}
}

func TestToolsSortedInstalledFirst(t *testing.T) {
	home := setupHome(t)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	tools := sc.Tools()
	if len(tools) == 0 || !tools[0].Installed {
		t.Fatalf("first tool should be an installed one: %+v", tools[0])
	}
	seenNotInstalled := false
	for _, tl := range tools {
		if !tl.Installed {
			seenNotInstalled = true
		}
		if seenNotInstalled && tl.Installed {
			t.Errorf("installed tool after a not-installed one: %+v", tl)
		}
	}
}

func TestClaudeStateListScanAndToggle(t *testing.T) {
	home := t.TempDir()
	path := config.FindToolByName("claude").GetMCPServersPath(home)
	writeTestFile(t, path, `{"mcpServers": {"a": {"command": "x"}, "b": {"command": "y"}}, "disabledMcpServers": ["a"]}`)

	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	byName := map[string]config.MCPServer{}
	for _, m := range sc.MCPServers() {
		if m.Tool == "claude" {
			byName[m.Name] = m
		}
	}
	if byName["a"].Enabled {
		t.Error("server in disabledMcpServers should scan as disabled")
	}
	if !byName["b"].Enabled {
		t.Error("server not in list should be enabled")
	}

	if err := sc.ApplyMCPToggle("claude", "b", false); err != nil {
		t.Fatal(err)
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(readTestFile(t, path)), &data); err != nil {
		t.Fatal(err)
	}
	list, _ := data["disabledMcpServers"].([]any)
	got := map[string]bool{}
	for _, v := range list {
		got[v.(string)] = true
	}
	if !got["a"] || !got["b"] {
		t.Errorf("expected both a and b in disabledMcpServers: %v", data["disabledMcpServers"])
	}
	if desc, ok := sc.HistoryTopDesc(); !ok || !strings.Contains(desc, "Disable b") {
		t.Errorf("undo history wrong: %q", desc)
	}
	if _, err := sc.UndoLast(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readTestFile(t, path), `["a"]`) {
		t.Errorf("undo should restore the original list:\n%s", readTestFile(t, path))
	}
}

func TestGeminiExcludedListToggle(t *testing.T) {
	home := t.TempDir()
	path := config.FindToolByName("gemini").GetMCPServersPath(home)
	writeTestFile(t, path, `{"theme": "dark", "mcp": {"excluded": ["one"]}, "mcpServers": {"one": {"command": "a"}, "two": {"command": "b"}}}`)

	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	for _, m := range sc.MCPServers() {
		if m.Tool != "gemini" {
			continue
		}
		if m.Name == "one" && m.Enabled {
			t.Error("excluded server should be disabled")
		}
		if m.Name == "two" && !m.Enabled {
			t.Error("non-excluded server should be enabled")
		}
	}

	if err := sc.ApplyMCPToggle("gemini", "two", false); err != nil {
		t.Fatal(err)
	}
	out := readTestFile(t, path)
	if !strings.Contains(out, `"two"`) || !strings.Contains(out, `"one"`) {
		t.Errorf("excluded list should hold both names:\n%s", out)
	}
	if !strings.Contains(out, `"theme": "dark"`) {
		t.Errorf("sibling key lost:\n%s", out)
	}
}

func TestGooseExtensionsConfig(t *testing.T) {
	home := t.TempDir()
	path := config.FindToolByName("goose").GetMCPServersPath(home)
	writeTestFile(t, path, `# goose config
GOOSE_PROVIDER: anthropic
extensions:
  filesystem:
    name: filesystem
    type: stdio
    cmd: npx
    args: ["-y", "server-filesystem"]
    envs:
      ROOT: /tmp
    enabled: true
  remote:
    name: remote
    type: streamable_http
    uri: https://mcp.example.com
    enabled: false
`)

	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	byName := map[string]config.MCPServer{}
	for _, m := range sc.MCPServers() {
		if m.Tool == "goose" {
			byName[m.Name] = m
		}
	}
	fs := byName["filesystem"]
	if fs.Command != "npx" || len(fs.Args) != 2 || fs.Env["ROOT"] != "/tmp" || !fs.Enabled {
		t.Errorf("goose stdio extension parsed wrong: %+v", fs)
	}
	rem := byName["remote"]
	if rem.URL != "https://mcp.example.com" || rem.Enabled {
		t.Errorf("goose remote extension parsed wrong: %+v", rem)
	}

	if err := sc.ApplyMCPToggle("goose", "filesystem", false); err != nil {
		t.Fatal(err)
	}
	out := readTestFile(t, path)
	if !strings.Contains(out, "# goose config") {
		t.Error("goose yaml comment destroyed")
	}
	if !strings.Contains(out, "enabled: false") {
		t.Errorf("goose toggle missing:\n%s", out)
	}
}

func TestContinueListShapedServers(t *testing.T) {
	home := t.TempDir()
	path := config.FindToolByName("continue").GetMCPServersPath(home)
	writeTestFile(t, path, `name: my-config
version: 0.0.1
schema: v1
mcpServers:
  - name: SQLite MCP
    type: stdio
    command: npx
    args: ["-y", "mcp-sqlite"]
  - name: Web
    type: streamable-http
    url: https://mcp.example.com
`)

	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	found := map[string]config.MCPServer{}
	for _, m := range sc.MCPServers() {
		if m.Tool == "continue" {
			found[m.Name] = m
		}
	}
	if found["SQLite MCP"].Command != "npx" {
		t.Errorf("list entry command wrong: %+v", found["SQLite MCP"])
	}
	if found["Web"].URL != "https://mcp.example.com" {
		t.Errorf("list entry url wrong: %+v", found["Web"])
	}

	if err := sc.ApplyMCPToggle("continue", "Web", false); err != nil {
		t.Fatal(err)
	}
	out := readTestFile(t, path)
	if !strings.Contains(out, "disabled: true") {
		t.Errorf("list-shaped yaml toggle missing:\n%s", out)
	}
	if !strings.Contains(out, "name: SQLite MCP") {
		t.Errorf("sibling list entry lost:\n%s", out)
	}
}

func TestZedContextServers(t *testing.T) {
	home := t.TempDir()
	path := config.FindToolByName("zed").GetMCPServersPath(home)
	writeTestFile(t, path, `{
  "theme": "One Dark",
  "context_servers": {
    "mcp-server-github": {"enabled": true, "command": "npx", "args": ["-y", "gh"]},
    "remote-one": {"enabled": false, "url": "https://mcp.example.com"},
    "extension-stub": {"source": "extension", "settings": {"pat": "x"}}
  }
}`)

	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	byName := map[string]config.MCPServer{}
	for _, m := range sc.MCPServers() {
		if m.Tool == "zed" {
			byName[m.Name] = m
		}
	}
	if len(byName) != 2 {
		t.Fatalf("extension stubs must be skipped, got %+v", byName)
	}
	if !byName["mcp-server-github"].Enabled {
		t.Error("enabled zed server wrong")
	}
	if byName["remote-one"].Enabled || byName["remote-one"].URL != "https://mcp.example.com" {
		t.Errorf("disabled zed remote wrong: %+v", byName["remote-one"])
	}
}

func TestOpenCodeCommandArrayAndEnvironment(t *testing.T) {
	home := t.TempDir()
	path := config.FindToolByName("opencode").GetMCPServersPath(home)
	writeTestFile(t, path, `{"mcp": {
		"local-one": {"type": "local", "command": ["npx", "-y", "pkg"], "environment": {"K": "V"}, "enabled": true},
		"remote-one": {"type": "remote", "url": "https://x.example", "enabled": false}
	}}`)

	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	byName := map[string]config.MCPServer{}
	for _, m := range sc.MCPServers() {
		if m.Tool == "opencode" {
			byName[m.Name] = m
		}
	}
	lo := byName["local-one"]
	if lo.Command != "npx" || len(lo.Args) != 2 || lo.Args[1] != "pkg" || lo.Env["K"] != "V" {
		t.Errorf("opencode array command parsed wrong: %+v", lo)
	}
	if byName["remote-one"].Enabled {
		t.Error("opencode remote disabled state wrong")
	}
}

func TestWindsurfServerUrlAlias(t *testing.T) {
	home := t.TempDir()
	path := config.FindToolByName("windsurf").GetMCPServersPath(home)
	writeTestFile(t, path, `{"mcpServers": {
		"remote": {"serverUrl": "https://windsurf.example", "disabled": true},
		"local": {"command": "node", "args": ["srv.js"]}
	}}`)

	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	byName := map[string]config.MCPServer{}
	for _, m := range sc.MCPServers() {
		if m.Tool == "windsurf" {
			byName[m.Name] = m
		}
	}
	if byName["remote"].URL != "https://windsurf.example" || byName["remote"].Enabled {
		t.Errorf("serverUrl/disabled wrong: %+v", byName["remote"])
	}
	if !byName["local"].Enabled {
		t.Error("local windsurf server should default enabled")
	}
}

func TestBinaryDetection(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "fakecli"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	config.ResetPathIndex()
	defer config.ResetPathIndex()

	def := config.ToolDefinition{Name: "t", DisplayName: "T", BinaryNames: []string{"fakecli"}}
	if !def.BinaryOnPath() {
		t.Error("binary on PATH not detected")
	}
	def2 := config.ToolDefinition{Name: "t2", DisplayName: "T2", BinaryNames: []string{"nope"}}
	if def2.BinaryOnPath() {
		t.Error("missing binary detected as present")
	}
	if !(config.ToolDefinition{Name: "t3", BinaryNames: []string{"", "fakecli"}}).BinaryOnPath() {
		t.Error("empty binary name should be skipped, real one matched")
	}
}
