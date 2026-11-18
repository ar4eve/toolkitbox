package app

import (
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

func TestWrapKVNoTinyOrphan(t *testing.T) {
	lines := wrapKV(strings.Repeat("a", 31), 30, 30)

	for _, line := range lines {
		if n := len([]rune(line)); n > 0 && n <= 2 {
			t.Errorf("wrap left a tiny orphan line %q (len %d)", line, n)
		}
	}
}

func TestDetailToolShortensHomeInConfigPath(t *testing.T) {
	styles.Init()
	home := t.TempDir()
	claude := config.FindToolByName("claude")
	writeFile(t, claude.GetMCPServersPath(home), `{"mcpServers":{}}`)
	sc := scanner.NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	m := Model{sc: sc, width: 120, height: 40}

	idx := -1
	for i, tool := range sc.Tools() {
		if tool.Name == "claude" {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatal("claude tool missing")
	}

	out := strings.Join(detailTool(m, idx, 40), "\n")
	if strings.Contains(out, home) {
		t.Errorf("detail should not print the raw home path:\n%s", out)
	}
	if !strings.Contains(out, "~/.claude.json") {
		t.Errorf("detail should use ~ for the home path:\n%s", out)
	}
	for _, line := range strings.Split(out, "\n") {
		if n := len([]rune(strings.TrimSpace(line))); n > 0 && n <= 2 {
			t.Errorf("detail left an orphan line %q", line)
		}
	}
}

func TestDetailToolServersLineFits(t *testing.T) {
	styles.Init()
	home := t.TempDir()
	claude := config.FindToolByName("claude")
	writeFile(t, claude.GetMCPServersPath(home), `{"mcpServers":{"a":{"command":"echo"}}}`)
	sc := scanner.NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	m := Model{sc: sc, width: 120, height: 40}

	var lines []string
	for i, tool := range sc.Tools() {
		if tool.Name == "claude" {
			lines = detailTool(m, i, 40)
			break
		}
	}
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "Servers:") || !strings.Contains(joined, "0 drift") {
		t.Fatalf("servers summary missing or split:\n%s", joined)
	}
	for _, line := range lines {
		if strings.Contains(line, "Servers:") && !strings.Contains(line, "drift") {
			t.Errorf("servers summary split across lines: %q", line)
		}
	}
}
