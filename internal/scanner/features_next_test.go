package scanner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func readJSONServer(t *testing.T, path, root, name string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("bad json %s: %v\n%s", path, err, raw)
	}
	section, _ := doc[root].(map[string]any)
	srv, _ := section[name].(map[string]any)
	return srv
}

func TestSaveAdoptDeleteCanonicalServerWithUndo(t *testing.T) {
	home := t.TempDir()
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	if err := sc.SaveCanonicalServer("fs", config.MCPServer{
		Command: "npx", Args: []string{"-y", "fs-mcp"},
		Env: map[string]string{"TOKEN": "${TOKEN}"}, Tools: []string{"read"},
	}); err != nil {
		t.Fatal(err)
	}
	got, err := sc.CanonicalServer("fs")
	if err != nil || got.Command != "npx" || len(got.Args) != 2 || got.Env["TOKEN"] != "${TOKEN}" {
		t.Fatalf("saved server wrong: %+v err=%v", got, err)
	}
	if err := sc.SaveCanonicalServer("bad name", config.MCPServer{Command: "x"}); err == nil {
		t.Error("name with space should fail validation")
	}
	if err := sc.SaveCanonicalServer("empty", config.MCPServer{}); err == nil {
		t.Error("server with no command/url should fail validation")
	}
	if err := sc.SetProfile("work", "", []string{"fs"}); err != nil {
		t.Fatal(err)
	}
	// Adopt overwrites the definition but keeps canonical filters when the
	// source has none.
	if err := sc.AdoptServerDefinition(config.MCPServer{
		Tool: "claude", Name: "fs", Command: "bunx", Args: []string{"fs"},
	}); err != nil {
		t.Fatal(err)
	}
	got, _ = sc.CanonicalServer("fs")
	if got.Command != "bunx" || len(got.Tools) != 1 || got.Tools[0] != "read" {
		t.Errorf("adopt should overwrite definition and keep filters: %+v", got)
	}
	if _, err := sc.UndoLast(); err != nil {
		t.Fatal(err)
	}
	got, _ = sc.CanonicalServer("fs")
	if got.Command != "npx" {
		t.Errorf("undo should restore pre-adopt canonical: %+v", got)
	}
	if err := sc.DeleteCanonicalServer("fs"); err != nil {
		t.Fatal(err)
	}
	if _, err := sc.CanonicalServer("fs"); err == nil {
		t.Error("deleted server still present")
	}
	profiles, _, _ := sc.CanonicalProfiles()
	if len(profiles) != 1 || len(profiles[0].Servers) != 0 {
		t.Errorf("delete should prune profile server refs: %+v", profiles)
	}
}

func TestReplaceCanonicalSecretAndUndo(t *testing.T) {
	home := t.TempDir()
	sc := NewWithHome(home)
	if err := sc.SaveCanonicalServer("gh", config.MCPServer{
		Command: "npx",
		Env:     map[string]string{"GITHUB_TOKEN": "ghp_literalvalue1234567890", "PLAIN": "hello"},
		Headers: map[string]string{"Authorization": "Bearer sk-literalvalue1234567890"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := sc.ReplaceCanonicalSecret("gh", "env", "GITHUB_TOKEN", "GITHUB_TOKEN"); err != nil {
		t.Fatal(err)
	}
	got, _ := sc.CanonicalServer("gh")
	if got.Env["GITHUB_TOKEN"] != "${GITHUB_TOKEN}" {
		t.Errorf("env ref not applied: %+v", got.Env)
	}
	if got.Env["PLAIN"] != "hello" {
		t.Errorf("non-secret env changed: %+v", got.Env)
	}
	if err := sc.ReplaceCanonicalSecret("gh", "headers", "Authorization", "GITHUB_TOKEN"); err != nil {
		t.Fatal(err)
	}
	got, _ = sc.CanonicalServer("gh")
	if got.Headers["Authorization"] != "Bearer ${GITHUB_TOKEN}" {
		t.Errorf("header ref not applied: %+v", got.Headers)
	}
	if err := sc.ReplaceCanonicalSecret("gh", "env", "GITHUB_TOKEN", "bad-name"); err == nil {
		t.Error("invalid env var should fail")
	}
	if err := sc.ReplaceCanonicalSecret("missing", "env", "TOKEN", "TOKEN"); err == nil {
		t.Error("missing server should fail")
	}
	if _, err := sc.UndoLast(); err != nil {
		t.Fatal(err)
	}
	got, _ = sc.CanonicalServer("gh")
	if got.Headers["Authorization"] == "Bearer ${GITHUB_TOKEN}" {
		t.Error("undo should restore header literal")
	}
	if got.Env["GITHUB_TOKEN"] != "${GITHUB_TOKEN}" {
		t.Error("undo should only revert the last replacement")
	}
}

func TestSyncPreviewChangesNotesAndApply(t *testing.T) {
	home := t.TempDir()
	claude := config.FindToolByName("claude")
	path := claude.GetMCPServersPath(home)
	writeTestFile(t, path, `{"mcpServers":{"fs":{"command":"old"}}}`)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	if err := sc.SaveCanonicalServer("fs", config.MCPServer{
		Command: "npx", ExcludeTools: []string{"write"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := sc.SaveCanonicalServer("gh", config.MCPServer{Command: "node"}); err != nil {
		t.Fatal(err)
	}
	res, err := sc.SyncCanonicalOptions(SyncOptions{Targets: []string{"claude"}, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if res["claude"] != 2 {
		t.Fatalf("expected 2 changes, got %v", res)
	}
	changes := sc.LastSyncChanges()
	if len(changes) != 2 {
		t.Fatalf("expected per-server changes, got %+v", changes)
	}
	actions := map[string]string{}
	for _, c := range changes {
		actions[c.Name] = c.Action
	}
	if actions["fs"] != "update" || actions["gh"] != "add" {
		t.Errorf("wrong change actions: %+v", changes)
	}
	notes := sc.LastSyncNotes()
	if len(notes) == 0 || !strings.Contains(strings.Join(notes, " "), "filters not supported") {
		t.Errorf("expected capability note for claude deny filters: %+v", notes)
	}
	if _, err := sc.SyncCanonicalOptions(SyncOptions{Targets: []string{"claude"}}); err != nil {
		t.Fatal(err)
	}
	srv := readJSONServer(t, path, "mcpServers", "fs")
	if srv["command"] != "npx" {
		t.Errorf("sync did not update fs: %+v", srv)
	}
	if _, ok := srv["disabled_tools"]; ok {
		t.Errorf("claude should not get unsupported filter field: %+v", srv)
	}
	res, _ = sc.SyncCanonicalOptions(SyncOptions{Targets: []string{"claude"}, DryRun: true})
	if res["claude"] != 0 {
		t.Errorf("post-sync dry run should be 0, got %v", res)
	}

	// Profile prune reports explicit removes.
	if err := sc.SetProfile("onlygh", "", []string{"gh"}); err != nil {
		t.Fatal(err)
	}
	res, err = sc.SyncCanonicalOptions(SyncOptions{Targets: []string{"claude"}, Profile: "onlygh", DryRun: true})
	if err != nil || res["claude"] != 1 {
		t.Fatalf("profile dry run = %v err=%v", res, err)
	}
	removed := false
	for _, c := range sc.LastSyncChanges() {
		if c.Name == "fs" && c.Action == "remove" {
			removed = true
		}
	}
	if !removed {
		t.Errorf("profile prune should report remove fs: %+v", sc.LastSyncChanges())
	}
}

func TestCodexAndCrushToolFilters(t *testing.T) {
	home := t.TempDir()
	codex := config.FindToolByName("codex")
	crush := config.FindToolByName("crush")
	writeTestFile(t, codex.GetMCPServersPath(home), "")
	writeTestFile(t, crush.GetMCPServersPath(home), `{"mcp":{}}`)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	if err := sc.SaveCanonicalServer("fs", config.MCPServer{
		Command: "npx", Tools: []string{"read"}, ExcludeTools: []string{"write"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := sc.SyncCanonicalOptions(SyncOptions{Targets: []string{"codex", "crush"}}); err != nil {
		t.Fatal(err)
	}
	cx := readJSONServer(t, crush.GetMCPServersPath(home), "mcp", "fs")
	if len(cx["enabled_tools"].([]any)) != 1 || len(cx["disabled_tools"].([]any)) != 1 {
		t.Errorf("crush filter fields wrong: %+v", cx)
	}
	raw, err := os.ReadFile(codex.GetMCPServersPath(home))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "enabled_tools") || !strings.Contains(string(raw), "disabled_tools") {
		t.Errorf("codex TOML missing filter fields:\n%s", raw)
	}
	allow, deny := ToolFilterSupport("codex")
	if allow != "enabled_tools" || deny != "disabled_tools" {
		t.Errorf("codex capability wrong: %q %q", allow, deny)
	}
	if allow, deny := ToolFilterSupport("copilot"); allow != "tools" || deny != "" {
		t.Errorf("copilot capability wrong: %q %q", allow, deny)
	}
	if allow, deny := ToolFilterSupport("claude"); allow != "" || deny != "" {
		t.Errorf("claude should have no per-entry filters: %q %q", allow, deny)
	}
	res, err := sc.SyncCanonicalOptions(SyncOptions{Targets: []string{"codex", "crush"}, DryRun: true})
	if err != nil || res["codex"] != 0 || res["crush"] != 0 {
		t.Errorf("filter sync should converge: %v err=%v", res, err)
	}
}

func TestProjectCanonicalScopeAndProfileTargets(t *testing.T) {
	home := t.TempDir()
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, ".toolkitbox", "canonical.json"), `{
		"servers": {
			"fs": {"name": "fs", "command": "npx", "args": ["fs-mcp"]},
			"gh": {"name": "gh", "command": "node", "args": ["gh-mcp"]}
		},
		"profiles": {"work": {"servers": ["fs"], "tools": ["claude"]}},
		"active_profile": "work"
	}`)
	claudeProject := filepath.Join(root, ".mcp.json")
	cursorProject := filepath.Join(root, ".cursor", "mcp.json")
	writeTestFile(t, claudeProject, `{"mcpServers":{}}`)
	writeTestFile(t, cursorProject, `{"mcpServers":{}}`)
	// Global configs exist too and must stay untouched.
	globalClaude := config.FindToolByName("claude").GetMCPServersPath(home)
	writeTestFile(t, globalClaude, `{"mcpServers":{"global-only":{"command":"keep"}}}`)

	sc := NewWithHome(home)
	sc.SetProjectRoot(root)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	if sc.CanonicalScope() != "project" {
		t.Fatalf("scope = %q, want project", sc.CanonicalScope())
	}
	if _, err := sc.SyncCanonicalOptions(SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	// Profile tools restrict claude only: cursor project config untouched.
	srv := readJSONServer(t, claudeProject, "mcpServers", "fs")
	if srv["command"] != "npx" {
		t.Errorf("project claude sync missing fs: %+v", srv)
	}
	if srv := readJSONServer(t, claudeProject, "mcpServers", "gh"); len(srv) > 0 {
		t.Error("active profile should prune gh from project config")
	}
	cursorRaw, _ := os.ReadFile(cursorProject)
	if strings.Contains(string(cursorRaw), `"fs"`) {
		t.Errorf("profile tools restriction should exclude cursor:\n%s", cursorRaw)
	}
	globalRaw, _ := os.ReadFile(globalClaude)
	if !strings.Contains(string(globalRaw), "global-only") || strings.Contains(string(globalRaw), `"fs"`) {
		t.Errorf("project sync must not touch global config:\n%s", globalRaw)
	}
}

func TestDefaultProfileSettingAppliesWhenNoActive(t *testing.T) {
	home := t.TempDir()
	writeTestFile(t, filepath.Join(home, ".toolkitbox", "config.json"), `{"default_profile":"work"}`)
	writeTestFile(t, filepath.Join(home, ".toolkitbox", "canonical.json"), `{
		"servers": {"fs": {"name": "fs", "command": "fs"}, "gh": {"name": "gh", "command": "gh"}},
		"profiles": {"work": {"servers": ["fs"]}}
	}`)
	claudePath := config.FindToolByName("claude").GetMCPServersPath(home)
	writeTestFile(t, claudePath, `{"mcpServers":{"gh":{"command":"gh"}}}`)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	if _, err := sc.SyncCanonicalOptions(SyncOptions{Targets: []string{"claude"}}); err != nil {
		t.Fatal(err)
	}
	if srv := readJSONServer(t, claudePath, "mcpServers", "fs"); len(srv) == 0 {
		t.Error("default profile fs should be synced")
	}
	if srv := readJSONServer(t, claudePath, "mcpServers", "gh"); len(srv) > 0 {
		t.Error("default profile should prune gh")
	}
	if sc.LastSyncProfile() != "work" {
		t.Errorf("LastSyncProfile = %q", sc.LastSyncProfile())
	}
}

func TestProfileToolsValidation(t *testing.T) {
	home := t.TempDir()
	sc := NewWithHome(home)
	if err := sc.SaveCanonicalServer("fs", config.MCPServer{Command: "npx"}); err != nil {
		t.Fatal(err)
	}
	if err := sc.SaveCanonicalServer("gh", config.MCPServer{Command: "node"}); err != nil {
		t.Fatal(err)
	}
	if err := sc.SetProfile("work", "", []string{"fs"}); err != nil {
		t.Fatal(err)
	}
	if err := sc.SetProfileTools("work", []string{"claude", "cursor"}); err != nil {
		t.Fatal(err)
	}
	if err := sc.SetProfileTools("work", []string{"nope"}); err == nil {
		t.Error("unknown tool should fail")
	}
	if err := sc.SetProfileTools("missing", []string{"claude"}); err == nil {
		t.Error("missing profile should fail")
	}
	if err := sc.SetProfile("work", "updated", []string{"fs", "gh"}); err != nil {
		t.Fatal(err)
	}
	profiles, _, _ := sc.CanonicalProfiles()
	if len(profiles) != 1 || len(profiles[0].Tools) != 2 {
		t.Errorf("SetProfile should preserve tools: %+v", profiles)
	}
}

func TestHealthCheckedAtAndRevisionBumps(t *testing.T) {
	home := t.TempDir()
	claudePath := config.FindToolByName("claude").GetMCPServersPath(home)
	writeTestFile(t, claudePath, `{"mcpServers":{"a":{"command":"x"}}}`)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	rev := sc.Revision()
	if rev == 0 {
		t.Error("ScanAll should bump revision")
	}
	srv := sc.MCPServers()[0]
	sc.SetHealthResult(srv, "ok", "handshake", 3)
	if sc.Revision() == rev {
		t.Error("health result should bump revision")
	}
	if got := sc.HealthCheckedAt(srv); got.IsZero() {
		t.Error("HealthCheckedAt should record time")
	}
	res := sc.CachedProbe(srv)
	if res.Tools != 3 || res.Status != "ok" {
		t.Errorf("cached probe wrong: %+v", res)
	}
}
