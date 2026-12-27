package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func TestEveryAdapterToggleOffOnPreservesUnknownFields(t *testing.T) {
	for _, def := range config.ToolDefinitions {
		def := def
		t.Run(def.Name, func(t *testing.T) {
			if def.StateList == nil {
				spec := canonicalSpecFor(def, nil)
				if spec.stateKey == "" && def.Name != "copilot" {
					t.Skip("adapter has no disable convention")
				}
			}
			home := t.TempDir()
			writeTestFile(t, filepath.Join(home, ".toolkitbox", "canonical.json"),
				`{"servers":{"fs":{"name":"fs","command":"npx","args":["-y","server-fs"]}}}`)
			cfgPath := def.GetMCPServersPath(home)
			seed := `{"keep":"me"}`
			switch {
			case strings.Contains(string(def.Format), "toml") || strings.HasSuffix(cfgPath, ".toml"):
				seed = "keep = \"me\"\n"
			case strings.Contains(string(def.Format), "yaml") || strings.HasSuffix(cfgPath, ".yaml") || strings.HasSuffix(cfgPath, ".yml"):
				seed = "keep: me\n"
			}
			writeTestFile(t, cfgPath, seed)
			sc := NewWithHome(home)
			if err := sc.ScanAll(); err != nil {
				t.Fatal(err)
			}
			if _, err := sc.SyncCanonicalOptions(SyncOptions{Targets: []string{def.Name}}); err != nil {
				t.Fatalf("sync into %s: %v", def.Name, err)
			}
			if err := sc.ScanAll(); err != nil {
				t.Fatal(err)
			}
			server, ok := findServerForTool(sc.MCPServers(), def.Name, "fs")
			if !ok {
				t.Fatalf("%s: synced server not found", def.Name)
			}
			if err := sc.ApplyServerToggle(server, false); err != nil {
				t.Fatalf("%s: toggle off: %v", def.Name, err)
			}
			if err := sc.ScanAll(); err != nil {
				t.Fatal(err)
			}
			server, ok = findServerForTool(sc.MCPServers(), def.Name, "fs")
			if !ok || server.Enabled {
				t.Fatalf("%s: server should be disabled after toggle off: found=%v enabled=%v", def.Name, ok, server.Enabled)
			}
			if err := sc.ApplyServerToggle(server, true); err != nil {
				t.Fatalf("%s: toggle on: %v", def.Name, err)
			}
			if err := sc.ScanAll(); err != nil {
				t.Fatal(err)
			}
			server, ok = findServerForTool(sc.MCPServers(), def.Name, "fs")
			if !ok || !server.Enabled {
				t.Fatalf("%s: server should be enabled after toggle on: found=%v enabled=%v", def.Name, ok, server.Enabled)
			}
			raw, err := os.ReadFile(cfgPath)
			if err != nil {
				t.Fatalf("read %s: %v", cfgPath, err)
			}
			if !strings.Contains(string(raw), "keep") || !strings.Contains(string(raw), "me") {
				t.Errorf("%s: unknown field lost across toggles: %s", def.Name, raw)
			}
		})
	}
}

func findServerForTool(servers []config.MCPServer, tool, name string) (config.MCPServer, bool) {
	for _, s := range servers {
		if s.Tool == tool && s.Name == name {
			return s, true
		}
	}
	return config.MCPServer{}, false
}
