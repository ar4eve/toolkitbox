package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const cliRemoteSkillScript = `#!/bin/sh
read l1
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"supportedVersions":["2026-07-28"],"capabilities":{"extensions":{"io.modelcontextprotocol/skills":{}}},"serverInfo":{"name":"sk","version":"1"}}}'
read l2
printf '%s\n' '{"jsonrpc":"2.0","id":2,"result":{"skills":[{"name":"deploy","uri":"skill://deploy"}]}}'
read l3
printf '%s\n' '{"jsonrpc":"2.0","id":3,"result":{"contents":[{"uri":"skill://deploy/SKILL.md","mimeType":"text/markdown","text":"---\nname: deploy\ndescription: remote skill\n---\n# Deploy\nRun deploy safely.\n"}]}}'
`

func TestCLIRemoteSkillUpdateAndAuditCI(t *testing.T) {
	home := t.TempDir()
	script := filepath.Join(home, "srv.sh")
	if err := os.WriteFile(script, []byte(cliRemoteSkillScript), 0o755); err != nil {
		t.Fatal(err)
	}
	writeCLIFile(t, filepath.Join(home, ".claude.json"), `{"mcpServers":{"sk":{"command":"sh","args":["`+script+`"]}}}`)
	dir := filepath.Join(home, ".toolkitbox", "skills", "deploy")
	old := "---\nname: deploy\ndescription: remote skill\n---\n# Deploy\nOld instruction.\n"
	writeCLIFile(t, filepath.Join(dir, "SKILL.md"), old)
	sum := sha256.Sum256([]byte(old))
	writeCLIFile(t, filepath.Join(dir, ".toolkitbox-origin.json"), `{"server":"sk","tool":"claude","uri":"skill://deploy","importedAt":"2026-12-28T00:00:00Z","sha256":"`+hex.EncodeToString(sum[:])+`","trustLevel":"review"}`)

	out, stderr, code := runCLI(t, home, home, "skills", "check-remote", "--json")
	if code != 0 {
		t.Fatalf("check-remote exit=%d out=%s err=%s", code, out, stderr)
	}
	if !strings.Contains(out, `"status": "update_available"`) {
		t.Fatalf("check-remote output missing update: %s", out)
	}
	out, stderr, code = runCLI(t, home, home, "audit", "--json")
	if code != 0 || !strings.Contains(out, `"kind": "skill_update_available"`) {
		t.Fatalf("audit JSON missing cached update finding: code=%d out=%s err=%s", code, out, stderr)
	}
	out, stderr, code = runCLI(t, home, home, "audit", "--sarif")
	if code != 0 {
		t.Fatalf("audit --sarif exit=%d err=%s", code, stderr)
	}
	var sarif struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal([]byte(out), &sarif); err != nil || sarif.Version != "2.1.0" {
		t.Fatalf("SARIF output invalid: %v %s", err, out)
	}
	if _, _, code = runCLI(t, home, home, "audit", "--fail-on", "bogus"); code != 2 {
		t.Fatalf("invalid --fail-on exit=%d, want 2", code)
	}
	out, stderr, code = runCLI(t, home, home, "skills", "update-remote", "deploy", "--trust", "--json")
	if code != 0 {
		t.Fatalf("update-remote --trust exit=%d out=%s err=%s", code, out, stderr)
	}
	updated, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil || !strings.Contains(string(updated), "Run deploy safely.") {
		t.Fatalf("skill not updated: %v %q", err, updated)
	}
	out, stderr, code = runCLI(t, home, home, "skills", "check-remote")
	if code != 0 || !strings.Contains(out, "up_to_date") {
		t.Fatalf("recheck should be up_to_date: code=%d out=%s err=%s", code, out, stderr)
	}
}
