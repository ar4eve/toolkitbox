package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func TestSnapshotJSONSchemaMatchesDocs(t *testing.T) {
	snap := scanner.Snapshot{
		Tools:      nil,
		MCPServers: nil,
		Skills:     nil,
		Agents:     nil,
		Errors:     []scanner.ScanError{{Tool: "claude", Path: "/x", Err: errors.New("boom")}},
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	out := string(raw)
	for _, want := range []string{`"tools"`, `"mcpServers"`, `"skills"`, `"agents"`, `"errors"`, `"error":"boom"`, `"tool":"claude"`} {
		if !strings.Contains(out, want) {
			t.Errorf("snapshot JSON missing %s: %s", want, out)
		}
	}
	if strings.Contains(out, `"MCPServers"`) {
		t.Errorf("snapshot JSON leaked Go field names: %s", out)
	}
}
