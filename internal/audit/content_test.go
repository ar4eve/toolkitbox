package audit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func writeAuditFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCanonicalSecretsAreScanned(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	snap := scanner.Snapshot{}
	r := Build(snap, Options{
		Canonical: map[string]config.MCPServer{
			"gh": {
				Name: "gh", Command: "npx",
				Env:     map[string]string{"GITHUB_TOKEN": "ghp_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
				Headers: map[string]string{"Authorization": "Bearer sk-bbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
			},
		},
		CanonicalPath: "/home/me/.toolkitbox/canonical.json",
		Now:           now,
	})
	if r.Summary.Secrets != 2 {
		t.Fatalf("expected 2 canonical secret findings, got %+v", r.Summary)
	}
	for _, f := range r.Findings {
		if f.Kind != "secret" || f.Tool != "canonical" || f.Name != "gh" || f.Path != "/home/me/.toolkitbox/canonical.json" {
			t.Errorf("unexpected canonical secret finding: %+v", f)
		}
		if strings.Contains(f.Message, "ghp_") || strings.Contains(f.Message, "sk-") {
			t.Errorf("secret value leaked into finding: %+v", f)
		}
	}
}

func TestSkillAndAgentContentFindings(t *testing.T) {
	root := t.TempDir()
	good := filepath.Join(root, "a", "SKILL.md")
	bad := filepath.Join(root, "b", "SKILL.md")
	noClose := filepath.Join(root, "c", "SKILL.md")
	writeAuditFile(t, good, "---\nname: lint\ndescription: Lint\n---\n# Lint\n")
	writeAuditFile(t, bad, "---\nname: lint\ndescription: Duplicate but broken\n") // missing closing ---
	writeAuditFile(t, noClose, "# no frontmatter\n")
	agentGood := filepath.Join(root, "agents", "one.md")
	agentBad := filepath.Join(root, "agents", "two.md")
	writeAuditFile(t, agentGood, "---\nname: reviewer\n---\n")
	writeAuditFile(t, agentBad, "no frontmatter\n")

	snap := scanner.Snapshot{
		Skills: []config.Skill{
			{Name: "lint", Tool: "claude", Path: good, Enabled: true},
			{Name: "lint", Tool: "cursor", Path: bad, Enabled: true},
			{Name: "plain", Tool: "claude", Path: noClose, Enabled: true},
		},
		Agents: []config.Agent{
			{Name: "reviewer", Tool: "claude", Path: agentGood, Enabled: true},
			{Name: "reviewer", Tool: "cursor", Path: agentBad, Enabled: true},
		},
	}
	r := Build(snap, Options{Now: time.Now()})
	counts := map[string]int{}
	for _, f := range r.Findings {
		counts[f.Kind]++
		if f.Kind == "skill_invalid" || f.Kind == "agent_invalid" {
			if f.Message == "" || f.Path == "" {
				t.Errorf("content finding incomplete: %+v", f)
			}
		}
	}
	if counts["skill_duplicate"] != 1 {
		t.Errorf("expected skill_duplicate, %+v", r.Findings)
	}
	if counts["skill_invalid"] != 2 {
		t.Errorf("expected 2 skill_invalid (missing closing + missing frontmatter), got %+v", counts)
	}
	if counts["agent_duplicate"] != 1 {
		t.Errorf("expected agent_duplicate, got %+v", counts)
	}
	if counts["agent_invalid"] != 1 {
		t.Errorf("expected agent_invalid, got %+v", counts)
	}
}

func TestSkillLinksToSameCanonicalAreNotDuplicates(t *testing.T) {
	root := t.TempDir()
	canonical := filepath.Join(root, "canonical", "shared")
	writeAuditFile(t, filepath.Join(canonical, "SKILL.md"), "---\nname: shared\ndescription: Shared\n---\n")
	linkA := filepath.Join(root, "claude", "shared")
	linkB := filepath.Join(root, "cursor", "shared")
	if err := os.MkdirAll(filepath.Dir(linkA), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(linkB), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(canonical, linkA); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(canonical, linkB); err != nil {
		t.Fatal(err)
	}
	snap := scanner.Snapshot{Skills: []config.Skill{
		{Name: "shared", Tool: "claude", Path: filepath.Join(linkA, "SKILL.md"), Enabled: true},
		{Name: "shared", Tool: "cursor", Path: filepath.Join(linkB, "SKILL.md"), Enabled: true},
	}}
	r := Build(snap, Options{Now: time.Now()})
	for _, f := range r.Findings {
		if f.Kind == "skill_duplicate" {
			t.Fatalf("canonical skill links must not be reported as duplicates: %+v", f)
		}
	}
}

func TestHealthProbeUsesConfiguredWorkers(t *testing.T) {
	snap := scanner.Snapshot{MCPServers: []config.MCPServer{
		{Tool: "claude", Name: "a", Command: "a"},
		{Tool: "claude", Name: "b", Command: "b"},
		{Tool: "claude", Name: "c", Command: "c"},
	}}
	r := Build(snap, Options{
		Health:       true,
		ProbeWorkers: 2,
		Probe: func(m config.MCPServer) scanner.ProbeResult {
			return scanner.ProbeResult{Status: "ok", Tools: 2, Message: "ok"}
		},
		Now: time.Now(),
	})
	if r.Summary.HealthChecked != 3 || r.Summary.HealthFailed != 0 {
		t.Errorf("expected 3 healthy probes, got %+v", r.Summary)
	}
}
