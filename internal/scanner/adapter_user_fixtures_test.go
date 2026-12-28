package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func copyAdapterFixture(t *testing.T, home, tool, fixture string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "adapters", fixture))
	if err != nil {
		t.Fatalf("read fixture %s: %v", fixture, err)
	}
	path := config.FindToolByName(tool).GetMCPServersPath(home)
	writeTestFile(t, path, string(raw))
	return path
}

func scanFixture(t *testing.T, home string) *Scanner {
	t.Helper()
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	return sc
}

func serverByName(t *testing.T, sc *Scanner, tool, name string) config.MCPServer {
	t.Helper()
	for _, s := range sc.MCPServers() {
		if s.Tool == tool && s.Name == name {
			return s
		}
	}
	t.Fatalf("server %s/%s not found in %+v", tool, name, sc.MCPServers())
	return config.MCPServer{}
}

func TestCursorJSONCCommentsAndWindowsPathsFixture(t *testing.T) {
	home := t.TempDir()
	path := copyAdapterFixture(t, home, "cursor", "cursor-windows-jsonc.json")
	writeTestFile(t, filepath.Join(home, ".toolkitbox", "canonical.json"),
		`{"servers":{"filesystem":{"name":"filesystem","command":"npx","args":["-y","@modelcontextprotocol/server-filesystem","C:\\Users\\Alice\\Projects","~/notes"]}}}`)
	sc := scanFixture(t, home)
	srv := serverByName(t, sc, "cursor", "filesystem")
	if srv.Command != "npx" || len(srv.Args) != 4 || srv.Args[2] != `C:\Users\Alice\Projects` {
		t.Fatalf("windows args not preserved: %+v", srv)
	}
	if len(srv.Args) < 4 || srv.Args[2] != `C:\Users\Alice\Projects` || srv.Args[3] != "~/notes" {
		t.Fatalf("windows/relative path args = %+v", srv.Args)
	}
	before, _ := os.ReadFile(path)
	if err := sc.ApplyServerToggle(srv, false); err == nil {
		t.Fatal("commented JSONC config should refuse rewriting")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatalf("commented config changed:\nbefore: %s\nafter: %s", before, after)
	}
	// Sync also skips commented configs instead of destroying comments.
	res, err := sc.SyncCanonicalOptions(SyncOptions{Targets: []string{"cursor"}})
	if err != nil {
		t.Fatal(err)
	}
	if res["cursor"] != 0 {
		t.Fatalf("commented cursor config should have 0 changes, got %d", res["cursor"])
	}
	if again, _ := os.ReadFile(path); string(again) != string(before) {
		t.Fatal("sync modified commented cursor config")
	}
}

func TestGooseYAMLCommentsMixedShapesFixture(t *testing.T) {
	home := t.TempDir()
	path := copyAdapterFixture(t, home, "goose", "goose-mixed.yaml")
	sc := scanFixture(t, home)
	local := serverByName(t, sc, "goose", "filesystem")
	remote := serverByName(t, sc, "goose", "docs")
	if local.Command != "npx" || local.Enabled != true || len(local.Env) != 1 {
		t.Fatalf("goose local mapping wrong: %+v", local)
	}
	if remote.URL != "https://mcp.example.test/mcp" || remote.Enabled {
		t.Fatalf("goose remote mapping wrong: %+v", remote)
	}
	if err := sc.ApplyServerToggle(local, false); err != nil {
		t.Fatalf("toggle goose server: %v", err)
	}
	raw, _ := os.ReadFile(path)
	for _, want := range []string{"# Sanitized fixture", "GOOSE_PROVIDER", "keep: me", "timeout: 300", "enabled: false"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("goose YAML lost %q after toggle:\n%s", want, raw)
		}
	}
	sc = scanFixture(t, home)
	local = serverByName(t, sc, "goose", "filesystem")
	if local.Enabled {
		t.Fatal("goose server should be disabled after toggle")
	}
}

func TestOpenCodeV2ArrayAndEnvironmentFixture(t *testing.T) {
	home := t.TempDir()
	copyAdapterFixture(t, home, "opencode", "opencode-v2-array.json")
	sc := scanFixture(t, home)
	local := serverByName(t, sc, "opencode", "filesystem")
	remote := serverByName(t, sc, "opencode", "docs")
	if local.Command != "npx" || strings.Join(local.Args, " ") != "-y @modelcontextprotocol/server-filesystem C:\\Users\\Alice\\Projects" {
		t.Fatalf("opencode array command not parsed: %+v", local)
	}
	if local.Env["WORKSPACE_ROOT"] == "" {
		t.Fatalf("opencode environment not mapped: %+v", local)
	}
	if local.Enabled != true || remote.Enabled != false || remote.URL == "" {
		t.Fatalf("opencode enabled/remote mapping: local=%+v remote=%+v", local, remote)
	}
	if !strings.Contains(strings.Join(local.Args, " "), `C:\Users\Alice\Projects`) {
		t.Fatalf("windows path missing from args: %+v", local.Args)
	}
}

func TestZedMixedLocalRemoteFixture(t *testing.T) {
	home := t.TempDir()
	copyAdapterFixture(t, home, "zed", "zed-mixed.json")
	sc := scanFixture(t, home)
	local := serverByName(t, sc, "zed", "filesystem")
	remote := serverByName(t, sc, "zed", "docs")
	if local.Command != "npx" || local.Env["WORKSPACE_ROOT"] == "" {
		t.Fatalf("zed local mapping wrong: %+v", local)
	}
	if remote.URL != "https://mcp.example.test/mcp" || len(remote.Headers) != 1 {
		t.Fatalf("zed remote mapping wrong: %+v", remote)
	}
}

func TestCodexCommentedFixtureScanOnly(t *testing.T) {
	home := t.TempDir()
	path := copyAdapterFixture(t, home, "codex", "codex-comments.toml")
	sc := scanFixture(t, home)
	srv := serverByName(t, sc, "codex", "filesystem")
	if srv.Command != "npx" || srv.Enabled {
		t.Fatalf("codex fixture mapping wrong: %+v", srv)
	}
	before, _ := os.ReadFile(path)
	if err := sc.ApplyServerToggle(srv, true); err == nil {
		t.Fatal("commented TOML should refuse rewriting")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("commented TOML was modified")
	}
}
