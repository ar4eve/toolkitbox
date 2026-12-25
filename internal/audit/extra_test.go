package audit

import (
	"testing"
	"time"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func TestStrictIgnoresInfoFindings(t *testing.T) {
	snap := emptySnapshot()
	snap.MCPServers = append(snap.MCPServers, config.MCPServer{Name: "oauth", Tool: "claude", URL: "https://example.com/mcp", Enabled: true})
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	r := Build(snap, Options{
		Health: true,
		Now:    now,
		Probe: func(config.MCPServer) scanner.ProbeResult {
			return scanner.ProbeResult{Status: "auth", Message: "OAuth required"}
		},
	})
	if r.Summary.AuthRequired != 1 {
		t.Fatalf("auth info finding missing: %+v", r.Findings)
	}
	if !r.GeneratedAt.Equal(now) {
		t.Errorf("GeneratedAt = %v, want %v", r.GeneratedAt, now)
	}
	if code := r.ExitCode(true); code != 0 {
		t.Errorf("--strict must not fail on info-only findings, got exit %d", code)
	}
	if code := r.ExitCode(false); code != 0 {
		t.Errorf("non-strict exit = %d", code)
	}
}

func TestSecretFindingsCoverArgsAndURL(t *testing.T) {
	snap := emptySnapshot()
	snap.MCPServers = append(snap.MCPServers, config.MCPServer{
		Name:    "srv",
		Tool:    "claude",
		Args:    []string{"--api-key", "supersecret123"},
		URL:     "https://example.com/mcp?token=abcdefghijkl",
		Enabled: true,
	})
	r := Build(snap, Options{})
	keys := map[string]bool{}
	for _, f := range r.Findings {
		if f.Kind == "secret" {
			keys[f.Key] = true
		}
	}
	if !keys["api-key"] {
		t.Errorf("missing args secret finding: %+v", r.Findings)
	}
	if !keys["token"] {
		t.Errorf("missing url secret finding: %+v", r.Findings)
	}
	if r.Summary.Secrets < 2 {
		t.Errorf("secrets summary = %d", r.Summary.Secrets)
	}
}
