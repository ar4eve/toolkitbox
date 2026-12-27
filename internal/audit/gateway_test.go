package audit

import (
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func TestGatewayEndpointDetection(t *testing.T) {
	snap := scanner.Snapshot{MCPServers: []config.MCPServer{
		{Tool: "claude", Name: "gateway", URL: "http://127.0.0.1:3000/mcp", Enabled: true},
		{Tool: "cursor", Name: "gateway", URL: "http://127.0.0.1:3000/mcp", Enabled: true},
		{Tool: "codex", Name: "docs", URL: "https://mcp.context7.com/mcp", Enabled: true},
		{Tool: "claude", Name: "docs", URL: "https://mcp.context7.com/mcp", Enabled: true},
	}}
	r := Build(snap, Options{})
	if r.Summary.GatewayEndpoints != 1 {
		t.Fatalf("gateway count = %d, want 1 (shared public SaaS URL must not count)", r.Summary.GatewayEndpoints)
	}
	var found *Finding
	for i := range r.Findings {
		if r.Findings[i].Kind == "gateway_endpoint" {
			found = &r.Findings[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("missing gateway_endpoint finding: %+v", r.Findings)
	}
	if found.Severity != "info" || !strings.Contains(found.Message, "127.0.0.1:3000") || !strings.Contains(found.Message, "2 tools") {
		t.Fatalf("unexpected finding: %+v", found)
	}
}
