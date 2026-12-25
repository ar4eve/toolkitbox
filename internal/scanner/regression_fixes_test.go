package scanner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func TestOpenCodeV2ToggleDisableEnable(t *testing.T) {
	home := t.TempDir()
	cfg := filepath.Join(home, ".config", "opencode", "opencode.json")
	writeTestFile(t, cfg, `{"mcp":{"servers":{"foo":{"type":"local","command":["npx","-y","x"],"disabled":false}}}}`)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	if len(sc.MCPServers()) != 1 || !sc.MCPServers()[0].Enabled {
		t.Fatalf("V2 server not scanned: %+v", sc.MCPServers())
	}
	srv := sc.MCPServers()[0]
	if err := sc.ApplyServerToggle(srv, false); err != nil {
		t.Fatalf("disable V2 server: %v", err)
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(readTestFile(t, cfg)), &data); err != nil {
		t.Fatal(err)
	}
	mcp := data["mcp"].(map[string]any)
	servers := mcp["servers"].(map[string]any)
	foo := servers["foo"].(map[string]any)
	if foo["disabled"] != true {
		t.Errorf("V2 disable must set disabled=true: %v", foo)
	}
	if _, has := foo["enabled"]; has {
		t.Errorf("V2 disable must not write enabled: %v", foo)
	}
	// Re-scan and enable again.
	sc2 := NewWithHome(home)
	if err := sc2.ScanAll(); err != nil {
		t.Fatal(err)
	}
	if sc2.MCPServers()[0].Enabled {
		t.Fatal("disabled V2 server scanned as enabled")
	}
	if err := sc2.ApplyServerToggle(sc2.MCPServers()[0], true); err != nil {
		t.Fatalf("enable V2 server: %v", err)
	}
	sc3 := NewWithHome(home)
	if err := sc3.ScanAll(); err != nil {
		t.Fatal(err)
	}
	if !sc3.MCPServers()[0].Enabled {
		t.Error("re-enabled V2 server still disabled")
	}
}

func TestClaudeLocalScopeScanAndToggle(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	claudeCfg := filepath.Join(home, ".claude.json")
	writeTestFile(t, claudeCfg, `{
	  "mcpServers": {"userSrv": {"command": "echo", "args": ["user"]}},
	  "projects": {"`+cwd+`": {"mcpServers": {"localSrv": {"command": "echo", "args": ["local"]}}}}
	}`)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	var user, local *config.MCPServer
	for i := range sc.MCPServers() {
		m := &sc.MCPServers()[i]
		if m.Tool != "claude" {
			continue
		}
		switch m.Scope {
		case "global":
			if m.Name == "userSrv" {
				user = m
			}
		case "local":
			if m.Name == "localSrv" {
				local = m
			}
		}
	}
	if user == nil || local == nil {
		t.Fatalf("expected user and local Claude scopes, got %+v", sc.MCPServers())
	}
	if !user.Enabled || !local.Enabled {
		t.Fatalf("both should start enabled: user=%v local=%v", user.Enabled, local.Enabled)
	}
	if err := sc.ApplyServerToggle(*local, false); err != nil {
		t.Fatalf("toggle local server: %v", err)
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(readTestFile(t, claudeCfg)), &data); err != nil {
		t.Fatal(err)
	}
	proj := data["projects"].(map[string]any)[cwd].(map[string]any)
	list := jsonStringList(proj["disabledMcpServers"])
	if len(list) != 1 || list[0] != "localSrv" {
		t.Errorf("expected projects[cwd].disabledMcpServers to contain localSrv, got %v", list)
	}
	// Rescan: local is disabled, user stays enabled.
	sc2 := NewWithHome(home)
	if err := sc2.ScanAll(); err != nil {
		t.Fatal(err)
	}
	for _, m := range sc2.MCPServers() {
		if m.Tool != "claude" {
			continue
		}
		if m.Scope == "local" && m.Enabled {
			t.Error("local server should scan disabled after toggle")
		}
		if m.Scope == "global" && !m.Enabled {
			t.Error("global server should remain enabled")
		}
	}
}

func TestClaudeProjectConfigToggleUsesSettingsList(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)
	projFile := filepath.Join(repo, ".mcp.json")
	orig := `{"mcpServers":{"proj":{"command":"echo","args":["hi"]}}}`
	writeTestFile(t, projFile, orig)

	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	var proj *config.MCPServer
	for i := range sc.MCPServers() {
		m := &sc.MCPServers()[i]
		if m.Tool == "claude" && m.Scope == "project" && m.Name == "proj" {
			proj = m
		}
	}
	if proj == nil {
		t.Fatalf("project server not scanned: %+v", sc.MCPServers())
	}
	if err := sc.ApplyServerToggle(*proj, false); err != nil {
		t.Fatalf("toggle project server: %v", err)
	}
	settings := filepath.Join(repo, ".claude", "settings.local.json")
	var data map[string]any
	if err := json.Unmarshal([]byte(readTestFile(t, settings)), &data); err != nil {
		t.Fatalf("settings.local.json missing/invalid: %v", err)
	}
	list := jsonStringList(data["disabledMcpjsonServers"])
	if len(list) != 1 || list[0] != "proj" {
		t.Errorf("disabledMcpjsonServers = %v, want [proj]", list)
	}
	if readTestFile(t, projFile) != orig {
		t.Error("toggling must not rewrite .mcp.json")
	}
	sc2 := NewWithHome(home)
	if err := sc2.ScanAll(); err != nil {
		t.Fatal(err)
	}
	for _, m := range sc2.MCPServers() {
		if m.Tool == "claude" && m.Name == "proj" && m.Enabled {
			t.Error("project server should scan disabled via settings.local.json")
		}
	}
	// Undo should remove the newly created settings file.
	if _, err := sc.UndoLast(); err != nil {
		t.Fatalf("undo: %v", err)
	}
	if _, err := os.Stat(settings); !os.IsNotExist(err) {
		t.Errorf("undo should remove created settings file, stat err=%v", err)
	}
}

func TestScopeCollisionTogglesProjectNotGlobal(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)
	global := filepath.Join(home, ".claude.json")
	globalOrig := `{"mcpServers":{"shared":{"command":"echo","args":["global"]}}}`
	writeTestFile(t, global, globalOrig)
	writeTestFile(t, filepath.Join(repo, ".mcp.json"), `{"mcpServers":{"shared":{"command":"echo","args":["project"]}}}`)

	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	var projectSrv *config.MCPServer
	for i := range sc.MCPServers() {
		m := &sc.MCPServers()[i]
		if m.Tool == "claude" && m.Name == "shared" && m.Scope == "project" {
			projectSrv = m
		}
	}
	if projectSrv == nil {
		t.Fatal("project shared server not found")
	}
	if err := sc.ApplyServerToggle(*projectSrv, false); err != nil {
		t.Fatalf("toggle: %v", err)
	}
	if got := readTestFile(t, global); got != globalOrig {
		t.Errorf("global config changed while toggling project row:\n%s", got)
	}
	settings := filepath.Join(repo, ".claude", "settings.local.json")
	if out := readTestFile(t, settings); !strings.Contains(out, `"shared"`) {
		t.Errorf("project settings missing disabled name: %s", out)
	}
}

func TestCanonicalSyncPerToolShapes(t *testing.T) {
	home := t.TempDir()
	writeCanonical(t, home, map[string]config.MCPServer{
		"srv": {
			Name:    "srv",
			Command: "npx",
			Args:    []string{"-y", "server"},
			Env:     map[string]string{"API_TOKEN": "${API_TOKEN}"},
		},
		"rem": {
			Name:    "rem",
			URL:     "https://example.com/mcp",
			Headers: map[string]string{"Authorization": "Bearer ${TOKEN}"},
		},
	})
	targets := []string{"opencode", "windsurf", "gemini", "qwen", "goose", "codex", "kilo", "crush", "zed", "continue", "cursor", "cline", "claude", "copilot", "roo", "trae", "amazonq"}
	sc := NewWithHome(home)
	res, err := sc.SyncCanonical(targets, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range targets {
		if res[name] != 2 {
			t.Errorf("%s: expected 2 changes, got %d", name, res[name])
		}
	}
	// Idempotent: a fresh dry-run sees every tool in sync.
	sc2 := NewWithHome(home)
	dry, err := sc2.SyncCanonical(targets, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range targets {
		if dry[name] != 0 {
			t.Errorf("%s: dry-run after sync should be 0, got %d", name, dry[name])
		}
	}

	readJSON := func(path string) map[string]any {
		t.Helper()
		var d map[string]any
		if err := json.Unmarshal([]byte(readTestFile(t, path)), &d); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return d
	}

	oc := readJSON(filepath.Join(home, ".config", "opencode", "opencode.json"))
	ocSrv := oc["mcp"].(map[string]any)["servers"].(map[string]any)["srv"].(map[string]any)
	if ocSrv["type"] != "local" {
		t.Errorf("opencode missing type: %v", ocSrv)
	}
	cmd, ok := ocSrv["command"].([]any)
	if !ok || len(cmd) != 3 {
		t.Errorf("opencode command must be array [exe args...]: %v", ocSrv["command"])
	}
	if _, ok := ocSrv["environment"].(map[string]any); !ok {
		t.Errorf("opencode env must use environment: %v", ocSrv)
	}
	if _, has := ocSrv["env"]; has {
		t.Errorf("opencode must not write env: %v", ocSrv)
	}
	ocRem := oc["mcp"].(map[string]any)["servers"].(map[string]any)["rem"].(map[string]any)
	if ocRem["type"] != "remote" || ocRem["url"] != "https://example.com/mcp" {
		t.Errorf("opencode remote shape wrong: %v", ocRem)
	}

	ws := readJSON(filepath.Join(home, ".codeium", "windsurf", "mcp_config.json"))
	wsRem := ws["mcpServers"].(map[string]any)["rem"].(map[string]any)
	if wsRem["serverUrl"] != "https://example.com/mcp" {
		t.Errorf("windsurf remote must use serverUrl: %v", wsRem)
	}
	if _, has := wsRem["url"]; has {
		t.Errorf("windsurf must not write url: %v", wsRem)
	}

	gem := readJSON(filepath.Join(home, ".gemini", "settings.json"))
	gemRem := gem["mcpServers"].(map[string]any)["rem"].(map[string]any)
	if gemRem["httpUrl"] != "https://example.com/mcp" {
		t.Errorf("gemini remote must use httpUrl: %v", gemRem)
	}

	gooseYAML := readTestFile(t, filepath.Join(home, ".config", "goose", "config.yaml"))
	for _, want := range []string{"cmd: npx", "envs:", "uri: https://example.com/mcp", "type: stdio", "type: streamable_http", "name: srv"} {
		if !strings.Contains(gooseYAML, want) {
			t.Errorf("goose config missing %q:\n%s", want, gooseYAML)
		}
	}

	codexTOML := readTestFile(t, filepath.Join(home, ".codex", "config.toml"))
	if !strings.Contains(codexTOML, "bearer_token_env_var = 'TOKEN'") {
		t.Errorf("codex must map Bearer ${TOKEN} to bearer_token_env_var:\n%s", codexTOML)
	}
	if strings.Contains(codexTOML, "headers") {
		t.Errorf("codex must not write headers key:\n%s", codexTOML)
	}

	kilo := readJSON(filepath.Join(home, ".config", "kilo", "kilo.json"))
	if _, ok := kilo["mcp"].(map[string]any)["srv"]; !ok {
		t.Errorf("kilo root must be mcp: %v", kilo)
	}
	crush := readJSON(filepath.Join(home, ".config", "crush", "crush.json"))
	if _, ok := crush["mcp"].(map[string]any)["srv"]; !ok {
		t.Errorf("crush root must be mcp: %v", crush)
	}

	zed := readJSON(filepath.Join(home, ".config", "zed", "settings.json"))
	zedSrv := zed["context_servers"].(map[string]any)["srv"].(map[string]any)
	if _, has := zedSrv["enabled"]; has {
		t.Errorf("zed entry should not carry enabled: %v", zedSrv)
	}
}

func TestCanonicalSyncSkipsUninstalledToolsByDefault(t *testing.T) {
	home := t.TempDir()
	writeCanonical(t, home, map[string]config.MCPServer{
		"srv": {Name: "srv", Command: "echo"},
	})
	t.Setenv("PATH", "")
	config.ResetPathIndex()
	defer config.ResetPathIndex()

	sc := NewWithHome(home)
	res, err := sc.SyncCanonical(nil, false)
	if err != nil {
		t.Fatal(err)
	}
	for name, n := range res {
		if n != 0 {
			t.Errorf("%s: uninstalled tool should not be targeted, got %d changes", name, n)
		}
	}
	entries, _ := os.ReadDir(home)
	for _, e := range entries {
		if e.Name() != ".toolkitbox" {
			t.Errorf("sync created %s for an uninstalled tool", e.Name())
		}
	}
}

func TestCanonicalSyncSkipsCommentedTOMLAndYAML(t *testing.T) {
	home := t.TempDir()
	codexPath := filepath.Join(home, ".codex", "config.toml")
	codexOrig := "# keep me\n[mcp_servers.old]\ncommand = \"echo\"\n"
	writeTestFile(t, codexPath, codexOrig)
	goosePath := filepath.Join(home, ".config", "goose", "config.yaml")
	gooseOrig := "# keep me\nextensions: {}\n"
	writeTestFile(t, goosePath, gooseOrig)
	writeCanonical(t, home, map[string]config.MCPServer{
		"srv": {Name: "srv", Command: "echo"},
	})
	sc := NewWithHome(home)
	res, err := sc.SyncCanonical([]string{"codex", "goose"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if res["codex"] != 0 || res["goose"] != 0 {
		t.Errorf("commented configs must be skipped: %v", res)
	}
	if readTestFile(t, codexPath) != codexOrig {
		t.Error("codex TOML with comments was rewritten")
	}
	if readTestFile(t, goosePath) != gooseOrig {
		t.Error("goose YAML with comments was rewritten")
	}
}

func TestRescanPreservesUndoAndHealth(t *testing.T) {
	home := setupHome(t)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	srv := sc.MCPServers()[0]
	if err := sc.ApplyServerToggle(srv, !srv.Enabled); err != nil {
		t.Fatalf("toggle: %v", err)
	}
	sc.SetHealthFor(srv, "ok", "handshake ok")
	before := sc.HistoryLen()
	if before == 0 {
		t.Fatal("expected undo history")
	}
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	if sc.HistoryLen() != before {
		t.Errorf("rescan dropped undo history: %d -> %d", before, sc.HistoryLen())
	}
	foundHealth := false
	for _, m := range sc.MCPServers() {
		if m.Key() == srv.Key() && m.Health == "ok" {
			foundHealth = true
		}
	}
	if !foundHealth {
		t.Error("rescan dropped remembered health state")
	}
	if _, err := sc.UndoLast(); err != nil {
		t.Errorf("undo after rescan failed: %v", err)
	}
}

func TestFetchMarketplaceLiveShape(t *testing.T) {
	body := `{"query":"git","searchType":"fuzzy","skills":[{"id":"owner/repo/git-commit","source":"owner/repo","skillId":"git-commit","name":"git-commit","installs":50758}]}`
	items, err := decodeMarketplaceBody([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("items = %d, want 1", len(items))
	}
	it := items[0]
	if it.Installs != 50758 {
		t.Errorf("installs = %d, want 50758", it.Installs)
	}
	if it.InstallCmd != "npx skills add owner/repo --skill git-commit" {
		t.Errorf("install cmd = %q", it.InstallCmd)
	}
	if it.Repo != "owner/repo" {
		t.Errorf("repo = %q", it.Repo)
	}
}
