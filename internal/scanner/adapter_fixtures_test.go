package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func TestEveryAdapterPreservesUnknownFieldsAndSpacedHome(t *testing.T) {
	for _, def := range config.ToolDefinitions {
		def := def
		t.Run(def.Name, func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "Home With Spaces テスト")
			writeTestFile(t, filepath.Join(home, ".toolkitbox", "canonical.json"),
				`{"servers":{"fs":{"name":"fs","command":"npx","args":["-y","server-fs"]}}}`)
			cfgPath := def.GetMCPServersPath(home)
			var seed string
			switch {
			case strings.Contains(string(def.Format), "toml") || strings.HasSuffix(cfgPath, ".toml"):
				seed = "keep = \"me\"\n"
			case strings.Contains(string(def.Format), "yaml") || strings.HasSuffix(cfgPath, ".yaml") || strings.HasSuffix(cfgPath, ".yml"):
				seed = "keep: me\n"
			default:
				seed = `{"keep":"me"}`
			}
			writeTestFile(t, cfgPath, seed)
			sc := NewWithHome(home)
			if err := sc.ScanAll(); err != nil {
				t.Fatal(err)
			}
			if _, err := sc.SyncCanonicalOptions(SyncOptions{Targets: []string{def.Name}}); err != nil {
				t.Fatalf("sync into %s: %v", def.Name, err)
			}
			raw, err := os.ReadFile(cfgPath)
			if err != nil {
				t.Fatalf("read %s: %v", cfgPath, err)
			}
			if !strings.Contains(string(raw), "keep") || !strings.Contains(string(raw), "me") {
				t.Errorf("%s: unknown top-level field lost after sync: %s", def.Name, raw)
			}
			if _, err := sc.UndoLast(); err != nil {
				t.Fatalf("%s: undo: %v", def.Name, err)
			}
			rawAfter, _ := os.ReadFile(cfgPath)
			if !strings.Contains(string(rawAfter), "keep") || !strings.Contains(string(rawAfter), "me") {
				t.Errorf("%s: unknown field lost after undo: %s", def.Name, rawAfter)
			}
		})
	}
}
