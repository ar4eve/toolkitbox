package scanner

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func writeCanonical(t *testing.T, home string, servers map[string]config.MCPServer) {
	t.Helper()
	cf := &CanonicalFile{Servers: servers}
	if err := SaveCanonical(home, cf); err != nil {
		t.Fatal(err)
	}
}

func TestSyncCanonicalAccurateCounts(t *testing.T) {
	home := t.TempDir()
	claude := config.FindToolByName("claude")
	writeTestFile(t, claude.GetMCPServersPath(home),
		`{"mcpServers": {"a": {"command": "x"}}}`)
	writeCanonical(t, home, map[string]config.MCPServer{
		"a": {Name: "a", Command: "x"},
		"b": {Name: "b", Command: "y"},
	})

	sc := NewWithHome(home)
	dry, err := sc.SyncCanonical([]string{"claude"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if dry["claude"] != 1 {
		t.Errorf("dry-run should count only the missing server: got %d", dry["claude"])
	}

	applied, err := sc.SyncCanonical([]string{"claude"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if applied["claude"] != 1 {
		t.Errorf("apply should report 1 change: got %d", applied["claude"])
	}
	if out := readTestFile(t, claude.GetMCPServersPath(home)); !strings.Contains(out, `"b"`) {
		t.Errorf("synced server missing from file:\n%s", out)
	}

	// Second dry-run: everything in sync → 0.
	sc2 := NewWithHome(home)
	dry2, err := sc2.SyncCanonical([]string{"claude"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if dry2["claude"] != 0 {
		t.Errorf("in-sync dry-run should be 0: got %d", dry2["claude"])
	}
}

func TestSyncCanonicalEnablesStateListEntry(t *testing.T) {
	home := t.TempDir()
	claude := config.FindToolByName("claude")
	writeTestFile(t, claude.GetMCPServersPath(home),
		`{"mcpServers": {"a": {"command": "x"}}, "disabledMcpServers": ["a"]}`)
	writeCanonical(t, home, map[string]config.MCPServer{
		"a": {Name: "a", Command: "x"},
	})

	sc := NewWithHome(home)
	dry, err := sc.SyncCanonical([]string{"claude"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if dry["claude"] != 0 {
		t.Fatalf("definition already matches canonical; enable state must not count as drift: got %d", dry["claude"])
	}
	if _, err := sc.SyncCanonical([]string{"claude"}, false); err != nil {
		t.Fatal(err)
	}

	sc2 := NewWithHome(home)
	if err := sc2.ScanAll(); err != nil {
		t.Fatal(err)
	}
	for _, m := range sc2.MCPServers() {
		if m.Tool == "claude" && m.Name == "a" && m.Enabled {
			t.Error("sync must preserve per-tool disabled state")
		}
	}
}

func TestSyncCanonicalSkipsCommentedJSON(t *testing.T) {
	home := t.TempDir()
	opencode := config.FindToolByName("opencode")
	path := opencode.GetMCPServersPath(home)
	content := "{\n // precious comment\n \"mcpServers\": {\"a\": {\"command\": \"x\"}}\n}"
	writeTestFile(t, path, content)
	writeCanonical(t, home, map[string]config.MCPServer{
		"b": {Name: "b", Command: "y"},
	})

	sc := NewWithHome(home)
	res, err := sc.SyncCanonical([]string{"opencode"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if res["opencode"] != 0 {
		t.Errorf("commented config must be skipped with 0 changes: got %d", res["opencode"])
	}
	if readTestFile(t, path) != content {
		t.Error("skipped sync must not modify the file")
	}
}

func TestToggleRefusesCommentedTOML(t *testing.T) {
	home := t.TempDir()
	codex := config.FindToolByName("codex")
	path := codex.GetMCPServersPath(home)
	content := "# team comment\nmodel = \"gpt-5\"\n\n[mcp_servers.files]\ncommand = \"python\"\n"
	writeTestFile(t, path, content)

	_, err := ToggleMCPServerInFile(home, path, codex.Format, codex.Name, "files", false, false, nil)
	if err == nil {
		t.Fatal("expected refusal for commented TOML")
	}
	if readTestFile(t, path) != content {
		t.Error("refused toggle must not modify the file")
	}

	t.Setenv("TOOLKITBOX_ALLOW_COMMENT_STRIP", "1")
	if _, err := ToggleMCPServerInFile(home, path, codex.Format, codex.Name, "files", false, false, nil); err != nil {
		t.Fatalf("opt-in strip should allow TOML toggle: %v", err)
	}
	if out := readTestFile(t, path); !strings.Contains(out, "enabled = false") {
		t.Errorf("toml toggle missing:\n%s", out)
	}
}

func TestProbeServerRemote(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"capabilities":{},"serverInfo":{"name":"ok"}}}`))
	}))
	defer ok.Close()
	if h, _ := ProbeServer(config.MCPServer{Name: "r", URL: ok.URL}); h != "ok" {
		t.Errorf("valid initialize JSON-RPC should be ok, got %q", h)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer bad.Close()
	if h, _ := ProbeServer(config.MCPServer{Name: "r", URL: bad.URL}); h != "fail" {
		t.Errorf("HTTP 500 should be fail, got %q", h)
	}
}

func TestProbeServerStdio(t *testing.T) {
	// Non-MCP stdout (echo prints a blank line) must not report healthy.
	if h, _ := ProbeServer(config.MCPServer{Name: "e", Command: "echo"}); h == "ok" {
		t.Errorf("echo probe must not be ok, got %q", h)
	}
	if h, _ := ProbeServer(config.MCPServer{Name: "x", Command: "definitely-not-a-binary-xyz"}); h != "fail" {
		t.Errorf("missing binary should be fail, got %q", h)
	}
}

func TestSetHealthUpdatesBothCopies(t *testing.T) {
	home := setupHome(t)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	sc.SetHealth("claude", "fs", "ok", "handshake ok")
	foundGlobal, foundTool := false, false
	for _, m := range sc.MCPServers() {
		if m.Tool == "claude" && m.Name == "fs" && m.Health == "ok" {
			foundGlobal = true
		}
	}
	for _, tool := range sc.Tools() {
		if tool.Name != "claude" {
			continue
		}
		for _, m := range tool.MCPServers {
			if m.Name == "fs" && m.Health == "ok" {
				foundTool = true
			}
		}
	}
	if !foundGlobal || !foundTool {
		t.Error("SetHealth must update global list and tool copy")
	}
}

func TestFetchMarketplaceShapes(t *testing.T) {
	item := `{"name":"web-design","description":"Design UIs","installCmd":"npx skills add x"}`
	cases := map[string]string{
		"items":   `{"items":[` + item + `]}`,
		"skills":  `{"skills":[` + item + `]}`,
		"results": `{"results":[` + item + `]}`,
		"data":    `{"data":[` + item + `]}`,
		"bare":    `[` + item + `]`,
	}
	for name, body := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
		}))
		items, err := fetchMarketplace(srv.URL)
		srv.Close()
		if err != nil {
			t.Errorf("%s: unexpected error: %v", name, err)
			continue
		}
		if len(items) != 1 || items[0].Name != "web-design" {
			t.Errorf("%s: wrong items: %+v", name, items)
		}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	_, err := fetchMarketplace(srv.URL)
	srv.Close()
	if err == nil || !strings.Contains(err.Error(), "marketplace unavailable") {
		t.Errorf("500 should be a marketplace-unavailable error, got %v", err)
	}
}

func TestFindProjectRoot(t *testing.T) {
	// No .git anywhere up-tree → "" (never cwd).
	plain := t.TempDir()
	if got := config.FindProjectRoot(plain); got != "" {
		// Only acceptable if the temp dir itself sits inside a repo
		// (e.g. TMPDIR under $HOME project) — then it must be that root.
		if _, err := os.Stat(filepath.Join(got, ".git")); err != nil {
			t.Errorf("expected empty root, got %q", got)
		}
	}

	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(repo, "a", "b")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := config.FindProjectRoot(nested); got != repo {
		t.Errorf("expected repo root %q, got %q", repo, got)
	}
}

func TestResolveProjectPaths(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, ".mcp.json"), `{"mcpServers":{}}`)
	paths := config.ResolveProjectPaths(root)
	if paths["claude"] != filepath.Join(root, ".mcp.json") {
		t.Errorf("claude project path not resolved: %v", paths)
	}
	if _, ok := paths["cursor"]; ok {
		t.Errorf("cursor has no project file, should be absent: %v", paths)
	}
}

func TestCoerceHelpersStrict(t *testing.T) {
	fields := map[string]any{
		"command": "npx",
		"args":    []any{"-y", map[string]any{"nested": true}, []any{"deep"}},
		"env": map[string]any{
			"OK":     "yes",
			"NUM":    float64(3),
			"NESTED": map[string]any{"a": "b"},
		},
	}
	srv, ok := parseServerEntry(fields, "s", "t", false)
	if !ok {
		t.Fatal("server should parse")
	}
	if len(srv.Args) != 1 || srv.Args[0] != "-y" {
		t.Errorf("nested args must be skipped, got %v", srv.Args)
	}
	if len(srv.Env) != 2 || srv.Env["OK"] != "yes" || srv.Env["NUM"] != "3" {
		t.Errorf("nested env must be skipped, got %v", srv.Env)
	}
	if _, bad := srv.Env["NESTED"]; bad {
		t.Error("nested env object leaked into env map")
	}
}
