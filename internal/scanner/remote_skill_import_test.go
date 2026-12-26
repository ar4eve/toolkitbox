package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func TestFetchAndSaveRemoteSkill(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
read l1
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"supportedVersions":["2026-07-28"],"capabilities":{"extensions":{"io.modelcontextprotocol/skills":{}}},"serverInfo":{"name":"sk","version":"1"}}}'
read l2
printf '%s\n' '{"jsonrpc":"2.0","id":2,"result":{"skills":[{"name":"deploy","uri":"skill://deploy"}]}}'
read l3
printf '%s\n' '{"jsonrpc":"2.0","id":3,"result":{"contents":[{"uri":"skill://deploy/SKILL.md","mimeType":"text/markdown","text":"---\nname: deploy\ndescription: remote skill\n---\n# Deploy\n"}]}}'
`
	p := filepath.Join(dir, "skill-server.sh")
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	srv := config.MCPServer{Name: "sk", Tool: "claude", Command: "sh", Args: []string{p}}
	content, uri, err := FetchRemoteSkill(srv, "deploy")
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if !strings.Contains(content, "# Deploy") || uri != "skill://deploy" {
		t.Fatalf("content=%q uri=%q", content, uri)
	}
	home := t.TempDir()
	out, err := SaveRemoteSkill(home, "", srv, "deploy", content, uri, false, false)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(out, "SKILL.md"))
	if err != nil || !strings.Contains(string(got), "remote skill") {
		t.Fatalf("saved skill missing: %v %q", err, got)
	}
	origin, err := os.ReadFile(filepath.Join(out, ".toolkitbox-origin.json"))
	if err != nil || !strings.Contains(string(origin), `"server": "sk"`) || !strings.Contains(string(origin), `"uri": "skill://deploy"`) {
		t.Fatalf("origin sidecar missing: %v %s", err, origin)
	}
	if _, err := SaveRemoteSkill(home, "", srv, "deploy", content, uri, false, false); err == nil {
		t.Error("second import should refuse overwrite without force")
	}
	if _, err := SaveRemoteSkill(home, "", srv, "../bad", content, uri, false, false); err == nil {
		t.Error("path traversal skill name should be rejected")
	}
}
