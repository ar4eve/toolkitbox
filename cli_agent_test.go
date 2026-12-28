package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func TestAgentPromptAndSetupFlow(t *testing.T) {
	if !strings.Contains(bundledAgentSkill, "# toolkitbox") {
		t.Fatal("embedded agent skill is missing")
	}
	if !strings.Contains(agentPromptText, "skills/toolkitbox/SKILL.md") {
		t.Fatal("agent prompt missing skill URL")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	// Dry run does not write.
	if code := runAgentSetup([]string{"--agent", "claude", "--dry-run"}); code != 0 {
		t.Fatalf("dry run exit = %d", code)
	}
	canonical := filepath.Join(home, ".toolkitbox", "skills", "toolkitbox", "SKILL.md")
	if _, err := os.Stat(canonical); err == nil {
		t.Fatal("dry run wrote canonical skill")
	}
	// Apply writes canonical and syncs the explicit agent.
	if code := runAgentSetup([]string{"--agent", "claude"}); code != 0 {
		t.Fatalf("apply exit = %d", code)
	}
	raw, err := os.ReadFile(canonical)
	if err != nil || !strings.Contains(string(raw), "# toolkitbox") {
		t.Fatalf("canonical skill: %v %q", err, raw)
	}
	target := filepath.Join(home, ".claude", "skills", "toolkitbox")
	if _, err := os.Lstat(target); err != nil {
		t.Fatalf("agent target not synced: %v", err)
	}
	entries, err := scanner.LoadHistory(home)
	if err != nil || len(entries) == 0 {
		t.Fatalf("setup should create persistent history: %v %v", entries, err)
	}
}

func TestAgentSetupConflictPreview(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	target := filepath.Join(home, ".claude", "skills", "toolkitbox")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "SKILL.md"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := runAgentSetup([]string{"--agent", "claude"}); code == 0 {
		t.Fatal("conflict should fail without --force")
	}
	canonical := filepath.Join(home, ".toolkitbox", "skills", "toolkitbox", "SKILL.md")
	if _, err := os.Stat(canonical); err == nil {
		t.Fatal("conflict must not write canonical before explicit --force")
	}
	if code := runAgentSetup([]string{"--agent", "claude", "--force"}); code != 0 {
		t.Fatalf("force exit = %d", code)
	}
	if raw, err := os.ReadFile(filepath.Join(target, "SKILL.md")); err != nil || !strings.Contains(string(raw), "# toolkitbox") {
		t.Fatalf("forced target: %v %q", err, raw)
	}
}
