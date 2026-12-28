package app

import (
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

func TestDetailMCPShowsCapabilitySummaryWithoutSecrets(t *testing.T) {
	styles.Init()
	const token = "ghp_ab...wxyz"
	m := newScannedModel(t, func(home string) {
		claude := config.FindToolByName("claude")
		writeFile(t, claude.GetMCPServersPath(home),
			`{"mcpServers":{"cap":{"command":"npx","args":["-y","server@1.0.0","--data","~/.local/share/cap"],"env":{"GITHUB_TOKEN":"`+token+`"}}}}`)
	})
	idx := -1
	for i, s := range m.sc.MCPServers() {
		if s.Name == "cap" {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatal("fixture server not found")
	}
	out := strings.Join(detailMCP(m, idx, 100), "\n")
	for _, want := range []string{"Capabilities", "starts local process npx", "Paths referenced", "~/.local/share/cap", "Capability note", "every tool"} {
		if !strings.Contains(out, want) {
			t.Errorf("inspect missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, token) {
		t.Errorf("inspect leaked token:\n%s", out)
	}
}
