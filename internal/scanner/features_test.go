package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func TestUndoRedoConfigWriteAndLog(t *testing.T) {
	home := t.TempDir()
	claude := config.FindToolByName("claude")
	path := claude.GetMCPServersPath(home)
	writeTestFile(t, path, `{"mcpServers":{"a":{"command":"x"}}}`)

	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	srv := sc.MCPServers()[0]
	if err := sc.ApplyServerToggle(srv, false); err != nil {
		t.Fatal(err)
	}
	if out := readTestFile(t, path); !strings.Contains(out, `"disabledMcpServers"`) {
		t.Fatalf("toggle did not write disabled list:\n%s", out)
	}
	if sc.RedoLen() != 0 {
		t.Error("fresh apply should leave nothing to redo")
	}

	if _, err := sc.UndoLast(); err != nil {
		t.Fatal(err)
	}
	if out := readTestFile(t, path); strings.Contains(out, `"disabledMcpServers": [\n    "a"`) {
		t.Fatalf("undo did not restore original:\n%s", out)
	}
	if sc.RedoLen() != 1 {
		t.Fatalf("undo should arm redo, len=%d", sc.RedoLen())
	}
	if desc, ok := sc.RedoTopDesc(); !ok || !strings.Contains(desc, "Disable a") {
		t.Errorf("redo desc = %q ok=%v", desc, ok)
	}

	if _, err := sc.RedoLast(); err != nil {
		t.Fatal(err)
	}
	if out := readTestFile(t, path); !strings.Contains(out, `"a"`) || !strings.Contains(out, `disabledMcpServers`) {
		t.Fatalf("redo did not re-apply disable:\n%s", out)
	}
	if sc.HistoryLen() != 1 || sc.RedoLen() != 0 {
		t.Errorf("redo should push back to undo stack: hist=%d redo=%d", sc.HistoryLen(), sc.RedoLen())
	}

	// Undo again, then a new action clears redo.
	if _, err := sc.UndoLast(); err != nil {
		t.Fatal(err)
	}
	if err := sc.ApplyServerToggle(srv, false); err != nil {
		t.Fatal(err)
	}
	if sc.RedoLen() != 0 {
		t.Error("new action must clear redo stack")
	}
	log := sc.ActionLog()
	if len(log) < 4 {
		t.Fatalf("action log too short: %+v", log)
	}
	wantActions := []string{"apply", "undo", "redo", "undo", "apply"}
	for i, want := range wantActions {
		if i >= len(log) || log[i].Action != want {
			t.Errorf("log[%d] = %+v, want action %q", i, log, want)
		}
	}
}

func TestUndoRedoSkillRename(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".claude", "skills", "demo", "SKILL.md")
	writeTestFile(t, path, "---\nname: demo\n---\n# demo\n")
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	sk := sc.Skills()[0]
	if err := sc.ApplySkillToggle(sk, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".disabled"); err != nil {
		t.Fatalf("expected disabled skill file: %v", err)
	}
	if _, err := sc.UndoLast(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("undo should restore SKILL.md: %v", err)
	}
	if _, err := sc.RedoLast(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".disabled"); err != nil {
		t.Fatalf("redo should rename back to .disabled: %v", err)
	}
}

func TestProfilesSyncPrunesExcludedServers(t *testing.T) {
	home := t.TempDir()
	claude := config.FindToolByName("claude")
	path := claude.GetMCPServersPath(home)
	writeTestFile(t, path, `{"mcpServers":{"a":{"command":"x"},"b":{"command":"y"},"custom":{"command":"keep"}}}`)
	writeCanonical(t, home, map[string]config.MCPServer{
		"a": {Name: "a", Command: "x"},
		"b": {Name: "b", Command: "y"},
	})
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	if err := sc.SetProfile("work", "day job", []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if err := sc.SetProfile("bad", "", []string{"missing"}); err == nil {
		t.Error("profile referencing unknown server should fail")
	}
	if err := sc.SetProfile("all", "", []string{"a"}); err == nil {
		t.Error("reserved name all should fail")
	}
	profiles, active, err := sc.CanonicalProfiles()
	if err != nil || len(profiles) != 1 || active != "" {
		t.Fatalf("profiles = %+v active=%q err=%v", profiles, active, err)
	}
	if err := sc.UseProfile("work"); err != nil {
		t.Fatal(err)
	}
	dry, err := sc.SyncCanonicalOptions(SyncOptions{Targets: []string{"claude"}, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if dry["claude"] == 0 {
		t.Fatal("dry-run should count removal of b under work profile")
	}
	res, err := sc.SyncCanonicalOptions(SyncOptions{Targets: []string{"claude"}})
	if err != nil {
		t.Fatal(err)
	}
	if res["claude"] == 0 || sc.LastSyncProfile() != "work" {
		t.Errorf("sync result=%v profile=%q", res, sc.LastSyncProfile())
	}
	out := readTestFile(t, path)
	if strings.Contains(out, `"b"`) {
		t.Errorf("profile sync should remove canonical server b:\n%s", out)
	}
	if !strings.Contains(out, `"a"`) || !strings.Contains(out, `"custom"`) {
		t.Errorf("profile sync should keep a and non-canonical custom:\n%s", out)
	}

	// Undo restores the pruned server.
	if _, err := sc.UndoLast(); err != nil {
		t.Fatal(err)
	}
	if out := readTestFile(t, path); !strings.Contains(out, `"b"`) {
		t.Errorf("undo after profile sync should restore b:\n%s", out)
	}

	// Switching to all brings b back.
	if err := sc.UseProfile("all"); err != nil {
		t.Fatal(err)
	}
	if _, err := sc.SyncCanonicalOptions(SyncOptions{Targets: []string{"claude"}}); err != nil {
		t.Fatal(err)
	}
	if out := readTestFile(t, path); !strings.Contains(out, `"b"`) {
		t.Errorf("all-profile sync should restore b:\n%s", out)
	}
	if err := sc.DeleteProfile("work"); err != nil {
		t.Fatal(err)
	}
	if err := sc.DeleteProfile("work"); err == nil {
		t.Error("deleting missing profile should fail")
	}
}

func TestToolFilterParseStoreAndSync(t *testing.T) {
	home := t.TempDir()
	gemini := config.FindToolByName("gemini")
	gpath := gemini.GetMCPServersPath(home)
	writeTestFile(t, gpath, `{"mcpServers":{"srv":{"command":"x","includeTools":["read","search"],"excludeTools":["danger"]}}}`)
	copilot := config.FindToolByName("copilot")
	cpath := copilot.GetMCPServersPath(home)
	writeTestFile(t, cpath, `{"mcpServers":{"srv":{"command":"x","tools":["a","b"]},"all":{"command":"y","tools":["*"]}}}`)

	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	var gemSrv, copSrv, copAll *config.MCPServer
	for i := range sc.MCPServers() {
		s := sc.MCPServers()[i]
		if s.Name == "srv" && s.Tool == "gemini" {
			gemSrv = &s
		}
		if s.Name == "srv" && s.Tool == "copilot" {
			copSrv = &s
		}
		if s.Name == "all" && s.Tool == "copilot" {
			copAll = &s
		}
	}
	if gemSrv == nil || len(gemSrv.Tools) != 2 || len(gemSrv.ExcludeTools) != 1 {
		t.Fatalf("gemini tool filter parse failed: %+v", gemSrv)
	}
	if copSrv == nil || len(copSrv.Tools) != 2 || !copSrv.Enabled {
		t.Fatalf("copilot allow-list parse failed: %+v", copSrv)
	}
	if copAll == nil || len(copAll.Tools) != 0 || !copAll.Enabled {
		t.Fatalf("copilot wildcard should mean all tools: %+v", copAll)
	}

	if err := sc.SetServerToolFilter("srv", []string{"read", "write"}, []string{"read"}); err == nil {
		t.Error("overlapping allow/deny should fail")
	}
	if err := sc.SetServerToolFilter("srv", []string{"read", "write"}, []string{"danger"}); err != nil {
		t.Fatal(err)
	}
	cf, err := LoadCanonical(home)
	if err != nil {
		t.Fatal(err)
	}
	srv, ok := cf.Servers["srv"]
	if !ok || len(srv.Tools) != 2 || len(srv.ExcludeTools) != 1 {
		t.Fatalf("canonical filter not saved: %+v", cf.Servers)
	}

	if _, err := sc.SyncCanonical([]string{"gemini", "copilot"}, false); err != nil {
		t.Fatal(err)
	}
	g := readTestFile(t, gpath)
	if !strings.Contains(g, `"includeTools"`) || !strings.Contains(g, `"write"`) || !strings.Contains(g, `"excludeTools"`) {
		t.Errorf("gemini sync missing filters:\n%s", g)
	}
	c := readTestFile(t, cpath)
	if !strings.Contains(c, `"read"`) || !strings.Contains(c, `"write"`) || strings.Contains(c, `"tools": [\n      "a"`) {
		t.Errorf("copilot sync should write allow-list tools:\n%s", c)
	}
	// Second dry-run must report zero for both tools (unsupported filters
	// are ignored, not treated as endless drift).
	dry, err := sc.SyncCanonical([]string{"gemini", "copilot"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if dry["gemini"] != 0 || dry["copilot"] != 0 {
		t.Errorf("post-sync dry run should be 0: %v", dry)
	}
}

func TestCachedProbeAndConcurrentOrder(t *testing.T) {
	home := t.TempDir()
	claude := config.FindToolByName("claude")
	writeTestFile(t, claude.GetMCPServersPath(home), `{"mcpServers":{"srv":{"command":"x"}}}`)
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	srv := sc.MCPServers()[0]
	if got := sc.CachedProbe(srv); got.Status != "" {
		t.Errorf("unprobed server should be empty: %+v", got)
	}
	sc.SetHealthResult(srv, "ok", "4 tools · fake", 4)
	got := sc.CachedProbe(srv)
	if got.Status != "ok" || got.Tools != 4 {
		t.Errorf("cached probe = %+v", got)
	}

	sh := writeFakeMCPServer(t)
	results := ProbeServersConcurrent([]config.MCPServer{
		{Name: "good", Command: "sh", Args: []string{sh}},
		{Name: "bad", Command: "sh", Args: []string{"-c", "echo not-json"}},
	}, 2)
	if len(results) != 2 || results[0].Status != "ok" || results[0].Tools != 4 || results[1].Status != "fail" {
		t.Errorf("concurrent results = %+v", results)
	}
}
