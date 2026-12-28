package capabilities

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func TestAnalyzeLocalProcessSummary(t *testing.T) {
	s := Analyze(config.MCPServer{
		Name:    "fs",
		Command: "npx",
		Args:    []string{"-y", "server-fs@1.2.3", "--data-dir", "~/.local/share/fs", "--config=/etc/fs.toml"},
		Env:     map[string]string{"DEBUG": "1", "GITHUB_TOKEN": "ghp_abcdefghijklmnopqrstuvwxyz0123456789"},
		Tools:   []string{"read_file", "write_file"},
	})
	if s.Transport != "local process" || s.Process != "npx" || !s.Unrestricted {
		t.Fatalf("unexpected transport: %+v", s)
	}
	if s.ToolScope != "allow-list" || s.ToolScopeDetail != "2 allowed" {
		t.Fatalf("tool scope = %q / %q", s.ToolScope, s.ToolScopeDetail)
	}
	if got := strings.Join(s.PathRefs, ","); got != "/etc/fs.toml,~/.local/share/fs" {
		t.Errorf("paths = %q", got)
	}
	if !s.PlaintextSecrets || len(s.Warnings) == 0 {
		t.Errorf("expected plaintext detection and warning, got %+v", s)
	}
	raw, _ := json.Marshal(s)
	if strings.Contains(string(raw), "ghp_") {
		t.Errorf("capability summary leaked secret value: %s", raw)
	}
}

func TestAnalyzeRemoteScopeAndWarnings(t *testing.T) {
	s := Analyze(config.MCPServer{
		Name:    "remote",
		URL:     "http://api.example.test/mcp",
		Headers: map[string]string{"Authorization": "Bearer secret-token"},
	})
	if s.Transport != "remote URL" || !s.Network || len(s.Hosts) != 1 || s.Hosts[0] != "api.example.test" {
		t.Fatalf("unexpected remote summary: %+v", s)
	}
	if len(s.HeaderKeys) != 1 || s.HeaderKeys[0] != "Authorization" {
		t.Errorf("header keys = %v", s.HeaderKeys)
	}
	foundHTTP, foundBroad := false, false
	for _, w := range s.Warnings {
		if strings.Contains(w, "plain HTTP") {
			foundHTTP = true
		}
		if strings.Contains(w, "every tool") {
			foundBroad = true
		}
	}
	if !foundHTTP || !foundBroad {
		t.Errorf("warnings = %v", s.Warnings)
	}
}

func TestAnalyzeWindowsPathReferences(t *testing.T) {
	s := Analyze(config.MCPServer{
		Name:    "win",
		Command: "npx",
		Args:    []string{"-y", "server@1.0.0", "--data", `C:\Users\Alice\AppData\Local\demo`},
	})
	found := false
	for _, p := range s.PathRefs {
		if p == `C:\Users\Alice\AppData\Local\demo` {
			found = true
		}
	}
	if !found {
		t.Fatalf("windows path missing from capability refs: %+v", s.PathRefs)
	}
}
