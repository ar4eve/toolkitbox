package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func largeFixtureModel(b *testing.B, servers int) Model {
	b.Helper()
	home := b.TempDir()
	path := config.FindToolByName("claude").GetMCPServersPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		b.Fatal(err)
	}
	mcp := map[string]any{}
	for i := 0; i < servers; i++ {
		mcp[fmt.Sprintf("server-%03d", i)] = map[string]any{
			"command": "npx",
			"args":    []string{"-y", fmt.Sprintf("@example/mcp-%03d", i)},
			"env":     map[string]string{"TOKEN": fmt.Sprintf("${TOKEN_%03d}", i)},
		}
	}
	raw, err := json.Marshal(map[string]any{"mcpServers": mcp})
	if err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		b.Fatal(err)
	}
	sc := scanner.NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		b.Fatal(err)
	}
	m := graftFull(Model{sc: sc, width: 140, height: 40, auditMemo: &auditMemo{}})
	m.loading = false
	return m
}

func BenchmarkViewLargeSnapshot(b *testing.B) {
	m := largeFixtureModel(b, 120)
	tabs := []Tab{TabTools, TabMCPs, TabSkills, TabAgents, TabErrors, TabAudit}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, tab := range tabs {
			m.activeTab = tab
			_ = m.View()
		}
	}
}

func BenchmarkAuditReportCached(b *testing.B) {
	m := largeFixtureModel(b, 120)
	_ = m.auditReport() // warm cache
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m.auditReport()
	}
}
