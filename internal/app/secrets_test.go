package app

import (
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

func TestDetailMCPMasksPlaintextSecretEnv(t *testing.T) {
	styles.Init()
	const token = "ghp_abcdefghijklmnopqrstuvwxyz"
	m := newScannedModel(t, func(home string) {
		claude := config.FindToolByName("claude")
		writeFile(t, claude.GetMCPServersPath(home),
			`{"mcpServers":{"sec":{"command":"npx","env":{"GITHUB_TOKEN":"`+token+`","NODE_ENV":"production"}}}}`)
	})

	idx := -1
	for i, s := range m.sc.MCPServers() {
		if s.Name == "sec" {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatal("fixture server not found")
	}

	out := strings.Join(detailMCP(m, idx, 100), "\n")
	if strings.Contains(out, token) {
		t.Errorf("inspect leaked the token value:\n%s", out)
	}
	if !strings.Contains(out, "GITHUB_TOKEN") {
		t.Errorf("inspect should still show the key name:\n%s", out)
	}
	if !strings.Contains(out, "production") {
		t.Errorf("non-secret env values should remain readable:\n%s", out)
	}
}
