package scanner

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPersistentHistoryAndRestoreConfigWrite(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".claude.json")
	writeTestFile(t, path, `{"mcpServers":{"gh":{"command":"npx"}}}`)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	srv := sc.MCPServers()[0]
	if err := sc.ApplyMCPToggle(srv.Tool, srv.Name, false); err != nil {
		t.Fatalf("toggle: %v", err)
	}
	entries, err := LoadHistory(home)
	if err != nil || len(entries) != 1 {
		t.Fatalf("history entries=%d err=%v", len(entries), err)
	}
	if entries[0].ID == "" || entries[0].Desc == "" || len(entries[0].Files) != 1 {
		t.Fatalf("history entry incomplete: %+v", entries[0])
	}
	if _, err := sc.RestoreHistoryEntry(entries[0].ID, false); err != nil {
		t.Fatalf("restore: %v", err)
	}
	out, _ := os.ReadFile(path)
	if !strings.Contains(string(out), `"gh"`) {
		t.Errorf("restore did not bring back config: %s", out)
	}
	// Change the file after restore, then a second restore of the same entry
	// must refuse without force because after-hash no longer matches.
	_ = os.WriteFile(path, []byte(`{"mcpServers":{}}`), 0o644)
	if _, err := sc.RestoreHistoryEntry(entries[0].ID, false); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Errorf("expected changed-file guard, got %v", err)
	}
	if _, err := sc.RestoreHistoryEntry(entries[0].ID, true); err != nil {
		t.Errorf("force restore failed: %v", err)
	}
}

func TestPersistentHistoryAndRestoreSkillSnapshot(t *testing.T) {
	home, source := setupSkillSyncHome(t)
	sc := NewWithHome(home)
	if _, err := sc.SyncCanonicalSkills(SyncSkillsOptions{Tools: []string{"claude", "cursor"}}); err != nil {
		t.Fatal(err)
	}
	entries, _ := LoadHistory(home)
	if len(entries) != 1 || entries[0].SnapshotDir == "" {
		t.Fatalf("skill history missing snapshot: %+v", entries)
	}
	// Restoring an apply entry returns to the pre-apply state (links absent).
	link := filepath.Join(home, ".claude", "skills", "alpha")
	if _, err := os.Lstat(link); err != nil {
		t.Fatalf("link missing after sync: %v", err)
	}
	if _, err := sc.RestoreHistoryEntry(entries[0].ID, true); err != nil {
		t.Fatalf("restore snapshot: %v", err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Errorf("restore should roll back to pre-sync state without link: %v", err)
	}
	_ = source
}

func TestSkillsLockOutdatedAfterContentChange(t *testing.T) {
	home, source := setupSkillSyncHome(t)
	sc := NewWithHome(home)
	if _, err := sc.SyncCanonicalSkills(SyncSkillsOptions{Tools: []string{"claude"}}); err != nil {
		t.Fatal(err)
	}
	items, err := sc.SkillsOutdated()
	if err != nil || len(items) != 0 {
		t.Fatalf("fresh sync outdated=%+v err=%v", items, err)
	}
	writeTestFile(t, filepath.Join(source, "SKILL.md"), "---\nname: alpha\ndescription: changed\n---\n")
	items, err = sc.SkillsOutdated()
	if err != nil || len(items) != 1 || items[0].State != "changed" || items[0].Name != "alpha" {
		t.Fatalf("changed outdated=%+v err=%v", items, err)
	}
	// Re-sync with links already ok must refresh the lock.
	if _, err := sc.SyncCanonicalSkills(SyncSkillsOptions{Tools: []string{"claude"}}); err != nil {
		t.Fatal(err)
	}
	items, _ = sc.SkillsOutdated()
	if len(items) != 0 {
		t.Errorf("lock not refreshed on no-op link sync: %+v", items)
	}
}

func TestRegistrySearchAndConversion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.RawQuery, "search=github") && r.URL.Query().Get("search") != "" {
			http.Error(w, "bad query", 400)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"servers": []any{
			map[string]any{"server": map[string]any{
				"name": "io.github.acme/github", "title": "GitHub", "version": "1.2.3",
				"packages": []any{map[string]any{
					"registryType": "npm", "identifier": "@acme/mcp-github", "version": "1.2.3",
					"environmentVariables": []any{map[string]any{"name": "GITHUB_TOKEN", "isRequired": true, "isSecret": true}},
				}},
			}},
		}})
	}))
	defer srv.Close()
	old := RegistryBaseURL
	RegistryBaseURL = srv.URL
	defer func() { RegistryBaseURL = old }()

	list, err := SearchRegistry("github", 5)
	if err != nil || len(list) != 1 {
		t.Fatalf("search: %+v err=%v", list, err)
	}
	s, err := RegistryToMCPServer(list[0])
	if err != nil {
		t.Fatal(err)
	}
	if s.Name != "github" || s.Command != "npx" || len(s.Args) != 2 || s.Args[1] != "@acme/mcp-github@1.2.3" {
		t.Errorf("converted = %+v", s)
	}
	if s.Env["GITHUB_TOKEN"] != "${GITHUB_TOKEN}" {
		t.Errorf("env = %+v", s.Env)
	}
	if _, err := SearchRegistry("ab", 5); err == nil {
		t.Error("short search should error")
	}
}

func TestApplyStackMCPAndSkills(t *testing.T) {
	home, skillSource := setupSkillSyncHome(t)
	// MCP server and canonical skill in profile.
	writeTestFile(t, filepath.Join(home, ".toolkitbox", "canonical.json"), `{
		"servers":{"alpha":{"name":"alpha","command":"npx"}},
		"profiles":{"work":{"servers":["alpha"],"tools":["claude"]}},
		"active_profile":""
	}`)
	writeTestFile(t, filepath.Join(home, ".claude.json"), `{"mcpServers":{}}`)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	if err := sc.SetProfileExtras("work", []string{"alpha"}, nil); err != nil {
		t.Fatal(err)
	}
	res, err := sc.ApplyStack("work", true)
	if err != nil {
		t.Fatal(err)
	}
	if res.MCP["claude"] != 1 {
		t.Errorf("dry stack MCP counts = %v", res.MCP)
	}
	if len(res.Skills) == 0 {
		t.Errorf("dry stack skills empty: %+v", res)
	}
	if _, err := os.Lstat(filepath.Join(home, ".claude", "skills", "alpha")); !os.IsNotExist(err) {
		t.Errorf("dry stack wrote link: %v", err)
	}
	res, err = sc.ApplyStack("work", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.MCP["claude"] != 1 {
		t.Errorf("apply stack MCP counts = %v", res.MCP)
	}
	cfg, _ := os.ReadFile(filepath.Join(home, ".claude.json"))
	if !strings.Contains(string(cfg), `"alpha"`) {
		t.Errorf("stack did not sync MCP: %s", cfg)
	}
	link := filepath.Join(home, ".claude", "skills", "alpha")
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("stack did not link skill: fi=%v err=%v target=%s", fi, err, skillSource)
	}
}
