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
