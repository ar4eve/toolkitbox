package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

var (
	cliOnce     sync.Once
	cliBin      string
	cliBuildErr error
)

func testCLIBin(t *testing.T) string {
	t.Helper()
	cliOnce.Do(func() {
		dir, err := os.MkdirTemp("", "toolkitbox-cli-*")
		if err != nil {
			cliBuildErr = err
			return
		}
		cliBin = filepath.Join(dir, "toolkitbox")
		build := exec.Command("go", "build", "-o", cliBin, ".")
		if out, err := build.CombinedOutput(); err != nil {
			cliBuildErr = err
			cliBin = string(out)
		}
	})
	if cliBuildErr != nil {
		t.Fatalf("build test binary: %v\n%s", cliBuildErr, cliBin)
	}
	return cliBin
}

func runCLI(t *testing.T, home, cwd string, args ...string) (string, string, int) {
	t.Helper()
	bin := testCLIBin(t)
	cmd := exec.Command(bin, args...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), "HOME="+home, "NO_COLOR=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("run %v: %v", args, err)
		}
	}
	return stdout.String(), stderr.String(), code
}

func writeCLIFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCLIProjectWorkflowAndCheck(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	mcpPath := filepath.Join(repo, ".mcp.json")
	writeCLIFile(t, mcpPath, `{"mcpServers":{"old":{"command":"old-cmd"}}}`)

	out, stderr, code := runCLI(t, home, repo, "--export-canonical", "--project")
	if code != 0 {
		t.Fatalf("export project: code=%d stderr=%s", code, stderr)
	}
	if !strings.Contains(out, "canonical") {
		t.Errorf("export output = %q", out)
	}
	canonPath := filepath.Join(repo, ".toolkitbox", "canonical.json")
	raw, err := os.ReadFile(canonPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"old"`) {
		t.Fatalf("project canonical not seeded:\n%s", raw)
	}
	writeCLIFile(t, canonPath, `{"schema_version":1,"servers":{
		"old":{"name":"old","command":"old-cmd"},
		"fs":{"name":"fs","command":"npx","args":["fs-mcp"]}
	}}`)

	out, stderr, code = runCLI(t, home, repo, "--sync-canonical", "--project", "--dry-run", "--diff", "--json")
	if code != 0 {
		t.Fatalf("sync diff json: code=%d stderr=%s", code, stderr)
	}
	var payload struct {
		Scope   string              `json:"scope"`
		Counts  map[string]int      `json:"counts"`
		Changes []scannerSyncChange `json:"changes"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("bad json: %v\n%s", err, out)
	}
	if payload.Scope != "project" {
		t.Errorf("scope = %q", payload.Scope)
	}
	foundAdd := false
	for _, c := range payload.Changes {
		if c.Name == "fs" && c.Action == "add" {
			foundAdd = true
		}
	}
	if !foundAdd || payload.Counts["claude"] == 0 {
		t.Errorf("diff missing add fs: %+v", payload)
	}

	_, stderr, code = runCLI(t, home, repo, "--sync-canonical", "--project")
	if code != 0 {
		t.Fatalf("sync apply: code=%d stderr=%s", code, stderr)
	}
	projectCfg, err := os.ReadFile(mcpPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(projectCfg), `"fs"`) {
		t.Fatalf("project config not synced:\n%s", projectCfg)
	}
	out, stderr, code = runCLI(t, home, repo, "check", "--project")
	if code != 0 {
		t.Fatalf("check should pass: code=%d out=%s err=%s", code, out, stderr)
	}
	if !strings.Contains(out, "match project canonical") {
		t.Errorf("check output = %q", out)
	}
	writeCLIFile(t, mcpPath, `{"mcpServers":{"old":{"command":"old-cmd"}}}`)
	_, stderr, code = runCLI(t, home, repo, "check", "--project")
	if code != 1 {
		t.Fatalf("check should fail on drift, code=%d err=%s", code, stderr)
	}
	if !strings.Contains(stderr, "fs") || !strings.Contains(stderr, "drift") {
		t.Errorf("check drift output = %q", stderr)
	}
	_, stderr, code = runCLI(t, home, home, "check", "--project", "--project-dir", repo)
	if code != 1 {
		t.Errorf("check --project-dir should detect drift, code=%d err=%s", code, stderr)
	}
}

type scannerSyncChange struct {
	Tool   string `json:"tool"`
	Name   string `json:"name"`
	Action string `json:"action"`
}

func TestCLISyncToolsFlagAndValidateCanonical(t *testing.T) {
	home := t.TempDir()
	claudePath := filepath.Join(home, ".claude.json")
	cursorPath := filepath.Join(home, ".cursor", "mcp.json")
	writeCLIFile(t, claudePath, `{"mcpServers":{}}`)
	writeCLIFile(t, cursorPath, `{"mcpServers":{}}`)
	writeCLIFile(t, filepath.Join(home, ".toolkitbox", "canonical.json"), `{"servers":{"fs":{"name":"fs","command":"npx"}}}`)
	out, stderr, code := runCLI(t, home, home, "--sync-canonical", "--dry-run", "--tools", "claude", "--diff", "--json")
	if code != 0 {
		t.Fatalf("sync --tools: code=%d err=%s", code, stderr)
	}
	var payload struct {
		Counts map[string]int `json:"counts"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Counts["claude"] != 1 {
		t.Errorf("claude count = %v", payload.Counts)
	}
	if _, ok := payload.Counts["cursor"]; ok {
		t.Errorf("--tools claude should not target cursor: %v", payload.Counts)
	}
	if got, _ := os.ReadFile(cursorPath); strings.Contains(string(got), `"fs"`) {
		t.Errorf("cursor should be untouched: %s", got)
	}

	writeCLIFile(t, filepath.Join(home, ".toolkitbox", "canonical.json"), `{"servers":{"bad":{}},"profiles":{"p":{"servers":["missing"],"tools":["nope"]}}}`)
	_, stderr, code = runCLI(t, home, home, "canonical", "validate")
	if code != 1 || !strings.Contains(stderr, "needs a command or URL") || !strings.Contains(stderr, "unknown canonical server") {
		t.Errorf("validate bad canonical: code=%d err=%s", code, stderr)
	}
	writeCLIFile(t, filepath.Join(home, ".toolkitbox", "canonical.json"), `{"servers":{"fs":{"name":"fs","command":"npx"}}}`)
	out, stderr, code = runCLI(t, home, home, "--validate-canonical")
	if code != 0 || !strings.Contains(out, "canonical.json valid") {
		t.Errorf("validate good canonical: code=%d out=%s err=%s", code, out, stderr)
	}
}

func TestCLISyncSkillsGlobalAndProject(t *testing.T) {
	home := t.TempDir()
	writeCLIFile(t, filepath.Join(home, ".claude.json"), `{"mcpServers":{}}`)
	source := filepath.Join(home, ".toolkitbox", "skills", "alpha")
	writeCLIFile(t, filepath.Join(source, "SKILL.md"), "---\nname: alpha\ndescription: test\n---\n")

	out, stderr, code := runCLI(t, home, home, "--sync-skills", "--tools", "claude", "--dry-run", "--json")
	if code != 0 {
		t.Fatalf("dry run: code=%d err=%s", code, stderr)
	}
	var payload struct {
		Scope   string         `json:"scope"`
		Source  string         `json:"source"`
		Counts  map[string]int `json:"counts"`
		Changes []struct {
			Tool   string `json:"tool"`
			Skill  string `json:"skill"`
			Action string `json:"action"`
		} `json:"changes"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("bad json: %v\n%s", err, out)
	}
	if payload.Scope != "global" || payload.Source != "~/.toolkitbox/skills" || payload.Counts["link"] != 1 {
		t.Errorf("dry payload = %+v", payload)
	}
	link := filepath.Join(home, ".claude", "skills", "alpha")
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatalf("dry-run created link: %v", err)
	}

	out, stderr, code = runCLI(t, home, home, "--sync-skills", "--tools", "claude")
	if code != 0 {
		t.Fatalf("apply: code=%d err=%s out=%s", code, stderr, out)
	}
	if !strings.Contains(out, "applied: 1 link") {
		t.Errorf("apply output = %q", out)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("link missing: fi=%v err=%v", fi, err)
	}
	out, _, code = runCLI(t, home, home, "--sync-skills", "--tools", "claude", "--dry-run", "--json")
	if code != 0 {
		t.Fatalf("second dry run failed: %s", out)
	}
	payload.Counts = nil
	payload.Changes = nil
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Counts["ok"] != 1 || payload.Counts["link"] != 0 {
		t.Errorf("second dry counts = %v", payload.Counts)
	}
	// A canonical directory without SKILL.md is reported and exits non-zero.
	if err := os.MkdirAll(filepath.Join(home, ".toolkitbox", "skills", "broken"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, _, code = runCLI(t, home, home, "--sync-skills", "--tools", "claude", "--dry-run", "--json")
	if code != 1 {
		t.Errorf("invalid canonical should exit 1, got %d", code)
	}

	// Project scope with --project-dir.
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeCLIFile(t, filepath.Join(repo, ".toolkitbox", "skills", "proj", "SKILL.md"), "---\nname: proj\ndescription: p\n---\n")
	out, stderr, code = runCLI(t, home, home, "--sync-skills", "--project", "--tools", "claude", "--project-dir", repo)
	if code != 0 {
		t.Fatalf("project sync: code=%d err=%s out=%s", code, stderr, out)
	}
	projLink := filepath.Join(repo, ".claude", "skills", "proj")
	if fi, err := os.Lstat(projLink); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("project link missing: fi=%v err=%v", fi, err)
	}
}

func TestCLIFindToolDoctorAndSettingsWarning(t *testing.T) {
	home := t.TempDir()
	key := "claude\x00global\x00" + filepath.Join(home, ".claude.json") + "\x00gh"
	baseline := map[string]any{
		"version": 1,
		"servers": map[string]any{
			key: map[string]any{"tools": 2, "tool_names": []string{"create_issue", "search_repos"}},
		},
	}
	raw, _ := json.Marshal(baseline)
	writeCLIFile(t, filepath.Join(home, ".toolkitbox", "health-baseline.json"), string(raw))

	out, stderr, code := runCLI(t, home, home, "--find-tool", "create")
	if code != 0 {
		t.Fatalf("find-tool: code=%d err=%s", code, stderr)
	}
	if !strings.Contains(out, "claude/gh") || !strings.Contains(out, "create_issue") {
		t.Errorf("find-tool output = %q", out)
	}
	out, stderr, code = runCLI(t, home, home, "--find-tool", "search", "--json")
	if code != 0 {
		t.Fatalf("find-tool json: code=%d err=%s", code, stderr)
	}
	var found []struct {
		Tool  string   `json:"tool"`
		Name  string   `json:"name"`
		Tools []string `json:"tools"`
	}
	if err := json.Unmarshal([]byte(out), &found); err != nil {
		t.Fatalf("find-tool json bad: %v\n%s", err, out)
	}
	if len(found) != 1 || found[0].Tool != "claude" || found[0].Name != "gh" || len(found[0].Tools) != 1 {
		t.Errorf("find-tool parsed = %+v", found)
	}

	out, _, code = runCLI(t, home, home, "doctor")
	if code != 0 {
		t.Fatalf("doctor code=%d", code)
	}
	for _, want := range []string{"settings source", "probe_workers", "canonical scope", "health baseline:  1 server"} {
		if !strings.Contains(out, want) {
			t.Errorf("doctor missing %q:\n%s", want, out)
		}
	}

	writeCLIFile(t, filepath.Join(home, ".toolkitbox", "config.json"), "{bad")
	_, stderr, code = runCLI(t, home, home, "--find-tool", "x")
	if code != 0 || !strings.Contains(stderr, "settings warning") {
		t.Errorf("invalid settings warning: code=%d err=%s", code, stderr)
	}
	out, _, _ = runCLI(t, home, home, "--doctor")
	if !strings.Contains(out, "config.json invalid") {
		t.Errorf("doctor should report invalid settings:\n%s", out)
	}
}

func TestCLIDoctorToolHistoryRestoreAndStack(t *testing.T) {
	home := t.TempDir()
	writeCLIFile(t, filepath.Join(home, ".cursor", "mcp.json"), `{"mcpServers":{"broken":{"command":"definitely-not-a-real-mcp-bin-xyz","env":{"TOKEN":"${UNSET_MCP_TOKEN_XYZ}"}}}}`)
	out, _, code := runCLI(t, home, home, "doctor", "--tool", "cursor", "--json")
	if code != 1 {
		t.Fatalf("doctor --tool should fail on missing command, code=%d out=%s", code, out)
	}
	for _, want := range []string{"command not found", "UNSET_MCP_TOKEN_XYZ", "definitely-not-a-real-mcp-bin-xyz"} {
		if !strings.Contains(out, want) {
			t.Errorf("doctor output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "sk-") || strings.Contains(out, "Bearer") {
		t.Errorf("doctor output leaked secrets:\n%s", out)
	}

	// History/restore for a canonical sync.
	writeCLIFile(t, filepath.Join(home, ".claude.json"), `{"mcpServers":{}}`)
	writeCLIFile(t, filepath.Join(home, ".toolkitbox", "canonical.json"), `{"servers":{"fs":{"name":"fs","command":"npx"}}}`)
	_, stderr, code := runCLI(t, home, home, "--sync-canonical", "--tools", "claude")
	if code != 0 {
		t.Fatalf("sync: code=%d err=%s", code, stderr)
	}
	out, _, code = runCLI(t, home, home, "history", "--json")
	if code != 0 || !strings.Contains(out, "Sync canonical") {
		t.Fatalf("history json: code=%d out=%s", code, out)
	}
	var entries []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(out), &entries); err != nil || len(entries) != 1 {
		t.Fatalf("history parse: %v entries=%+v", err, entries)
	}
	out, stderr, code = runCLI(t, home, home, "restore", entries[0].ID)
	if code != 0 || !strings.Contains(out, "Restored") {
		t.Fatalf("restore: code=%d out=%s err=%s", code, out, stderr)
	}
	cfg, _ := os.ReadFile(filepath.Join(home, ".claude.json"))
	if strings.Contains(string(cfg), `"fs"`) {
		t.Errorf("restore did not revert claude config: %s", cfg)
	}

	// Stack apply preview: profile with skill.
	writeCLIFile(t, filepath.Join(home, ".toolkitbox", "skills", "alpha", "SKILL.md"), "---\nname: alpha\ndescription: a\n---\n")
	writeCLIFile(t, filepath.Join(home, ".toolkitbox", "canonical.json"), `{"servers":{"fs":{"name":"fs","command":"npx"}},"profiles":{"work":{"servers":["fs"],"tools":["claude"],"skills":["alpha"]}}}`)
	out, stderr, code = runCLI(t, home, home, "--stack-apply", "work", "--dry-run", "--json")
	if code != 0 || !strings.Contains(out, `"profile": "work"`) || !strings.Contains(out, `"alpha"`) {
		t.Fatalf("stack dry: code=%d out=%s err=%s", code, out, stderr)
	}
	if _, err := os.Lstat(filepath.Join(home, ".claude", "skills", "alpha")); !os.IsNotExist(err) {
		t.Errorf("stack dry-run created link: %v", err)
	}

	// Skills outdated after editing canonical content.
	_, stderr, code = runCLI(t, home, home, "--sync-skills", "--tools", "claude")
	if code != 0 {
		t.Fatalf("sync skills: code=%d err=%s", code, stderr)
	}
	writeCLIFile(t, filepath.Join(home, ".toolkitbox", "skills", "alpha", "SKILL.md"), "---\nname: alpha\ndescription: edited\n---\n")
	out, _, code = runCLI(t, home, home, "skills", "outdated", "--json")
	if code != 0 || !strings.Contains(out, `"state": "changed"`) {
		t.Errorf("skills outdated: code=%d out=%s", code, out)
	}
}
