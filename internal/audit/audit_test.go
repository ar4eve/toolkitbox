package audit

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ar4eve/toolkitbox/internal/baseline"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func emptySnapshot() scanner.Snapshot {
	return scanner.Snapshot{
		Tools:      []config.Tool{},
		MCPServers: []config.MCPServer{},
		Skills:     []config.Skill{},
		Agents:     []config.Agent{},
		Errors:     []scanner.ScanError{},
	}
}

func TestBuildEmptySnapshotIsClean(t *testing.T) {
	r := Build(emptySnapshot(), Options{})

	if len(r.Findings) != 0 {
		t.Fatalf("expected no findings, got %+v", r.Findings)
	}
	if r.SchemaVersion != 1 {
		t.Errorf("schema version = %d, want 1", r.SchemaVersion)
	}
	if r.GeneratedAt.IsZero() {
		t.Error("generated_at should be set")
	}
	if r.ExitCode(false) != 0 || r.ExitCode(true) != 0 {
		t.Error("clean report should exit 0 in both modes")
	}
}

func TestBuildReportsScanErrorsAndDrift(t *testing.T) {
	snap := emptySnapshot()
	snap.Errors = append(snap.Errors, scanner.ScanError{
		Tool: "cursor", Path: "/home/u/.cursor/mcp.json", Err: errors.New("permission denied"),
	})
	snap.MCPServers = append(snap.MCPServers, config.MCPServer{
		Name: "github", Tool: "claude", Drift: true,
	})

	r := Build(snap, Options{})

	if len(r.Findings) != 2 {
		t.Fatalf("expected 2 findings, got %d: %+v", len(r.Findings), r.Findings)
	}
	first := r.Findings[0]
	if first.Kind != "scan_error" || first.Severity != "error" || first.Tool != "cursor" {
		t.Errorf("scan error finding wrong: %+v", first)
	}
	if !strings.Contains(first.Message, "permission denied") {
		t.Errorf("scan error message should include cause: %+v", first)
	}
	second := r.Findings[1]
	if second.Kind != "drift" || second.Severity != "warning" || second.Name != "github" {
		t.Errorf("drift finding wrong: %+v", second)
	}
	if r.Summary.ScanErrors != 1 || r.Summary.Drifted != 1 {
		t.Errorf("summary counts wrong: %+v", r.Summary)
	}
}

func TestBuildCountsInventoryAndDoesNotProbeWithoutHealth(t *testing.T) {
	snap := emptySnapshot()
	snap.Tools = append(snap.Tools,
		config.Tool{Name: "claude", Installed: true, EnabledMCPCount: 1},
		config.Tool{Name: "zed", Installed: false},
	)
	snap.MCPServers = append(snap.MCPServers,
		config.MCPServer{Name: "a", Tool: "claude", Enabled: true},
		config.MCPServer{Name: "b", Tool: "claude", Enabled: false},
	)
	snap.Skills = append(snap.Skills, config.Skill{Name: "s"})
	snap.Agents = append(snap.Agents, config.Agent{Name: "ag"})

	called := false
	r := Build(snap, Options{Probe: func(config.MCPServer) scanner.ProbeResult {
		called = true
		return scanner.ProbeResult{Status: "fail", Message: "should not run"}
	}})

	if called {
		t.Error("probe must not run unless Health is enabled")
	}
	if r.Summary.ToolsInstalled != 1 || r.Summary.ToolsTotal != 2 {
		t.Errorf("tool counts wrong: %+v", r.Summary)
	}
	if r.Summary.MCPServers != 2 || r.Summary.MCPEnabled != 1 {
		t.Errorf("mcp counts wrong: %+v", r.Summary)
	}
	if r.Summary.Skills != 1 || r.Summary.Agents != 1 {
		t.Errorf("skill/agent counts wrong: %+v", r.Summary)
	}
	if r.Summary.HealthChecked != 0 {
		t.Errorf("no health checks should be recorded: %+v", r.Summary)
	}
}

func TestBuildHealthFailuresBecomeFindings(t *testing.T) {
	snap := emptySnapshot()
	snap.MCPServers = append(snap.MCPServers,
		config.MCPServer{Name: "good", Tool: "claude"},
		config.MCPServer{Name: "bad", Tool: "cursor"},
	)

	r := Build(snap, Options{
		Health: true,
		Probe: func(m config.MCPServer) scanner.ProbeResult {
			if m.Name == "good" {
				return scanner.ProbeResult{Status: "ok", Message: "3 tools", Tools: 3}
			}
			return scanner.ProbeResult{Status: "fail", Message: "spawn npx ENOENT"}
		},
	})

	if r.Summary.HealthChecked != 2 || r.Summary.HealthFailed != 1 {
		t.Errorf("health counts wrong: %+v", r.Summary)
	}
	if len(r.Findings) != 1 {
		t.Fatalf("expected only the failure as a finding, got %+v", r.Findings)
	}
	f := r.Findings[0]
	if f.Kind != "health" || f.Severity != "error" || f.Name != "bad" || f.Tool != "cursor" {
		t.Errorf("health finding wrong: %+v", f)
	}
	if !strings.Contains(f.Message, "spawn npx ENOENT") {
		t.Errorf("health message should include probe output: %+v", f)
	}
}

func TestBuildHealthOKProducesNoFinding(t *testing.T) {
	snap := emptySnapshot()
	snap.MCPServers = append(snap.MCPServers, config.MCPServer{Name: "good", Tool: "claude"})

	r := Build(snap, Options{
		Health: true,
		Probe: func(config.MCPServer) scanner.ProbeResult {
			return scanner.ProbeResult{Status: "ok", Message: "1 tool", Tools: 1}
		},
	})

	if len(r.Findings) != 0 {
		t.Errorf("healthy server should not create a finding: %+v", r.Findings)
	}
	if r.Summary.HealthChecked != 1 || r.Summary.HealthFailed != 0 {
		t.Errorf("health counts wrong: %+v", r.Summary)
	}
}

func TestBuildReportsPlaintextSecretsWithoutValues(t *testing.T) {
	const token = "ghp_abcdefghijklmnopqrstuvwxyz"
	const apiKey = "0123456789abcdef0123456789abcdef"

	snap := emptySnapshot()
	snap.MCPServers = append(snap.MCPServers, config.MCPServer{
		Name:    "github",
		Tool:    "claude",
		Env:     map[string]string{"GITHUB_TOKEN": token, "NODE_ENV": "production"},
		Headers: map[string]string{"X-API-Key": apiKey, "Accept": "application/json"},
	})

	r := Build(snap, Options{})

	if r.Summary.Secrets != 2 {
		t.Errorf("expected 2 secret findings in summary, got %+v", r.Summary)
	}
	if len(r.Findings) != 2 {
		t.Fatalf("expected 2 findings, got %+v", r.Findings)
	}
	keys := map[string]bool{}
	for _, f := range r.Findings {
		if f.Kind != "secret" || f.Severity != "error" {
			t.Errorf("secret finding wrong: %+v", f)
		}
		if strings.Contains(f.Message, token) || strings.Contains(f.Message, apiKey) {
			t.Errorf("finding message leaked a secret value: %+v", f)
		}
		if f.Name != "github" || f.Tool != "claude" {
			t.Errorf("finding should identify the server: %+v", f)
		}
		keys[f.Key] = true
	}
	if !keys["GITHUB_TOKEN"] || !keys["X-API-Key"] {
		t.Errorf("expected both key names, got %v", keys)
	}
}

func TestBuildDoesNotFlagEnvPlaceholders(t *testing.T) {
	snap := emptySnapshot()
	snap.MCPServers = append(snap.MCPServers, config.MCPServer{
		Name: "github",
		Tool: "claude",
		Env:  map[string]string{"GITHUB_TOKEN": "${GITHUB_TOKEN}"},
	})

	r := Build(snap, Options{})

	if len(r.Findings) != 0 || r.Summary.Secrets != 0 {
		t.Errorf("env var references are the correct pattern: %+v / %+v", r.Findings, r.Summary)
	}
}

func TestBuildToolBudgetFindings(t *testing.T) {
	snap := emptySnapshot()
	snap.MCPServers = append(snap.MCPServers,
		config.MCPServer{Name: "github", Tool: "claude"},
		config.MCPServer{Name: "small", Tool: "claude"},
		config.MCPServer{Name: "other", Tool: "cursor"},
	)

	r := Build(snap, Options{
		Health:     true,
		ToolBudget: 5,
		Probe: func(m config.MCPServer) scanner.ProbeResult {
			switch m.Name {
			case "github":
				return scanner.ProbeResult{Status: "ok", Message: "93 tools", Tools: 93}
			case "small":
				return scanner.ProbeResult{Status: "ok", Message: "2 tools", Tools: 2}
			default:
				return scanner.ProbeResult{Status: "ok", Message: "1 tools", Tools: 1}
			}
		},
	})

	if r.Summary.ToolsLoaded != 96 {
		t.Errorf("tools loaded = %d, want 96", r.Summary.ToolsLoaded)
	}
	if r.Summary.OverBudgetAgents != 1 {
		t.Errorf("over-budget agents = %d, want 1", r.Summary.OverBudgetAgents)
	}
	var found *Finding
	for i := range r.Findings {
		if r.Findings[i].Kind == "tool_budget" {
			found = &r.Findings[i]
		}
	}
	if found == nil {
		t.Fatalf("expected a tool_budget finding: %+v", r.Findings)
	}
	if found.Tool != "claude" || found.Severity != "warning" {
		t.Errorf("finding should target claude as a warning: %+v", found)
	}
	for _, want := range []string{"95", "github", "budget 5"} {
		if !strings.Contains(found.Message, want) {
			t.Errorf("finding message missing %q: %s", want, found.Message)
		}
	}
}

func TestBuildReportsAuthRequiredSeparately(t *testing.T) {
	snap := emptySnapshot()
	snap.MCPServers = append(snap.MCPServers, config.MCPServer{Name: "fly", Tool: "claude"})

	r := Build(snap, Options{
		Health: true,
		Probe: func(config.MCPServer) scanner.ProbeResult {
			return scanner.ProbeResult{Status: "auth", Message: "OAuth authorization required"}
		},
	})

	if r.Summary.AuthRequired != 1 {
		t.Errorf("auth required = %d, want 1", r.Summary.AuthRequired)
	}
	if r.Summary.HealthFailed != 0 {
		t.Errorf("auth is not a health failure: %+v", r.Summary)
	}
	var found *Finding
	for i := range r.Findings {
		if r.Findings[i].Kind == "auth_required" {
			found = &r.Findings[i]
		}
	}
	if found == nil {
		t.Fatalf("expected auth_required finding: %+v", r.Findings)
	}
	if found.Severity != "info" || found.Name != "fly" || found.Tool != "claude" {
		t.Errorf("auth finding wrong: %+v", found)
	}
	if !strings.Contains(found.Message, "OAuth") {
		t.Errorf("message should explain OAuth: %s", found.Message)
	}
}

func TestBuildNoToolBudgetWithoutHealth(t *testing.T) {
	snap := emptySnapshot()
	snap.MCPServers = append(snap.MCPServers, config.MCPServer{Name: "x", Tool: "claude"})

	r := Build(snap, Options{ToolBudget: 1})

	if r.Summary.ToolsLoaded != 0 || r.Summary.OverBudgetAgents != 0 {
		t.Errorf("no health probe means no tool data: %+v", r.Summary)
	}
	for _, f := range r.Findings {
		if f.Kind == "tool_budget" {
			t.Errorf("unexpected tool_budget finding: %+v", f)
		}
	}
}

func TestBuildReportsRegression(t *testing.T) {
	bl := baseline.New()
	srv := config.MCPServer{Name: "github", Tool: "claude"}
	bl.Servers[srv.Key()] = baseline.ServerState{
		Tools: 25, LastGood: time.Now().Add(-24 * time.Hour),
	}
	snap := emptySnapshot()
	snap.MCPServers = append(snap.MCPServers, srv)

	r := Build(snap, Options{
		Health:   true,
		Baseline: bl,
		Probe: func(config.MCPServer) scanner.ProbeResult {
			return scanner.ProbeResult{Status: "ok", Message: "3 tools", Tools: 3}
		},
	})

	if r.Summary.Regressions != 1 {
		t.Errorf("regressions = %d, want 1", r.Summary.Regressions)
	}
	var found *Finding
	for i := range r.Findings {
		if r.Findings[i].Kind == "health_regression" {
			found = &r.Findings[i]
		}
	}
	if found == nil {
		t.Fatalf("expected health_regression finding: %+v", r.Findings)
	}
	if found.Severity != "warning" || found.Name != "github" {
		t.Errorf("regression finding wrong: %+v", found)
	}
	if !strings.Contains(found.Message, "25") || !strings.Contains(found.Message, "3") {
		t.Errorf("message should name both counts: %s", found.Message)
	}
}

func TestExitCodeStrict(t *testing.T) {
	snap := emptySnapshot()
	snap.Errors = append(snap.Errors, scanner.ScanError{Tool: "x", Err: errors.New("bad")})
	r := Build(snap, Options{})

	if r.ExitCode(false) != 0 {
		t.Error("findings should not fail by default")
	}
	if r.ExitCode(true) != 1 {
		t.Error("--strict should fail when findings exist")
	}
}

func TestReportJSONShape(t *testing.T) {
	snap := emptySnapshot()
	snap.MCPServers = append(snap.MCPServers, config.MCPServer{Name: "x", Tool: "y", Drift: true})
	r := Build(snap, Options{})

	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"schema_version", "generated_at", "summary", "findings"} {
		if _, ok := got[key]; !ok {
			t.Errorf("JSON missing %q: %s", key, b)
		}
	}
	findings, ok := got["findings"].([]any)
	if !ok || len(findings) != 1 {
		t.Fatalf("findings should be an array with one item: %s", b)
	}
	f, ok := findings[0].(map[string]any)
	if !ok {
		t.Fatalf("finding should be an object: %s", b)
	}
	for _, key := range []string{"severity", "kind", "message"} {
		if _, ok := f[key]; !ok {
			t.Errorf("finding JSON missing %q: %s", key, b)
		}
	}
}
