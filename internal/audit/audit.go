// Package audit builds a curated, read-only findings report from a scanner
// snapshot. It has no side effects: health probing is injected so callers
// decide when (or whether) to execute configured commands.
package audit

import (
	"sort"
	"time"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
	"github.com/ar4eve/toolkitbox/internal/secrets"
)

const SchemaVersion = 1

// Options controls report construction. Health is opt-in because probing
// executes configured commands and can make network requests.
type Options struct {
	Health bool
	Probe  func(config.MCPServer) (string, string)
}

type Summary struct {
	ToolsInstalled int `json:"tools_installed"`
	ToolsTotal     int `json:"tools_total"`
	MCPServers     int `json:"mcp_servers"`
	MCPEnabled     int `json:"mcp_enabled"`
	Skills         int `json:"skills"`
	Agents         int `json:"agents"`
	Drifted        int `json:"drifted"`
	ScanErrors     int `json:"scan_errors"`
	HealthChecked  int `json:"health_checked"`
	HealthFailed   int `json:"health_failed"`
	Secrets        int `json:"secrets"`
}

type Finding struct {
	Severity string `json:"severity"`
	Kind     string `json:"kind"`
	Tool     string `json:"tool,omitempty"`
	Name     string `json:"name,omitempty"`
	Key      string `json:"key,omitempty"`
	Path     string `json:"path,omitempty"`
	Message  string `json:"message"`
}

type Report struct {
	SchemaVersion int       `json:"schema_version"`
	GeneratedAt   time.Time `json:"generated_at"`
	Summary       Summary   `json:"summary"`
	Findings      []Finding `json:"findings"`
}

// ExitCode returns 1 for --strict when findings exist; otherwise 0.
func (r Report) ExitCode(strict bool) int {
	if strict && len(r.Findings) > 0 {
		return 1
	}
	return 0
}

// Build turns a snapshot into a report. Drift is reported per server, not
// per tool: Tool.HasConfigDrift is derived from MCPServer.Drift by the
// scanner, so reporting both would double-count the same problem.
func Build(snap scanner.Snapshot, opts Options) Report {
	r := Report{
		SchemaVersion: SchemaVersion,
		GeneratedAt:   time.Now().UTC(),
		Findings:      []Finding{},
	}

	for _, tool := range snap.Tools {
		r.Summary.ToolsTotal++
		if tool.Installed {
			r.Summary.ToolsInstalled++
		}
	}
	r.Summary.MCPServers = len(snap.MCPServers)
	r.Summary.Skills = len(snap.Skills)
	r.Summary.Agents = len(snap.Agents)
	for _, m := range snap.MCPServers {
		if m.Enabled {
			r.Summary.MCPEnabled++
		}
	}

	for _, se := range snap.Errors {
		msg := "scan error"
		if se.Err != nil {
			msg = se.Err.Error()
		}
		r.Summary.ScanErrors++
		r.Findings = append(r.Findings, Finding{
			Severity: "error",
			Kind:     "scan_error",
			Tool:     se.Tool,
			Path:     se.Path,
			Message:  msg,
		})
	}

	for _, m := range snap.MCPServers {
		if !m.Drift {
			continue
		}
		r.Summary.Drifted++
		r.Findings = append(r.Findings, Finding{
			Severity: "warning",
			Kind:     "drift",
			Tool:     m.Tool,
			Name:     m.Name,
			Path:     m.SourcePath,
			Message:  "server definition differs across tools",
		})
	}

	// Report key names only. Values never enter the report, JSON or logs.
	addSecrets := func(tool, name, source string, values map[string]string) {
		keys := make([]string, 0, len(values))
		for k := range values {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if !secrets.LooksLikeSecret(k, values[k]) {
				continue
			}
			r.Summary.Secrets++
			r.Findings = append(r.Findings, Finding{
				Severity: "error",
				Kind:     "secret",
				Tool:     tool,
				Name:     name,
				Key:      k,
				Message:  "plaintext credential in " + source + " " + k + " - use an environment variable reference",
			})
		}
	}
	for _, m := range snap.MCPServers {
		addSecrets(m.Tool, m.Name, "env", m.Env)
		addSecrets(m.Tool, m.Name, "headers", m.Headers)
	}

	if opts.Health && opts.Probe != nil {
		for _, m := range snap.MCPServers {
			h, msg := opts.Probe(m)
			r.Summary.HealthChecked++
			if h == "ok" {
				continue
			}
			if msg == "" {
				msg = "health check returned " + h
			}
			r.Summary.HealthFailed++
			r.Findings = append(r.Findings, Finding{
				Severity: "error",
				Kind:     "health",
				Tool:     m.Tool,
				Name:     m.Name,
				Message:  msg,
			})
		}
	}

	return r
}
