package scanner

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/system"
)

const remoteSkillTestScript = `#!/bin/sh
read l1
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"supportedVersions":["2026-07-28"],"capabilities":{"extensions":{"io.modelcontextprotocol/skills":{}}},"serverInfo":{"name":"sk","version":"1"}}}'
read l2
printf '%s\n' '{"jsonrpc":"2.0","id":2,"result":{"skills":[{"name":"deploy","uri":"skill://deploy"}]}}'
read l3
printf '%s\n' '{"jsonrpc":"2.0","id":3,"result":{"contents":[{"uri":"skill://deploy/SKILL.md","mimeType":"text/markdown","text":"---\nname: deploy\ndescription: remote skill\n---\n# Deploy\nRun deploy safely.\n"}]}}'
`

func setupRemoteSkillHome(t *testing.T) (home, scriptPath string) {
	t.Helper()
	home = t.TempDir()
	scriptPath = filepath.Join(home, "skill-server.sh")
	if err := os.WriteFile(scriptPath, []byte(remoteSkillTestScript), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := map[string]any{"mcpServers": map[string]any{"sk": map[string]any{"command": "sh", "args": []string{scriptPath}}}}
	raw, _ := json.Marshal(cfg)
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return home, scriptPath
}

func writeImportedSkill(t *testing.T, home, name, content, server string, digest string) RemoteSkillOrigin {
	t.Helper()
	dir := filepath.Join(home, ".toolkitbox", "skills", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if digest == "" {
		sum := sha256.Sum256([]byte(content))
		digest = hex.EncodeToString(sum[:])
	}
	origin := RemoteSkillOrigin{
		Server: server, Tool: "claude", URI: "skill://" + name, ImportedAt: "2026-12-28T00:00:00Z",
		Digest: digest, TrustLevel: "ok",
	}
	raw, _ := json.MarshalIndent(origin, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, ".toolkitbox-origin.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return origin
}

func TestRemoteSkillUpdateCheckAndApply(t *testing.T) {
	home, _ := setupRemoteSkillHome(t)
	oldContent := "---\nname: deploy\ndescription: remote skill\n---\n# Deploy\nOld instruction.\n"
	writeImportedSkill(t, home, "deploy", oldContent, "sk", "")

	res, err := CheckRemoteSkillUpdates(home, "", "deploy", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 1 {
		t.Fatalf("entries = %+v", res.Entries)
	}
	e := res.Entries[0]
	if e.Status != "update_available" {
		t.Fatalf("status = %q message = %q", e.Status, e.Message)
	}
	if e.Trust == nil || e.Trust.Level != "ok" {
		t.Fatalf("trust report missing or wrong: %+v", e.Trust)
	}
	if !strings.Contains(e.Diff, "-Old instruction.") || !strings.Contains(e.Diff, "+Run deploy safely.") {
		t.Fatalf("diff wrong: %s", e.Diff)
	}

	plan, err := PlanRemoteSkillUpdate(home, "", "deploy", "", false)
	if err != nil {
		t.Fatal(err)
	}
	sc := NewWithSystem(home, system.Real())
	path, err := sc.ApplyRemoteSkillUpdate(plan)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(home, ".toolkitbox", "skills", "deploy", "SKILL.md") {
		t.Fatalf("path = %s", path)
	}
	got, _ := os.ReadFile(path)
	if !strings.Contains(string(got), "Run deploy safely.") {
		t.Fatalf("updated content wrong: %s", got)
	}
	origin, err := LoadRemoteSkillOrigin(path)
	if err != nil {
		t.Fatal(err)
	}
	if origin.Digest != AnalyzeSkillTrust(string(got)).Digest || origin.UpdatedAt == "" {
		t.Fatalf("origin provenance not updated: %+v", origin)
	}
	hist, err := LoadHistory(home)
	if err != nil || len(hist) == 0 {
		t.Fatalf("update should record history: %v %+v", err, hist)
	}

	again, err := CheckRemoteSkillUpdates(home, "", "deploy", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Entries) != 1 || again.Entries[0].Status != "up_to_date" {
		t.Fatalf("expected up_to_date after update: %+v", again.Entries)
	}
	if _, err := sc.UndoLast(); err != nil {
		t.Fatalf("undo update: %v", err)
	}
	restored, _ := os.ReadFile(path)
	if !strings.Contains(string(restored), "Old instruction.") {
		t.Fatalf("undo did not restore original skill: %s", restored)
	}
}

func TestRemoteSkillUpdateDetectsLocalModificationAndMissingServer(t *testing.T) {
	home, _ := setupRemoteSkillHome(t)
	content := "---\nname: deploy\ndescription: local\n---\n# Deploy\nLocal edit.\n"
	writeImportedSkill(t, home, "deploy", content, "sk", strings.Repeat("0", 64))
	plan, err := PlanRemoteSkillUpdate(home, "", "deploy", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Entry.Status != "local_modified" || !plan.Entry.LocalEdited {
		t.Fatalf("expected local_modified: %+v", plan.Entry)
	}
	// Removing the source server yields a local missing-server finding
	// without contacting any server.
	findings := CheckRemoteSkillOriginsLocal(home, "", []config.MCPServer{})
	if len(findings) != 1 || findings[0].Status != "server_missing" {
		t.Fatalf("missing server findings: %+v", findings)
	}
}

func TestUnifiedDiffHandlesLargeFallback(t *testing.T) {
	old := strings.Repeat("old line\n", 705)
	new := strings.Repeat("new line\n", 705)
	diff := UnifiedDiff(old, new, "a", "b")
	if !strings.HasPrefix(diff, "--- a\n+++ b\n") || !strings.Contains(diff, "-old line") || !strings.Contains(diff, "+new line") {
		t.Fatalf("large diff fallback wrong: %.120s", diff)
	}
	if UnifiedDiff("same\n", "same\n", "a", "b") != "" {
		t.Fatal("identical content should produce empty diff")
	}
}
