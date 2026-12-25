package scanner

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func TestModernStdioDiscoverSkillsAndTools(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
read l1
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"supportedVersions":["2026-07-28"],"capabilities":{"tools":{},"extensions":{"io.modelcontextprotocol/skills":{}}},"instructions":"use carefully","serverInfo":{"name":"modern","version":"2.0"}}}'
read l2
printf '%s\n' '{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"read"},{"name":"write"}]}}'
read l3
printf '%s\n' '{"jsonrpc":"2.0","id":3,"result":{"skills":[{"name":"deploy","description":"ship releases","uri":"skill://deploy","files":["SKILL.md"]}]}}'
`
	p := filepath.Join(dir, "modern.sh")
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	r := ProbeServerDetailed(config.MCPServer{Name: "modern", Command: "sh", Args: []string{p}})
	if r.Status != "ok" || r.Tools != 2 {
		t.Fatalf("probe = %+v", r)
	}
	if r.ProtocolVersion != mcpModernProtocol {
		t.Errorf("protocol = %q", r.ProtocolVersion)
	}
	if len(r.Extensions) == 0 || !hasSkillsExtension(r.Extensions) {
		t.Errorf("skills extension missing: %+v", r.Extensions)
	}
	if len(r.RemoteSkills) != 1 || r.RemoteSkills[0].Name != "deploy" || r.RemoteSkills[0].Resources != 1 {
		t.Errorf("remote skills = %+v", r.RemoteSkills)
	}
	if r.Instructions != "use carefully" {
		t.Errorf("instructions = %q", r.Instructions)
	}
	if !strings.Contains(r.Message, "modern 2.0") || !strings.Contains(r.Message, "skills") {
		t.Errorf("message = %q", r.Message)
	}
}

func TestModernRemoteHeadersAndStateless(t *testing.T) {
	var proto, method, name string
	var sawSession bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proto = r.Header.Get("MCP-Protocol-Version")
		method = r.Header.Get("Mcp-Method")
		if r.Header.Get("Mcp-Session-Id") != "" {
			sawSession = true
		}
		var req struct {
			ID     any            `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		name = req.Method
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "server/discover":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"supportedVersions":["2026-07-28"],"capabilities":{"extensions":{"io.modelcontextprotocol/skills":{}}},"serverInfo":{"name":"remote-modern","version":"1.2"}}}`))
		case "tools/list":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"a"}]}}`))
		case "skills/list":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":3,"result":{"skills":[{"name":"review","description":"code review"}]}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	r := ProbeServerDetailed(config.MCPServer{Name: "r", URL: srv.URL})
	if r.Status != "ok" || r.Tools != 1 || len(r.RemoteSkills) != 1 {
		t.Fatalf("probe = %+v", r)
	}
	if proto != mcpModernProtocol || method == "" || sawSession {
		t.Errorf("headers proto=%q method=%q sawSession=%v", proto, method, sawSession)
	}
	if name != "skills/list" {
		t.Errorf("last method = %q", name)
	}
}

func TestScanClaudePluginsInventory(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".claude", "plugins", "cache", "official", "super")
	if err := os.MkdirAll(filepath.Join(root, ".claude-plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(root, ".claude-plugin", "plugin.json"), `{"name":"super","version":"1.4.0","mcpServers":{"srv-a":{}}}`)
	writeTestFile(t, filepath.Join(root, ".mcp.json"), `{"mcpServers":{"srv-b":{}}}`)
	writeTestFile(t, filepath.Join(root, "skills", "triage", "SKILL.md"), "# triage\n")
	writeTestFile(t, filepath.Join(root, "agents", "reviewer.md"), "# reviewer\n")
	plugins := ScanClaudePlugins(home)
	if len(plugins) != 1 {
		t.Fatalf("plugins = %+v", plugins)
	}
	p := plugins[0]
	if p.Name != "super" || p.Version != "1.4.0" || strings.Join(p.MCPServers, ",") != "srv-a,srv-b" {
		t.Errorf("plugin = %+v", p)
	}
	if len(p.Skills) != 1 || p.Skills[0] != "triage" || len(p.Agents) != 1 {
		t.Errorf("components = %+v", p)
	}
}

func TestPluginsAreReportedReadOnlyInSnapshot(t *testing.T) {
	home := t.TempDir()
	writeTestFile(t, filepath.Join(home, ".claude", "plugins", "cache", "m", "p", ".claude-plugin", "plugin.json"), `{"name":"p","mcpServers":{"x":{}}}`)
	writeTestFile(t, config.FindToolByName("claude").GetMCPServersPath(home), `{"mcpServers":{"x":{"command":"npx"}}}`)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	snap := sc.Snapshot()
	if len(snap.Plugins) != 1 || snap.Plugins[0].Name != "p" {
		t.Fatalf("plugins not in snapshot: %+v", snap.Plugins)
	}
}
