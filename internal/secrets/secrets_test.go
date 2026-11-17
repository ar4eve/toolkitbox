package secrets

import (
	"strings"
	"testing"
)

func TestLooksLikeSecretKnownPrefixes(t *testing.T) {
	for _, v := range []string{
		"sk-ant-api03-abcdefghijklmnop",
		"sk-proj-abcdefghijklmnop",
		"ghp_abcdefghijklmnopqrstuvwxyz",
		"github_pat_abcdefghijklmnop",
		"AKIAIOSFODNN7EXAMPLE",
		"xoxb-1234567890-abcdef",
		"AIzaSyD-abcdefghijklmnop",
	} {
		if !LooksLikeSecret("SOMETHING", v) {
			t.Errorf("known credential prefix not detected: %q", v)
		}
	}
}

func TestLooksLikeSecretCredentialKey(t *testing.T) {
	for _, tc := range []struct{ key, value string }{
		{"GITHUB_TOKEN", "abcdefghijklmnopqrst"},
		{"API_KEY", "0123456789abcdef"},
		{"AUTH_TOKEN", "abcdefghijklmnop"},
		{"DB_PASSWORD", "hunter2hunter2"},
		{"Authorization", "Bearer abcdefghijkl"},
		{"X-API-Key", "abcdefghijklmnop"},
		{"PRIVATE_KEY", "-----BEGIN abcdef"},
	} {
		if !LooksLikeSecret(tc.key, tc.value) {
			t.Errorf("%s=%q should be detected", tc.key, tc.value)
		}
	}
}

func TestLooksLikeSecretIgnoresPlaceholders(t *testing.T) {
	for _, v := range []string{
		"${GITHUB_TOKEN}",
		"$GITHUB_TOKEN",
		"{{ .Token }}",
		"<your-token-here>",
		"your_token_here",
		"REPLACE_ME",
		"changeme",
	} {
		if LooksLikeSecret("GITHUB_TOKEN", v) {
			t.Errorf("placeholder should not be flagged: %q", v)
		}
	}
}

func TestLooksLikeSecretIgnoresSecretFileReferences(t *testing.T) {
	for _, v := range []string{
		"{file:~/.config/opencode/secrets/mcp-github-Authorization.txt}",
		"{env:GITHUB_TOKEN}",
	} {
		if LooksLikeSecret("Authorization", v) {
			t.Errorf("secret-file reference should not be flagged: %q", v)
		}
	}
}

func TestLooksLikeSecretIgnoresBenignValues(t *testing.T) {
	for _, tc := range []struct{ key, value string }{
		{"NODE_ENV", "production"},
		{"DEBUG", "true"},
		{"MONKEY", "abcdefghijklmnop"},
		{"ROOT", "/tmp/workspace"},
		{"API_KEY", "abc"},
		{"", ""},
	} {
		if LooksLikeSecret(tc.key, tc.value) {
			t.Errorf("benign value flagged: %s=%q", tc.key, tc.value)
		}
	}
}

func TestMaskNeverIncludesInput(t *testing.T) {
	const secret = "ghp_abcdefghijklmnopqrstuvwxyz"
	got := Mask(secret)
	if strings.Contains(got, "ghp_") || strings.Contains(got, "abcdef") {
		t.Errorf("mask leaked the value: %q", got)
	}
	if got == "" {
		t.Error("mask should not be empty")
	}
}
