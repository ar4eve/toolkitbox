package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func TestProbeServerDetailedCountsTools(t *testing.T) {
	script := `#!/bin/sh
read l1
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"serverInfo":{"name":"fake","version":"1.0"},"capabilities":{}}}'
read l2
read l3
printf '%s\n' '{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"a"},{"name":"b"},{"name":"c"}]}}'
`
	path := filepath.Join(t.TempDir(), "fake-mcp.sh")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	r := ProbeServerDetailed(config.MCPServer{Name: "fake", Command: "sh", Args: []string{path}})

	if r.Status != "ok" {
		t.Errorf("status = %q, want ok (message: %s)", r.Status, r.Message)
	}
	if r.Tools != 3 {
		t.Errorf("tools = %d, want 3", r.Tools)
	}
	if !strings.Contains(r.Message, "3 tools") {
		t.Errorf("message should keep the human-readable count: %q", r.Message)
	}
}

func TestProbeServerStillWorks(t *testing.T) {
	script := `#!/bin/sh
read l1
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"serverInfo":{"name":"one"},"capabilities":{}}}'
read l2
read l3
printf '%s\n' '{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"a"}]}}'
`
	path := filepath.Join(t.TempDir(), "one.sh")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	h, msg := ProbeServer(config.MCPServer{Name: "one", Command: "sh", Args: []string{path}})
	if h != "ok" || !strings.Contains(msg, "1 tools") {
		t.Errorf("backward-compatible wrapper broken: %q / %q", h, msg)
	}
}
