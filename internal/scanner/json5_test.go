package scanner

import (
	"path/filepath"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func TestOpenClawJSON5ScanAndWriteRefusal(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".openclaw", "openclaw.json")
	// Comments, single quotes, unquoted keys, and a trailing comma.
	writeTestFile(t, path, `{
  // agent runtime config
  mcp: {
    servers: {
      'gh': { command: 'npx', args: ['-y', 'server-github',], },
    },
  },
}`)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	var found *config.MCPServer
	for i, m := range sc.MCPServers() {
		if m.Tool == "openclaw" && m.Name == "gh" {
			found = &sc.MCPServers()[i]
		}
	}
	if found == nil {
		t.Fatalf("openclaw JSON5 server was not scanned: %+v", sc.MCPServers())
	}
	if err := sc.ApplyServerToggle(*found, false); err == nil {
		t.Error("JSON5 config should refuse rewrite to avoid destroying formatting")
	}
}
