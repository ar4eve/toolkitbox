// Package secrets detects plaintext credentials in MCP server configuration
// values. It is deliberately conservative: references to environment
// variables are the correct pattern and must never be reported as leaks.
package secrets

import "strings"

var secretKeyWords = []string{
	"TOKEN", "KEY", "SECRET", "PASSWORD", "PASSWD",
	"CREDENTIAL", "AUTHORIZATION", "COOKIE", "PRIVATE",
}

var knownPrefixes = []string{
	"sk-", "sk-proj-", "sk-ant-", "sk_live_", "sk_test_",
	"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_",
	"AKIA", "ASIA",
	"xoxb-", "xoxp-", "xoxa-", "xoxr-",
	"AIza", "ya29.", "SG.",
}

var placeholders = []string{
	"your_token_here", "your-token-here", "replace_me", "replace-me",
	"changeme", "change_me", "placeholder", "todo", "none", "null",
}

// LooksLikeSecret reports whether key/value looks like a plaintext credential.
func LooksLikeSecret(key, value string) bool {
	v := strings.TrimSpace(value)
	if v == "" || isPlaceholder(v) {
		return false
	}
	for _, p := range knownPrefixes {
		if strings.HasPrefix(v, p) {
			return true
		}
	}
	return keyLooksSecret(key) && len([]rune(v)) >= 8
}

func isPlaceholder(v string) bool {
	if (strings.HasPrefix(v, "${") && strings.HasSuffix(v, "}")) ||
		(strings.HasPrefix(v, "{{") && strings.HasSuffix(v, "}}")) ||
		(strings.HasPrefix(v, "<") && strings.HasSuffix(v, ">")) {
		return true
	}
	if strings.HasPrefix(v, "$") && !strings.ContainsAny(v, " \t") {
		return true
	}
	lower := strings.ToLower(v)
	for _, p := range placeholders {
		if lower == p {
			return true
		}
	}
	return false
}

func keyLooksSecret(key string) bool {
	upper := strings.ToUpper(key)
	for _, w := range secretKeyWords {
		if upper == w ||
			strings.HasSuffix(upper, "_"+w) || strings.HasSuffix(upper, "-"+w) ||
			strings.HasPrefix(upper, w+"_") || strings.HasPrefix(upper, w+"-") ||
			strings.Contains(upper, "_"+w+"_") {
			return true
		}
	}
	return false
}

// Mask returns a display-safe replacement that never includes the value.
func Mask(string) string {
	return "••••••••"
}
