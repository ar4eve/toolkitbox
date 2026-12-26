package scanner

import (
	"path/filepath"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

// TestEveryAdapterCanonicalRoundTrip writes a server into every supported
// client through canonical sync, verifies scan sees it, and verifies undo
// removes it. This is the adapter correctness matrix; any writer/parser
// drift fails the named subtest.
func TestEveryAdapterCanonicalRoundTrip(t *testing.T) {
	for _, def := range config.ToolDefinitions {
		def := def
		t.Run(def.Name, func(t *testing.T) {
			home := t.TempDir()
			writeTestFile(t, filepath.Join(home, ".toolkitbox", "canonical.json"),
				`{"servers":{"fs":{"name":"fs","command":"npx","args":["-y","server-fs"]}}}`)
			sc := NewWithHome(home)
			if err := sc.ScanAll(); err != nil {
				t.Fatal(err)
			}
			if _, err := sc.SyncCanonicalOptions(SyncOptions{Targets: []string{def.Name}}); err != nil {
				t.Fatalf("canonical sync into %s: %v", def.Name, err)
			}
			if err := sc.ScanAll(); err != nil {
				t.Fatal(err)
			}
			found := false
			for _, m := range sc.MCPServers() {
				if m.Tool == def.Name && m.Name == "fs" {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("%s: synced server not visible after scan (config %s)", def.Name, def.GetMCPServersPath(home))
			}
			if sc.HistoryLen() == 0 {
				t.Fatalf("%s: sync was not undoable", def.Name)
			}
			if _, err := sc.UndoLast(); err != nil {
				t.Fatalf("%s: undo: %v", def.Name, err)
			}
			if err := sc.ScanAll(); err != nil {
				t.Fatal(err)
			}
			for _, m := range sc.MCPServers() {
				if m.Tool == def.Name && m.Name == "fs" {
					t.Fatalf("%s: server still present after undo", def.Name)
				}
			}
		})
	}
}
