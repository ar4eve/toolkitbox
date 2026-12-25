package scanner

import (
	"path/filepath"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func TestNewToolAdaptersScan(t *testing.T) {
	home := t.TempDir()
	writeTestFile(t, filepath.Join(home, ".kiro", "settings", "mcp.json"), `{"mcpServers":{"kiro-srv":{"command":"npx"}}}`)
	writeTestFile(t, filepath.Join(home, ".junie", "mcp", "mcp.json"), `{"mcpServers":{"junie-srv":{"command":"npx"}}}`)
	writeTestFile(t, filepath.Join(home, ".openhands", "mcp.json"), `{"mcpServers":{"oh-srv":{"command":"npx"}}}`)
	writeTestFile(t, filepath.Join(home, ".warp", ".mcp.json"), `{"mcpServers":{"warp-srv":{"command":"npx"}}}`)
	writeTestFile(t, filepath.Join(home, ".gemini", "config", "mcp_config.json"), `{"mcpServers":{"ag-srv":{"command":"npx"}}}`)
	writeTestFile(t, filepath.Join(home, ".config", "amp", "settings.json"), `{"amp.mcpServers":{"amp-srv":{"command":"npx"}}}`)
	writeTestFile(t, filepath.Join(home, ".hermes", "config.yaml"), "mcp_servers:\n  hermes-srv:\n    command: npx\n")
	writeTestFile(t, filepath.Join(home, ".vibe", "config.toml"), "[[mcp_servers]]\nname = \"vibe-srv\"\ncommand = \"npx\"\n")
	writeTestFile(t, filepath.Join(home, ".openclaw", "openclaw.json"), `{"mcp":{"servers":{"claw-srv":{"command":"npx"}}}}`)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"kiro": "kiro-srv", "junie": "junie-srv", "openhands": "oh-srv",
		"warp": "warp-srv", "antigravity": "ag-srv", "amp": "amp-srv", "hermes": "hermes-srv",
		"vibe": "vibe-srv", "openclaw": "claw-srv",
	}
	for _, tool := range sc.Tools() {
		name, ok := want[tool.Name]
		if !ok {
			continue
		}
		found := false
		for _, m := range tool.MCPServers {
			if m.Name == name {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: missing server %q (got %+v)", tool.Name, name, tool.MCPServers)
		}
		delete(want, tool.Name)
	}
	if len(want) != 0 {
		t.Errorf("tools not found in snapshot: %v", want)
	}
}

func TestAmpAndHermesCanonicalSpecs(t *testing.T) {
	ampDef := config.FindToolByName("amp")
	if ampDef == nil {
		t.Fatal("amp definition missing")
	}
	spec := canonicalSpecFor(*ampDef, map[string]any{})
	if spec.root != "amp.mcpServers" {
		t.Errorf("amp root = %q", spec.root)
	}
	hermesDef := config.FindToolByName("hermes")
	if hermesDef == nil {
		t.Fatal("hermes definition missing")
	}
	spec = canonicalSpecFor(*hermesDef, map[string]any{})
	if spec.root != "mcp_servers" {
		t.Errorf("hermes root = %q", spec.root)
	}
}
