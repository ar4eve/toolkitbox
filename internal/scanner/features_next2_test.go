package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func TestSyncBatchIsOneUndoableStep(t *testing.T) {
	home := t.TempDir()
	claudePath := config.FindToolByName("claude").GetMCPServersPath(home)
	cursorPath := config.FindToolByName("cursor").GetMCPServersPath(home)
	writeTestFile(t, claudePath, `{"mcpServers":{"old":{"command":"claude-old"}}}`)
	writeTestFile(t, cursorPath, `{"mcpServers":{"old":{"command":"cursor-old"}}}`)
	writeCanonicalRaw(t, home, `{"schema_version":1,"servers":{"fs":{"name":"fs","command":"npx","args":["fs-mcp"]}}}`)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	res, err := sc.SyncCanonicalOptions(SyncOptions{Targets: []string{"claude", "cursor"}})
	if err != nil {
		t.Fatal(err)
	}
	if res["claude"] != 1 || res["cursor"] != 1 {
		t.Fatalf("sync result = %v", res)
	}
	if sc.HistoryLen() != 1 {
		t.Fatalf("multi-tool sync should record one undo entry, got %d", sc.HistoryLen())
	}
	if desc, ok := sc.HistoryTopDesc(); !ok || !strings.Contains(desc, "2 tools") {
		t.Errorf("batch desc = %q ok=%v", desc, ok)
	}
	if out := readTestFile(t, claudePath); !strings.Contains(out, `"fs"`) {
		t.Fatalf("claude not synced:\n%s", out)
	}
	if out := readTestFile(t, cursorPath); !strings.Contains(out, `"fs"`) {
		t.Fatalf("cursor not synced:\n%s", out)
	}
	if _, err := sc.UndoLast(); err != nil {
		t.Fatal(err)
	}
	if out := readTestFile(t, claudePath); strings.Contains(out, `"fs"`) {
		t.Errorf("undo should revert claude:\n%s", out)
	}
	if out := readTestFile(t, cursorPath); strings.Contains(out, `"fs"`) {
		t.Errorf("undo should revert cursor:\n%s", out)
	}
	if _, err := sc.RedoLast(); err != nil {
		t.Fatal(err)
	}
	if out := readTestFile(t, claudePath); !strings.Contains(out, `"fs"`) {
		t.Errorf("redo should reapply claude:\n%s", out)
	}
	if out := readTestFile(t, cursorPath); !strings.Contains(out, `"fs"`) {
		t.Errorf("redo should reapply cursor:\n%s", out)
	}
}

func TestSyncPreflightSkipsCommentedBeforeWriting(t *testing.T) {
	home := t.TempDir()
	claudePath := config.FindToolByName("claude").GetMCPServersPath(home)
	cursorPath := config.FindToolByName("cursor").GetMCPServersPath(home)
	writeTestFile(t, claudePath, `{"mcpServers":{}}`)
	writeTestFile(t, cursorPath, "// keep comment\n{\"mcpServers\":{}}\n")
	writeCanonicalRaw(t, home, `{"servers":{"fs":{"name":"fs","command":"npx"}}}`)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	res, err := sc.SyncCanonicalOptions(SyncOptions{Targets: []string{"claude", "cursor"}})
	if err != nil {
		t.Fatal(err)
	}
	if res["claude"] != 1 || res["cursor"] != 0 {
		t.Fatalf("result = %v", res)
	}
	if got := sc.LastSyncSkipped()["cursor"]; !strings.Contains(got, "comments") {
		t.Errorf("cursor skip reason = %q", got)
	}
	if out := readTestFile(t, claudePath); !strings.Contains(out, `"fs"`) {
		t.Errorf("valid target should still sync:\n%s", out)
	}
	if out := readTestFile(t, cursorPath); !strings.Contains(out, "// keep comment") || strings.Contains(out, `"fs"`) {
		t.Errorf("commented target must stay untouched:\n%s", out)
	}
}

func writeCanonicalRaw(t *testing.T, home, content string) {
	t.Helper()
	writeTestFile(t, canonicalPath(home), content)
}

func TestSkillSnapshotUndoRedoAndAbort(t *testing.T) {
	home := t.TempDir()
	claudeDir := filepath.Join(home, ".claude", "skills")
	keepDir := filepath.Join(claudeDir, "keep")
	newDir := filepath.Join(claudeDir, "new")
	writeTestFile(t, filepath.Join(keepDir, "SKILL.md"), "---\nname: keep\n---\n# keep v1\n")
	sc := NewWithHome(home)
	snapDir, err := sc.BeginSkillSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(keepDir); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(newDir, "SKILL.md"), "---\nname: new\n---\n# new v2\n")
	sc.CommitSkillSnapshot(snapDir, "Install skill new")
	if sc.HistoryLen() != 1 {
		t.Fatalf("skill snapshot should be one history entry, got %d", sc.HistoryLen())
	}
	if _, err := sc.UndoLast(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(keepDir, "SKILL.md")); err != nil {
		t.Errorf("undo should restore removed skill: %v", err)
	}
	if _, err := os.Stat(filepath.Join(newDir, "SKILL.md")); err == nil {
		t.Error("undo should remove added skill")
	}
	if _, err := sc.RedoLast(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(keepDir, "SKILL.md")); err == nil {
		t.Error("redo should remove keep again")
	}
	if out := readTestFile(t, filepath.Join(newDir, "SKILL.md")); !strings.Contains(out, "v2") {
		t.Errorf("redo should restore new skill:\n%s", out)
	}
	if _, err := sc.UndoLast(); err != nil {
		t.Fatal(err)
	}

	// Abort rolls back without history.
	abortSnap, err := sc.BeginSkillSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	_ = os.RemoveAll(keepDir)
	if err := sc.AbortSkillSnapshot(abortSnap); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(keepDir, "SKILL.md")); err != nil {
		t.Errorf("abort should restore snapshot: %v", err)
	}
}

func TestProbeToolNamesAndKnownLookup(t *testing.T) {
	home := t.TempDir()
	writeTestFile(t, config.FindToolByName("claude").GetMCPServersPath(home), `{"mcpServers":{"gh":{"command":"npx"}}}`)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	srv := sc.MCPServers()[0]
	sc.SetHealthResultNames(srv, "ok", "2 tools", 2, []string{"search_repos", "create_issue"})
	got := sc.CachedToolNames(srv)
	if len(got) != 2 || got[0] != "create_issue" || got[1] != "search_repos" {
		t.Errorf("cached tool names = %v", got)
	}
	if known := sc.KnownToolNames("gh"); len(known) != 2 {
		t.Errorf("known tool names = %v", known)
	}
	if known := sc.KnownToolNames("other"); len(known) != 0 {
		t.Errorf("unknown server names = %v", known)
	}
	if probe := sc.CachedProbe(srv); len(probe.ToolNames) != 2 || probe.Tools != 2 {
		t.Errorf("cached probe names = %+v", probe)
	}
}

func TestReplaceClientSecretJSONAndUndo(t *testing.T) {
	home := t.TempDir()
	claudePath := config.FindToolByName("claude").GetMCPServersPath(home)
	writeTestFile(t, claudePath, `{
  "mcpServers": {
    "gh": {
      "command": "npx",
      "env": {"GITHUB_TOKEN": "token-value-abc"},
      "headers": {"Authorization": "Bearer header-value-xyz"}
    }
  }
}`)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	srv := sc.MCPServers()[0]
	if err := sc.ReplaceClientSecret(srv, "env", "GITHUB_TOKEN", "GITHUB_TOKEN"); err != nil {
		t.Fatal(err)
	}
	out := readTestFile(t, claudePath)
	if strings.Contains(out, "token-value-abc") || !strings.Contains(out, `"GITHUB_TOKEN": "${GITHUB_TOKEN}"`) {
		t.Fatalf("env literal not replaced safely:\n%s", out)
	}
	if sc.MCPServers()[0].Env["GITHUB_TOKEN"] != "${GITHUB_TOKEN}" {
		t.Errorf("snapshot not updated: %+v", sc.MCPServers()[0].Env)
	}
	if err := sc.ReplaceClientSecret(srv, "headers", "Authorization", "GITHUB_TOKEN"); err != nil {
		t.Fatal(err)
	}
	out = readTestFile(t, claudePath)
	if strings.Contains(out, "header-value-xyz") || !strings.Contains(out, "Bearer ${GITHUB_TOKEN}") {
		t.Fatalf("header literal not replaced safely:\n%s", out)
	}
	if _, err := sc.UndoLast(); err != nil {
		t.Fatal(err)
	}
	out = readTestFile(t, claudePath)
	if !strings.Contains(out, "header-value-xyz") {
		t.Errorf("undo should restore header literal:\n%s", out)
	}
	if !strings.Contains(out, `"${GITHUB_TOKEN}"`) {
		t.Errorf("undo should keep earlier env replacement:\n%s", out)
	}
	if err := sc.ReplaceClientSecret(srv, "env", "MISSING", "X"); err == nil {
		t.Error("missing env key should fail")
	}
}

func TestReplaceClientSecretCodexHeader(t *testing.T) {
	home := t.TempDir()
	path := config.FindToolByName("codex").GetMCPServersPath(home)
	writeTestFile(t, path, "[mcp_servers.gh]\ncommand = \"npx\"\n[mcp_servers.gh.http_headers]\nAuthorization = \"Bearer header-value-xyz\"\n")
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	var srv config.MCPServer
	for _, s := range sc.MCPServers() {
		if s.Tool == "codex" && s.Name == "gh" {
			srv = s
		}
	}
	if srv.Name == "" {
		t.Fatal("codex server not scanned")
	}
	if err := sc.ReplaceClientSecret(srv, "headers", "Authorization", "GITHUB_TOKEN"); err != nil {
		t.Fatal(err)
	}
	out := readTestFile(t, path)
	if strings.Contains(out, "header-value-xyz") {
		t.Fatalf("codex literal still present:\n%s", out)
	}
	if !strings.Contains(out, "bearer_token_env_var") || !strings.Contains(out, "GITHUB_TOKEN") {
		t.Errorf("codex env header ref missing:\n%s", out)
	}
}

func TestValidateUpdateProfileAndDiff(t *testing.T) {
	home := t.TempDir()
	writeCanonicalRaw(t, home, `{
	  "servers": {
	    "bad": {},
	    "fs": {"name":"fs","command":"npx","args":["fs"],"tools":["read"],"exclude_tools":["read"]}
	  },
	  "profiles": {"work": {"servers": ["fs", "missing"], "tools": ["claude"]}},
	  "active_profile": "work"
	}`)
	sc := NewWithHome(home)
	issues, err := sc.ValidateCanonical()
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(issues, "\n")
	for _, want := range []string{"needs a command or URL", "both allow and deny", "unknown canonical server"} {
		if !strings.Contains(joined, want) {
			t.Errorf("validation missing %q:\n%s", want, joined)
		}
	}
	if err := sc.UpdateProfile("work", "day", "day job", []string{"fs"}, []string{"claude", "cursor"}); err != nil {
		t.Fatal(err)
	}
	profiles, active, err := sc.CanonicalProfiles()
	if err != nil || len(profiles) != 1 || profiles[0].Name != "day" || active != "day" {
		t.Fatalf("renamed profile wrong: %+v active=%q err=%v", profiles, active, err)
	}
	if len(profiles[0].Tools) != 2 || profiles[0].Description != "day job" {
		t.Errorf("profile edit fields wrong: %+v", profiles[0])
	}
	if err := sc.UpdateProfile("day", "day", "x", []string{"fs"}, []string{"nope"}); err == nil {
		t.Error("unknown tool should fail profile edit")
	}

	a := config.MCPServer{Command: "npx", Args: []string{"a"}, Env: map[string]string{"TOKEN": "x", "KEEP": "1"},
		Tools: []string{"read"}, Headers: map[string]string{"Authorization": "Bearer a"}}
	b := config.MCPServer{Command: "node", Args: []string{"b"}, Env: map[string]string{"TOKEN": "y", "EXTRA": "2"},
		ExcludeTools: []string{"write"}, Headers: map[string]string{"Authorization": "Bearer b"}}
	diffs := strings.Join(DiffServerFields(a, b), "; ")
	for _, want := range []string{"command:", "args differ", "env: TOKEN differs", "env: extra KEEP key", "headers: Authorization differs", "allow tools differ", "deny tools differ"} {
		if !strings.Contains(diffs, want) {
			t.Errorf("diff missing %q: %s", want, diffs)
		}
	}
	if strings.Contains(diffs, "Bearer a") || strings.Contains(diffs, "Bearer b") {
		t.Errorf("diff leaked header value: %s", diffs)
	}
}

func TestInitProjectCanonicalAndProjectRelPaths(t *testing.T) {
	home := t.TempDir()
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, ".mcp.json"), `{"mcpServers":{"proj":{"command":"npx","args":["proj"]}}}`)
	sc := NewWithHome(home)
	sc.SetProjectRoot(root)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	path, count, err := sc.InitProjectCanonical()
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("project canonical should seed 1 project server, got %d", count)
	}
	if !strings.HasSuffix(filepath.ToSlash(path), ".toolkitbox/canonical.json") {
		t.Errorf("unexpected project canonical path %s", path)
	}
	out := readTestFile(t, path)
	if !strings.Contains(out, `"proj"`) || !strings.Contains(out, `"schema_version": 1`) {
		t.Errorf("project canonical content wrong:\n%s", out)
	}
	if _, _, err := sc.InitProjectCanonical(); err == nil {
		t.Error("second project init should fail")
	}
	for tool, rels := range config.ProjectRelPaths {
		for _, rel := range rels {
			if filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") || strings.Contains(rel, "\\") {
				t.Errorf("%s rel path not portable: %q", tool, rel)
			}
			joined := filepath.Join(root, filepath.FromSlash(rel))
			if !strings.HasPrefix(joined, root) {
				t.Errorf("%s path escapes root: %s", tool, joined)
			}
		}
	}
}

func TestBackupRetentionReadsSettingsPerHome(t *testing.T) {
	home := t.TempDir()
	writeTestFile(t, filepath.Join(home, ".toolkitbox", "config.json"), `{"backup_retention":2}`)
	target := filepath.Join(home, "cfg.json")
	writeTestFile(t, target, `{"a":1}`)
	for i := 0; i < 4; i++ {
		if _, err := backupFile(home, target); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(config.BackupsDir(home))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Errorf("backup_retention=2 should keep 2 backups, got %d", len(entries))
	}
}
