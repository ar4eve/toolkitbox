package secrets

import "testing"

func FuzzSecretsHelpers(f *testing.F) {
	f.Add("GITHUB_TOKEN", "ghp_abcdefghijklmnopqrstuvwxyz0123456789")
	f.Add("url", "https://user:pass@example.test/mcp?token=abc")
	f.Add("args", "--api-key=secret-value")
	f.Fuzz(func(t *testing.T, key, value string) {
		_ = LooksLikeSecret(key, value)
		_ = Mask(value)
		_ = ScanArgs([]string{value, key})
		_ = SanitizeArgs([]string{value, key})
		_ = ScanURL(value)
		_ = SanitizeURL(value)
		if key != "" {
			_ = keyLooksSecret(key)
		}
	})
}
