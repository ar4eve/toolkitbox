package scanner

import (
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func TestProbeConsentHashRules(t *testing.T) {
	s := config.MCPServer{Tool: "claude", Name: "gh", SourcePath: "/tmp/.claude.json", Scope: "global", Command: "npx", Args: []string{"-y", "srv"}, Env: map[string]string{"TOKEN": "x"}, Headers: map[string]string{"Authorization": "Bearer x"}}
	pc := newProbeConsent()
	if pc.Trusted(s) {
		t.Fatal("new consent store must not trust anything")
	}
	pc.Approve(s)
	if !pc.Trusted(s) {
		t.Fatal("approved target should be trusted")
	}
	// Rotating an env value keeps approval; changing command, args, URL, or keys does not.
	s.Env = map[string]string{"TOKEN": "rotated"}
	if !pc.Trusted(s) {
		t.Fatal("env value rotation should not invalidate consent")
	}
	s.Args = []string{"-y", "other"}
	if trusted, changed := pc.Status(s); !trusted || !changed {
		t.Fatalf("changed args should mark consent changed: trusted=%v changed=%v", trusted, changed)
	}
	home := t.TempDir()
	if err := SaveProbeConsent(home, pc); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadProbeConsent(home)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Trusted(config.MCPServer{Tool: "claude", Name: "gh", SourcePath: "/tmp/.claude.json", Scope: "global", Command: "npx", Args: []string{"-y", "srv"}, Env: map[string]string{"TOKEN": "x"}, Headers: map[string]string{"Authorization": "Bearer x"}}) {
		t.Fatal("consent did not persist")
	}
}
