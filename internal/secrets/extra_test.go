package secrets

import (
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func TestLooksLikeSecretIgnoresEmbeddedReferences(t *testing.T) {
	cases := []struct{ key, val string }{
		{"Authorization", "Bearer ${GITHUB_TOKEN}"},
		{"Authorization", "Bearer $GITHUB_TOKEN"},
		{"Authorization", "Bearer <token>"},
		{"API_KEY", "Bearer ${API_KEY}"},
		{"API_KEY", "{env:API_KEY}"},
		{"GITHUB_TOKEN", "${GITHUB_TOKEN}"},
	}
	for _, c := range cases {
		if LooksLikeSecret(c.key, c.val) {
			t.Errorf("%s=%q should be treated as a reference, not a secret", c.key, c.val)
		}
	}
	if !LooksLikeSecret("Authorization", "Bearer abcdefghijklmnop") {
		t.Error("literal bearer token should still be detected")
	}
}

func TestScanAndSanitizeArgs(t *testing.T) {
	tok := "ghp_" + strings.Repeat("a", 24)
	args := []string{"--api-key", "supersecret123", "--token=" + tok, "--port", "8080", tok}
	keys := ScanArgs(args)
	if len(keys) < 2 {
		t.Fatalf("expected secret arg keys, got %v", keys)
	}
	foundAPI := false
	for _, k := range keys {
		if k == "api-key" {
			foundAPI = true
		}
	}
	if !foundAPI {
		t.Errorf("missing api-key finding: %v", keys)
	}
	san := SanitizeArgs(args)
	for _, a := range san {
		if strings.Contains(a, "supersecret123") || strings.Contains(a, tok) {
			t.Errorf("secret leaked in sanitized args: %v", san)
		}
	}
	if san[0] != "--api-key" || san[2] != "--token="+Mask("") || san[4] != "8080" {
		t.Errorf("sanitized args lost structure: %v", san)
	}
}

func TestScanAndSanitizeURL(t *testing.T) {
	raw := "https://user:seekrit@example.com/mcp?api_key=supersecret123&mode=fast"
	keys := ScanURL(raw)
	if len(keys) < 2 {
		t.Fatalf("expected url findings, got %v", keys)
	}
	clean := SanitizeURL(raw)
	if strings.Contains(clean, "seekrit") || strings.Contains(clean, "supersecret123") {
		t.Errorf("secret leaked in sanitized url: %s", clean)
	}
	if !strings.Contains(clean, "mode=fast") {
		t.Errorf("benign query params should remain: %s", clean)
	}
	benign := "https://example.com/mcp?mode=fast"
	if got := SanitizeURL(benign); got != benign {
		t.Errorf("benign URL should be returned unchanged: %q", got)
	}
}

func TestSanitizeSnapshotCoversArgsAndURL(t *testing.T) {
	tok := "ghp_" + strings.Repeat("b", 24)
	srv := config.MCPServer{
		Name:    "x",
		Tool:    "claude",
		Args:    []string{"--token", tok},
		URL:     "https://example.com/mcp?token=" + tok,
		Enabled: true,
	}
	snap := scanner.Snapshot{
		Tools:      []config.Tool{{Name: "claude", MCPServers: []config.MCPServer{srv}}},
		MCPServers: []config.MCPServer{srv},
	}
	out := SanitizeSnapshot(snap)
	if got := strings.Join(out.MCPServers[0].Args, " "); strings.Contains(got, tok) {
		t.Errorf("args secret leaked: %s", got)
	}
	if got := out.MCPServers[0].URL; strings.Contains(got, tok) {
		t.Errorf("url secret leaked: %s", got)
	}
	if got := strings.Join(out.Tools[0].MCPServers[0].Args, " "); strings.Contains(got, tok) {
		t.Errorf("tool-copy args secret leaked: %s", got)
	}
	if strings.Contains(strings.Join(snap.MCPServers[0].Args, " "), Mask("")) {
		t.Error("sanitize must not mutate the input snapshot")
	}
}
