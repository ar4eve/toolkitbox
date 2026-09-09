package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toolkitbox/toolkitbox/internal/config"
)

func writeAgentFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAgentStem(t *testing.T) {
	cases := map[string][2]any{
		"plan.md":             {"plan", true},
		"review.agent.md":     {"review", true},
		"old.md.disabled":     {"old", false},
		"x.agent.md.disabled": {"x", false},
		"notes.txt":           {"", false},
		".md":                 {"", false},
		"README":              {"", false},
	}
	for base, want := range cases {
		name, enabled := agentStem(base)
		if name != want[0].(string) || enabled != want[1].(bool) {
			t.Errorf("%s: got (%q,%v), want (%q,%v)", base, name, enabled, want[0], want[1])
		}
	}
}

func TestScanAgents(t *testing.T) {
	home := t.TempDir()
	writeAgentFile(t, filepath.Join(home, ".config", "opencode", "agents", "plan.md"),
		"---\ndescription: Plans big refactors\nmode: primary\n---\n# plan\n")
	writeAgentFile(t, filepath.Join(home, ".config", "opencode", "agents", "old.md.disabled"),
		"---\ndescription: Legacy helper\n---\n")
	writeAgentFile(t, filepath.Join(home, ".copilot", "agents", "reviewer.agent.md"),
		"---\ndescription: Reviews diffs\n---\n")

	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	byName := map[string]config.Agent{}
	for _, a := range sc.Agents() {
		byName[a.Tool+"/"+a.Name] = a
	}
	plan, ok := byName["opencode/plan"]
	if !ok || !plan.Enabled || plan.Description != "Plans big refactors" {
		t.Errorf("plan agent wrong: %+v", plan)
	}
	if old, ok := byName["opencode/old"]; !ok || old.Enabled {
		t.Errorf("disabled agent should read off: %+v", old)
	}
	if _, ok := byName["copilot/reviewer"]; !ok {
		t.Error("copilot .agent.md not scanned")
	}
}

func TestScanAgentsRespectsDisabledFrontmatter(t *testing.T) {
	home := t.TempDir()
	writeAgentFile(t, filepath.Join(home, ".config", "opencode", "agents", "x.md"),
		"---\ndescription: X\ndisabled: true\n---\n")
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	if len(sc.Agents()) != 1 || sc.Agents()[0].Enabled {
		t.Errorf("disabled:true frontmatter should read off: %+v", sc.Agents())
	}
}

func TestApplyAgentToggleAndUndo(t *testing.T) {
	home := t.TempDir()
	writeAgentFile(t, filepath.Join(home, ".config", "opencode", "agents", "plan.md"),
		"---\ndescription: Plans\n---\n")
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	ag := sc.Agents()[0]
	if err := sc.ApplyAgentToggle(ag, false); err != nil {
		t.Fatal(err)
	}
	if sc.Agents()[0].Enabled {
		t.Error("agent should be off after toggle")
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "opencode", "agents", "plan.md.disabled")); err != nil {
		t.Error("rename missing")
	}
	if desc, err := sc.UndoLast(); err != nil || !strings.Contains(desc, "plan") {
		t.Errorf("undo failed: %q %v", desc, err)
	}
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	if len(sc.Agents()) != 1 || !sc.Agents()[0].Enabled {
		t.Errorf("undo should restore: %+v", sc.Agents())
	}
}

func TestCopilotToolsGate(t *testing.T) {
	fields := map[string]any{
		"command": "npx", "tools": []any{},
	}
	srv, ok := parseServerEntry(fields, "gh", "copilot", true)
	if !ok || srv.Enabled {
		t.Errorf("tools:[] should parse as disabled: %+v", srv)
	}
	fields["tools"] = []any{"*"}
	srv, _ = parseServerEntry(fields, "gh", "copilot", true)
	if !srv.Enabled {
		t.Error("tools:[*] should parse as enabled")
	}

	home := t.TempDir()
	copilot := config.FindToolByName("copilot")
	writeTestFile(t, copilot.GetMCPServersPath(home),
		`{"mcpServers": {"gh": {"command": "npx"}}}`)
	if _, err := ToggleMCPServerInFile(home, copilot.GetMCPServersPath(home), copilot.Format, copilot.Name, "gh", false, true, nil); err != nil {
		t.Fatal(err)
	}
	out := readTestFile(t, copilot.GetMCPServersPath(home))
	if !strings.Contains(out, `"tools"`) || strings.Contains(out, `"disabled"`) {
		t.Errorf("copilot disable must use tools:[], not disabled:\n%s", out)
	}
	if _, err := ToggleMCPServerInFile(home, copilot.GetMCPServersPath(home), copilot.Format, copilot.Name, "gh", true, true, nil); err != nil {
		t.Fatal(err)
	}
	if out := readTestFile(t, copilot.GetMCPServersPath(home)); strings.Contains(out, `"tools"`) {
		t.Errorf("copilot enable must remove tools key:\n%s", out)
	}
}

func TestHeadersParsedAndComparedByKey(t *testing.T) {
	fields := map[string]any{
		"url":     "https://x.test/mcp",
		"headers": map[string]any{"Authorization": "Bearer secret"},
	}
	srv, ok := parseServerEntry(fields, "r", "opencode", false)
	if !ok || srv.Headers["Authorization"] != "Bearer secret" {
		t.Errorf("headers not parsed: %+v", srv)
	}
	a := config.MCPServer{Name: "r", URL: "https://x.test/mcp", Headers: map[string]string{"Authorization": "Bearer one"}}
	b := config.MCPServer{Name: "r", URL: "https://x.test/mcp", Headers: map[string]string{"Authorization": "Bearer two"}}
	if canonicalServerDef(a) != canonicalServerDef(b) {
		t.Error("rotated token values must not read as drift (keys compared only)")
	}
	c := config.MCPServer{Name: "r", URL: "https://x.test/mcp", Headers: map[string]string{"X-Other": "v"}}
	if canonicalServerDef(a) == canonicalServerDef(c) {
		t.Error("differing header keys must read as drift")
	}
}

func TestOpencodeNestedServersShape(t *testing.T) {
	home := t.TempDir()
	opencode := config.FindToolByName("opencode")
	writeTestFile(t, opencode.GetMCPServersPath(home),
		`{"mcp": {"servers": {"a": {"command": "x", "enabled": true}}}}`)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range sc.MCPServers() {
		if m.Tool == "opencode" && m.Name == "a" {
			found = true
		}
	}
	if !found {
		t.Error("mcp.servers.<name> (V2 shape) not scanned")
	}
}

func TestCrushSkillToggle(t *testing.T) {
	home := t.TempDir()
	crush := config.FindToolByName("crush")
	writeTestFile(t, crush.GetMCPServersPath(home),
		`{"mcp": {}, "disabled_skills": ["stale"]}`)
	dir := filepath.Join(home, ".config", "crush", "skills", "stale")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, "SKILL.md"), "---\ndescription: Stale\n---\n")
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	var sk config.Skill
	for _, s := range sc.Skills() {
		if s.Tool == "crush" && s.Name == "stale" {
			sk = s
		}
	}
	if sk.Name == "" || sk.Enabled {
		t.Fatalf("disabled_skills should read off: %+v", sk)
	}
	if err := sc.ApplySkillToggle(sk, true); err != nil {
		t.Fatal(err)
	}
	if out := readTestFile(t, crush.GetMCPServersPath(home)); strings.Contains(out, "stale") {
		t.Errorf("enable should remove from disabled_skills:\n%s", out)
	}
	if fileExists(filepath.Join(dir, "SKILL.md.disabled")) {
		t.Error("official toggle must not rename the file")
	}
}

func TestCodexSkillToggle(t *testing.T) {
	home := t.TempDir()
	codex := config.FindToolByName("codex")
	cfgPath := codex.GetMCPServersPath(home)
	skillDir := filepath.Join(home, ".codex", "skills", "lint")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(skillDir, "SKILL.md"), "---\ndescription: Lint\n---\n")
	writeTestFile(t, cfgPath, "[mcp_servers]\n\n[[skills.config]]\npath = \""+skillDir+"\"\nenabled = false\n")
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	var sk config.Skill
	for _, s := range sc.Skills() {
		if s.Tool == "codex" && s.Name == "lint" {
			sk = s
		}
	}
	if sk.Name == "" || sk.Enabled {
		t.Fatalf("skills.config enabled=false should read off: %+v", sk)
	}
	t.Setenv("TOOLKITBOX_ALLOW_COMMENT_STRIP", "1")
	if err := sc.ApplySkillToggle(sk, true); err != nil {
		t.Fatal(err)
	}
	if out := readTestFile(t, cfgPath); !strings.Contains(out, "enabled = true") {
		t.Errorf("enable should flip skills.config:\n%s", out)
	}
}
