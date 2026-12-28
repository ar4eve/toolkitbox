package audit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool    sarifTool     `json:"tool"`
	Results []sarifResult `json:"results"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name           string      `json:"name"`
	InformationURI string      `json:"informationUri"`
	Version        string      `json:"version,omitempty"`
	Rules          []sarifRule `json:"rules,omitempty"`
}

type sarifRule struct {
	ID               string         `json:"id"`
	Name             string         `json:"name,omitempty"`
	ShortDescription *sarifMessage  `json:"shortDescription,omitempty"`
	Properties       map[string]any `json:"properties,omitempty"`
}

type sarifMessage struct {
	Text string `json:"text"`
}

type sarifResult struct {
	RuleID     string          `json:"ruleId"`
	Level      string          `json:"level"`
	Message    sarifMessage    `json:"message"`
	Locations  []sarifLocation `json:"locations,omitempty"`
	Properties map[string]any  `json:"properties,omitempty"`
}

type sarifLocation struct {
	PhysicalLocation sarifPhysicalLocation `json:"physicalLocation"`
}

type sarifPhysicalLocation struct {
	ArtifactLocation sarifArtifactLocation `json:"artifactLocation"`
}

type sarifArtifactLocation struct {
	URI string `json:"uri"`
}

// SARIF renders a Report as SARIF 2.1.0 for code scanning and CI systems.
func (r Report) SARIF(toolVersion string) ([]byte, error) {
	log := sarifLog{
		Schema:  "https://json.schemastore.org/sarif-2.1.0.json",
		Version: "2.1.0",
		Runs: []sarifRun{{
			Tool: sarifTool{Driver: sarifDriver{
				Name:           "toolkitbox",
				InformationURI: "https://github.com/ar4eve/toolkitbox",
				Version:        toolVersion,
			}},
			Results: []sarifResult{},
		}},
	}
	run := &log.Runs[0]
	seenKind := map[string]bool{}
	for _, f := range r.Findings {
		if f.Kind == "" || !seenKind[f.Kind] {
			seenKind[f.Kind] = true
			run.Tool.Driver.Rules = append(run.Tool.Driver.Rules, sarifRule{
				ID:               f.Kind,
				Name:             f.Kind,
				ShortDescription: &sarifMessage{Text: f.Kind},
			})
		}
		res := sarifResult{
			RuleID:  f.Kind,
			Level:   sarifLevel(f.Severity),
			Message: sarifMessage{Text: f.Message},
			Properties: map[string]any{
				"severity": f.Severity,
			},
		}
		if f.Tool != "" {
			res.Properties["tool"] = f.Tool
		}
		if f.Name != "" {
			res.Properties["name"] = f.Name
		}
		if f.Key != "" {
			res.Properties["key"] = f.Key
		}
		if f.Path != "" {
			res.Locations = []sarifLocation{{
				PhysicalLocation: sarifPhysicalLocation{
					ArtifactLocation: sarifArtifactLocation{URI: sarifURI(f.Path)},
				},
			}}
		}
		run.Results = append(run.Results, res)
	}
	return json.MarshalIndent(log, "", "  ")
}

func sarifLevel(severity string) string {
	switch severity {
	case "error":
		return "error"
	case "warning":
		return "warning"
	default:
		return "note"
	}
}

func sarifURI(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	if cwd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(cwd, abs); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
	}
	return "file://" + filepath.ToSlash(abs)
}

// ExitCodeFor returns 1 when findings meet the configured CI failure policy.
// failOn accepts "error", "warning", "info", or "" (with strict treating
// warning/info as non-failing except non-info findings, preserving --strict).
func (r Report) ExitCodeFor(strict bool, failOn string) int {
	failOn = strings.ToLower(strings.TrimSpace(failOn))
	if failOn == "" {
		return r.ExitCode(strict)
	}
	threshold := severityRank(failOn)
	if threshold == 0 {
		return 0
	}
	for _, f := range r.Findings {
		if severityRank(f.Severity) >= threshold {
			return 1
		}
	}
	return 0
}

func severityRank(s string) int {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "info", "note":
		return 1
	case "warning", "warn":
		return 2
	case "error":
		return 3
	default:
		return 0
	}
}
