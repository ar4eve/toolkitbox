package main

import (
	"strings"
	"testing"
	"time"

	"github.com/ar4eve/toolkitbox/internal/audit"
)

var fixedTime = time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)

func TestRenderAuditTextClean(t *testing.T) {
	r := audit.Report{
		GeneratedAt: fixedTime,
		Summary:     audit.Summary{ToolsTotal: 17, ToolsInstalled: 3},
		Findings:    []audit.Finding{},
	}

	out := renderAuditText(r)

	if !strings.Contains(out, "3/17 tools installed") {
		t.Errorf("missing inventory summary: %q", out)
	}
	if !strings.Contains(out, "No findings.") {
		t.Errorf("clean report should say so: %q", out)
	}
	if strings.Contains(out, "FINDINGS") {
		t.Errorf("clean report should not print a FINDINGS section: %q", out)
	}
}

func TestRenderAuditTextFindings(t *testing.T) {
	r := audit.Report{
		GeneratedAt: fixedTime,
		Summary: audit.Summary{
			ToolsTotal: 17, ToolsInstalled: 3, Drifted: 1, ScanErrors: 1,
			HealthChecked: 2, HealthFailed: 1, AuthRequired: 3,
			ToolsLoaded: 95, OverBudgetAgents: 1, Regressions: 2,
		},
		Findings: []audit.Finding{
			{Severity: "error", Kind: "scan_error", Tool: "cursor", Path: "/tmp/mcp.json", Message: "permission denied"},
			{Severity: "warning", Kind: "drift", Tool: "claude", Name: "github", Message: "server definition differs across tools"},
			{Severity: "error", Kind: "health", Tool: "cursor", Name: "playwright", Message: "spawn npx ENOENT"},
		},
	}

	out := renderAuditText(r)

	for _, want := range []string{
		"2026-11-17T12:00:00Z",
		"3/17 tools installed",
		"drift: 1 | scan errors: 1 | health: 2 checked, 1 failed | tools: 95 loaded, 1 agent(s) over budget | oauth required: 3 | regressions: 2",
		"FINDINGS",
		"scan_error  cursor",
		"/tmp/mcp.json",
		"permission denied",
		"drift       claude/github",
		"health      cursor/playwright",
		"spawn npx ENOENT",
		"3 finding(s).",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}
