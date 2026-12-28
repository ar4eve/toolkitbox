package audit

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func TestBuildIncludesCapabilitySummariesWithoutSecrets(t *testing.T) {
	const token = "ghp_abcdefghijklmnopqrstuvwxyz0123456789"
	snap := scanner.Snapshot{
		Tools: []config.Tool{{Name: "claude", DisplayName: "Claude Code", Installed: true}},
		MCPServers: []config.MCPServer{
			{
				Tool: "claude", Name: "local", Command: "npx", Args: []string{"-y", "server@1.0.0", "--data", "~/.local/share/server"},
				Env: map[string]string{"GITHUB_TOKEN": token}, Enabled: true, SourcePath: "/c.json", Scope: "global",
			},
			{
				Tool: "claude", Name: "off", URL: "https://api.example.test/mcp", Enabled: false, SourcePath: "/c.json", Scope: "global",
			},
		},
	}
	r := Build(snap, Options{})
	if len(r.Capabilities) != 2 {
		t.Fatalf("capabilities len = %d", len(r.Capabilities))
	}
	first := r.Capabilities[0]
	if first.Process != "npx" || !first.PlaintextSecrets || len(first.Warnings) == 0 || len(first.PathRefs) == 0 {
		t.Fatalf("unexpected capability summary: %+v", first)
	}
	if r.Summary.CapabilityWarnings != 1 {
		t.Errorf("capability warnings = %d, want 1 (enabled only)", r.Summary.CapabilityWarnings)
	}
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), token) {
		t.Fatalf("audit report leaked plaintext secret: %s", raw)
	}
	if !strings.Contains(string(raw), `"capabilities"`) || !strings.Contains(string(raw), `"capability_warnings"`) {
		t.Errorf("audit JSON missing capability fields: %s", raw)
	}
}
