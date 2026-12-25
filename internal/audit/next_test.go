package audit

import (
	"strings"
	"testing"
	"time"

	"github.com/ar4eve/toolkitbox/internal/baseline"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func TestContextBudgetRisksCollisionsAndToolChanges(t *testing.T) {
	now := time.Now()
	snap := scanner.Snapshot{
		Tools: []config.Tool{{Name: "claude", DisplayName: "Claude Code", Installed: true}},
		MCPServers: []config.MCPServer{
			{Tool: "claude", Name: "gh", Command: "npx", Args: []string{"-y", "@acme/gh"}, Enabled: true, SourcePath: "/c.json", Scope: "global"},
			{Tool: "claude", Name: "other", Command: "npx", Args: []string{"-y", "@acme/other@latest"}, Enabled: true, SourcePath: "/c.json", Scope: "global"},
		},
	}
	b := baseline.New()
	key := snap.MCPServers[0].Key()
	b.ObserveKey(key, scanner.ProbeResult{Status: "ok", Tools: 1, ToolNames: []string{"search"},
		ToolFingerprints: map[string]string{"search": "old"}, ToolSchemaBytes: 1000}, now)
	// second server collides on tool name search
	b.ObserveKey(snap.MCPServers[1].Key(), scanner.ProbeResult{Status: "ok", Tools: 1, ToolNames: []string{"search"},
		ToolFingerprints: map[string]string{"search": "x"}}, now)

	r := Build(snap, Options{
		Health:   true,
		Baseline: b,
		Now:      now,
		Probe: func(m config.MCPServer) scanner.ProbeResult {
			fps := map[string]string{"search": "new"}
			if m.Name == "other" {
				fps = map[string]string{"search": "x"}
			}
			return scanner.ProbeResult{Status: "ok", Message: "ok", Tools: 1, ToolNames: []string{"search"},
				ToolFingerprints: fps, ToolSchemaBytes: 400000, LatencyMS: 5}
		},
	})
	counts := map[string]int{}
	for _, f := range r.Findings {
		counts[f.Kind]++
		if f.Kind == "tool_changed" && !strings.Contains(f.Message, "changed search") {
			t.Errorf("tool_changed message = %q", f.Message)
		}
	}
	if counts["tool_changed"] < 1 {
		t.Errorf("expected tool_changed, got %v", counts)
	}
	if counts["context_budget"] == 0 || r.Summary.ToolTokens == 0 {
		t.Errorf("expected context_budget and token summary, got %v tokens=%d", counts, r.Summary.ToolTokens)
	}
	if counts["risky_config"] < 2 {
		t.Errorf("expected unpinned risks for both servers, got %v", counts)
	}
	if counts["tool_collision"] != 1 || r.Summary.ToolCollisions != 1 {
		t.Errorf("expected one tool collision, got %v summary=%d", counts, r.Summary.ToolCollisions)
	}
}
