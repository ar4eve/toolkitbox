package app

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/scanner"
)

var ansiRE = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]|\x1b\][^\x07]*\x07`)

func stripANSI(s string) string {
	s = ansiRE.ReplaceAllString(s, "")
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"
}

func TestOverlayGolden(t *testing.T) {
	cases := map[string]func(t *testing.T) string{
		"server_editor": func(t *testing.T) string {
			m := graftFull(newScannedModel(t, nil))
			m.width, m.height = 100, 30
			m.openNewServer()
			vals := []string{"github", "npx", "-y @modelcontextprotocol/server-github", "", "GITHUB_TOKEN=${GITHUB_TOKEN}", "", "search_repos, create_issue", "delete_repo"}
			for i, v := range vals {
				m.serverFields[i].SetValue(v)
			}
			return m.serverEditView()
		},
		"install_picker": func(t *testing.T) string {
			m := graftFull(newScannedModel(t, nil))
			m.width, m.height = 100, 30
			m.installItem = scanner.MarketplaceItem{Name: "git-commit", Source: "owner/repo", SkillID: "git-commit"}
			m.installGlobal = true
			m.installAgents = map[string]bool{"claude-code": true, "cursor": true}
			m.installSel = 1
			return m.installView()
		},
		"sync_preview": func(t *testing.T) string {
			// Deterministic preview content: do not depend on which agent
			// binaries happen to be installed on the test machine.
			m := graftFull(newScannedModel(t, nil))
			m.width, m.height = 100, 30
			m.activeTab = TabMCPs
			m.syncRes = map[string]int{"claude": 2, "cursor": 2}
			m.syncLines = []string{"claude  +fs  +gh", "cursor  +fs  +gh"}
			return m.syncView()
		},
	}
	update := os.Getenv("UPDATE_GOLDEN") == "1"
	for name, render := range cases {
		t.Run(name, func(t *testing.T) {
			got := stripANSI(render(t))
			path := filepath.Join("testdata", "overlays", name+".golden")
			if update {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("missing golden %s (run UPDATE_GOLDEN=1 go test -run TestOverlayGolden ./internal/app): %v", path, err)
			}
			if got != string(want) {
				t.Errorf("golden mismatch for %s\n--- want ---\n%s\n--- got ---\n%s", name, want, got)
			}
		})
	}
}
