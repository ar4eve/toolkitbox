package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func TestBuildSupportBundleRedactsSecrets(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	secret := "ghp_" + strings.Repeat("A1b2C3d4", 3)
	cfg := map[string]any{
		"mcpServers": map[string]any{
			"demo": map[string]any{
				"command": "npx",
				"args":    []string{"-y", "pkg", "--api-key=" + secret},
				"env":     map[string]string{"GITHUB_TOKEN": secret, "MODE": "safe"},
				"url":     "https://user:" + secret + "@example.test/mcp?token=" + secret,
			},
		},
	}
	rawCfg, _ := json.Marshal(cfg)
	path := config.FindToolByName("claude").GetMCPServersPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, rawCfg, 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := buildSupportBundle()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Contains(text, secret) || strings.Contains(text, "A1b2C3d4A1b2C3d4") {
		t.Fatalf("support bundle leaked a secret value: %s", text)
	}
	for _, want := range []string{"GITHUB_TOKEN", "MODE", "demo"} {
		if !strings.Contains(text, want) {
			t.Errorf("support bundle missing expected marker %q: %s", want, text)
		}
	}

	out := filepath.Join(t.TempDir(), "bundle.json")
	if code := runSupportBundle([]string{"--out", out}); code != 0 {
		t.Fatalf("runSupportBundle exit = %d", code)
	}
	fi, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("support bundle mode = %o, want 600", fi.Mode().Perm())
	}
	fileRaw, _ := os.ReadFile(out)
	if strings.Contains(string(fileRaw), secret) {
		t.Fatal("file support bundle leaked secret")
	}
}
