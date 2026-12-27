package main

import "testing"

func TestClassifyInstallSource(t *testing.T) {
	cases := []struct {
		path   string
		method string
		want   string
	}{
		{"/opt/homebrew/Cellar/toolkitbox/0.6.0/bin/toolkitbox", "Homebrew", "brew upgrade"},
		{"/home/linuxbrew/.linuxbrew/Cellar/toolkitbox/0.6.0/bin/toolkitbox", "Homebrew", "brew upgrade"},
		{`C:\Users\me\scoop\apps\toolkitbox\current\toolkitbox.exe`, "Scoop", "scoop update toolkitbox"},
		{"/Users/me/go/bin/toolkitbox", "go install", "go install github.com/ar4eve/toolkitbox@latest"},
		{"/Users/me/.local/bin/toolkitbox", "install script or manual binary", "install.sh"},
		{"/usr/local/bin/toolkitbox", "system package or manual install", "reinstall"},
		{"/tmp/downloads/toolkitbox", "manual or direct binary", "releases"},
	}
	for _, tc := range cases {
		got := classifyInstallSource(tc.path)
		if got.Method != tc.method || !contains(got.Update, tc.want) {
			t.Errorf("classifyInstallSource(%q) = {%q, %q}, want method %q update containing %q", tc.path, got.Method, got.Update, tc.method, tc.want)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
