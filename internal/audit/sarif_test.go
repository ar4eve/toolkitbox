package audit

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestReportSARIF(t *testing.T) {
	r := Report{
		SchemaVersion: SchemaVersion,
		Findings: []Finding{
			{Severity: "error", Kind: "scan_error", Tool: "cursor", Path: "/tmp/repo/.cursor/mcp.json", Message: "bad json"},
			{Severity: "info", Kind: "auth_required", Tool: "claude", Name: "oauth", Message: "needs login"},
		},
	}
	raw, err := r.SARIF("v0.9.0")
	if err != nil {
		t.Fatal(err)
	}
	var log struct {
		Version string `json:"version"`
		Runs    []struct {
			Tool struct {
				Driver struct {
					Name  string `json:"name"`
					Rules []struct {
						ID string `json:"id"`
					} `json:"rules"`
				} `json:"driver"`
			} `json:"tool"`
			Results []struct {
				RuleID string `json:"ruleId"`
				Level  string `json:"level"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(raw, &log); err != nil {
		t.Fatal(err)
	}
	if log.Version != "2.1.0" || len(log.Runs) != 1 || log.Runs[0].Tool.Driver.Name != "toolkitbox" {
		t.Fatalf("unexpected SARIF header: %s", raw)
	}
	if len(log.Runs[0].Results) != 2 {
		t.Fatalf("results = %d", len(log.Runs[0].Results))
	}
	if log.Runs[0].Results[0].RuleID != "scan_error" || log.Runs[0].Results[0].Level != "error" {
		t.Fatalf("first result wrong: %+v", log.Runs[0].Results[0])
	}
	if log.Runs[0].Results[1].Level != "note" {
		t.Fatalf("info should map to note: %+v", log.Runs[0].Results[1])
	}
	if !strings.Contains(string(raw), "artifactLocation") {
		t.Fatalf("missing location in SARIF: %s", raw)
	}
}

func TestExitCodeForThresholds(t *testing.T) {
	info := Report{Findings: []Finding{{Severity: "info", Kind: "x"}}}
	warn := Report{Findings: []Finding{{Severity: "warning", Kind: "x"}}}
	errRep := Report{Findings: []Finding{{Severity: "error", Kind: "x"}}}
	cases := []struct {
		name   string
		r      Report
		strict bool
		failOn string
		want   int
	}{
		{"strict error", errRep, true, "", 1},
		{"strict warning", warn, true, "", 1},
		{"strict info", info, true, "", 0},
		{"fail-on error with warning", warn, false, "error", 0},
		{"fail-on error with error", errRep, false, "error", 1},
		{"fail-on warning with warning", warn, false, "warning", 1},
		{"fail-on warning with info", info, false, "warning", 0},
		{"fail-on info with info", info, false, "info", 1},
	}
	for _, tc := range cases {
		if got := tc.r.ExitCodeFor(tc.strict, tc.failOn); got != tc.want {
			t.Errorf("%s: got %d want %d", tc.name, got, tc.want)
		}
	}
}
