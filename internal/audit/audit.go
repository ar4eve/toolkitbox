// Package audit builds a curated, read-only findings report from a scanner
// snapshot. It has no side effects: health probing is injected so callers
// decide when (or whether) to execute configured commands.
package audit

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/ar4eve/toolkitbox/internal/baseline"
	"github.com/ar4eve/toolkitbox/internal/capabilities"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
	"github.com/ar4eve/toolkitbox/internal/secrets"
)

const SchemaVersion = 1

// DefaultToolBudget is a practical ceiling on tool definitions in one
// agent's context. Practitioners recommend 10-15; above that, tool selection
// degrades and context fills before any work begins.
const DefaultToolBudget = 15

// DefaultTokenBudget flags an agent whose probed tool definitions are
// estimated to consume too much context before the user types anything.
const DefaultTokenBudget = 40000

// Options controls report construction. Health is opt-in because probing
// executes configured commands and can make network requests.
type Options struct {
	Home          string
	ProjectRoot   string
	Health        bool
	Probe         func(config.MCPServer) scanner.ProbeResult
	ProbeWorkers  int                         // 0 means 4
	ToolBudget    int                         // 0 means DefaultToolBudget
	TokenBudget   int                         // 0 means DefaultTokenBudget
	Baseline      *baseline.Baseline          // optional last-known-good state; mutated in place
	Canonical     map[string]config.MCPServer // optional canonical servers to secret-scan
	CanonicalPath string
	ProbeConsent  *scanner.ProbeConsent // optional trusted probe targets
	Now           time.Time             // zero means time.Now()
}

type Summary struct {
	ToolsInstalled     int `json:"tools_installed"`
	ToolsTotal         int `json:"tools_total"`
	MCPServers         int `json:"mcp_servers"`
	MCPEnabled         int `json:"mcp_enabled"`
	Skills             int `json:"skills"`
	Agents             int `json:"agents"`
	Drifted            int `json:"drifted"`
	ScanErrors         int `json:"scan_errors"`
	HealthChecked      int `json:"health_checked"`
	HealthFailed       int `json:"health_failed"`
	AuthRequired       int `json:"auth_required"`
	Secrets            int `json:"secrets"`
	ToolsLoaded        int `json:"tools_loaded"`
	OverBudgetAgents   int `json:"over_budget_agents"`
	Regressions        int `json:"regressions"`
	ToolTokens         int `json:"estimated_tool_tokens"`
	ToolChanges        int `json:"tool_changes"`
	RiskyConfigs       int `json:"risky_configs"`
	ToolCollisions     int `json:"tool_collisions"`
	Plugins            int `json:"claude_plugins,omitempty"`
	RemoteSkills       int `json:"remote_skills,omitempty"`
	GatewayEndpoints   int `json:"gateway_endpoints,omitempty"`
	CapabilityWarnings int `json:"capability_warnings,omitempty"`
}

type serverToolLoad struct {
	name  string
	tools int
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

type ServerCapabilities struct {
	Tool    string `json:"tool"`
	Name    string `json:"name"`
	Key     string `json:"key"`
	Enabled bool   `json:"enabled"`
	capabilities.Summary
}

type Report struct {
	SchemaVersion int                  `json:"schema_version"`
	GeneratedAt   time.Time            `json:"generated_at"`
	Summary       Summary              `json:"summary"`
	Findings      []Finding            `json:"findings"`
	Capabilities  []ServerCapabilities `json:"capabilities,omitempty"`
}

// ExitCode returns 1 for --strict when actionable (error/warning) findings
// exist; info notices such as OAuth-required servers do not fail CI.
func (r Report) ExitCode(strict bool) int {
	if !strict {
		return 0
	}
	for _, f := range r.Findings {
		if f.Severity != "info" {
			return 1
		}
	}
	return 0
}

// Build turns a snapshot into a report. Drift is reported per server, not
// per tool: Tool.HasConfigDrift is derived from MCPServer.Drift by the
// scanner, so reporting both would double-count the same problem.
func Build(snap scanner.Snapshot, opts Options) Report {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	r := Report{
		SchemaVersion: SchemaVersion,
		GeneratedAt:   now.UTC(),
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
	r.Summary.Plugins = len(snap.Plugins)
	for _, m := range snap.MCPServers {
		if m.Enabled {
			r.Summary.MCPEnabled++
		}
		cs := ServerCapabilities{Tool: m.Tool, Name: m.Name, Key: m.Key(), Enabled: m.Enabled, Summary: capabilities.Analyze(m)}
		r.Capabilities = append(r.Capabilities, cs)
		if m.Enabled && len(cs.Warnings) > 0 {
			r.Summary.CapabilityWarnings++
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
	addSecret := func(tool, name, source, key, path string) {
		r.Summary.Secrets++
		r.Findings = append(r.Findings, Finding{
			Severity: "error",
			Kind:     "secret",
			Tool:     tool,
			Name:     name,
			Key:      key,
			Path:     path,
			Message:  "plaintext credential in " + source + " " + key + " - use an environment variable reference",
		})
	}
	addSecrets := func(tool, name, source string, values map[string]string, path string) {
		keys := make([]string, 0, len(values))
		for k := range values {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if !secrets.LooksLikeSecret(k, values[k]) {
				continue
			}
			addSecret(tool, name, source, k, path)
		}
	}
	scanServerSecrets := func(tool, name string, m config.MCPServer) {
		addSecrets(tool, name, "env", m.Env, m.SourcePath)
		addSecrets(tool, name, "headers", m.Headers, m.SourcePath)
		for _, k := range secrets.ScanArgs(m.Args) {
			addSecret(tool, name, "args", k, m.SourcePath)
		}
		for _, k := range secrets.ScanURL(m.URL) {
			addSecret(tool, name, "url", k, m.SourcePath)
		}
	}
	for _, m := range snap.MCPServers {
		scanServerSecrets(m.Tool, m.Name, m)
	}
	if len(opts.Canonical) > 0 {
		names := make([]string, 0, len(opts.Canonical))
		for n := range opts.Canonical {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			m := opts.Canonical[n]
			m.Name = n
			if m.SourcePath == "" {
				m.SourcePath = opts.CanonicalPath
			}
			scanServerSecrets("canonical", n, m)
		}
	}

	r.Findings = append(r.Findings, auditSkills(snap.Skills)...)
	for _, origin := range scanner.CheckRemoteSkillOriginsLocal(originHome(opts), opts.ProjectRoot, snap.MCPServers) {
		kind, msg := "skill_origin_changed", origin.Message
		if origin.Status == "server_missing" {
			kind = "skill_origin_missing"
		}
		r.Findings = append(r.Findings, Finding{
			Severity: "warning",
			Kind:     kind,
			Tool:     origin.Tool,
			Name:     origin.Server,
			Key:      origin.Skill,
			Path:     origin.Path,
			Message:  msg + " (remote skill " + origin.Skill + ")",
		})
	}
	if cached, ok := scanner.LoadRemoteSkillCheckResult(originHome(opts)); ok {
		for _, entry := range cached.Entries {
			if entry.Status != "update_available" {
				continue
			}
			msg := "remote skill update available"
			if cached.CheckedAt != "" {
				msg += " (last checked " + cached.CheckedAt + ")"
			}
			msg += "; run toolkitbox skills update-remote " + entry.Skill
			r.Findings = append(r.Findings, Finding{
				Severity: "warning",
				Kind:     "skill_update_available",
				Tool:     entry.Tool,
				Name:     entry.Server,
				Key:      entry.Skill,
				Path:     entry.Path,
				Message:  msg,
			})
		}
	}
	r.Findings = append(r.Findings, auditAgents(snap.Agents)...)
	r.Findings = append(r.Findings, auditPlugins(snap.Plugins, snap.MCPServers)...)
	r.Findings = append(r.Findings, auditProbeConsent(snap.MCPServers, opts)...)
	gwFindings, gateways := auditGatewayEndpoints(snap.MCPServers)
	r.Findings = append(r.Findings, gwFindings...)
	r.Summary.GatewayEndpoints = gateways

	budget := opts.ToolBudget
	if budget <= 0 {
		budget = DefaultToolBudget
	}
	toolsByAgent := map[string]int{}
	tokensByAgent := map[string]int{}
	loadsByAgent := map[string][]serverToolLoad{}

	if opts.Health && opts.Probe != nil {
		// Probe concurrently (bounded, shared helper) so dead servers do
		// not serialize timeouts; aggregate in stable order.
		servers := snap.MCPServers
		results := scanner.ProbeConcurrent(servers, opts.ProbeWorkers, opts.Probe)
		localSkills := map[string][]string{}
		for _, sk := range snap.Skills {
			localSkills[sk.Name] = append(localSkills[sk.Name], sk.Tool)
		}
		for i, m := range servers {
			res := results[i]
			if res.Status == "" {
				// Not probed yet (cached-health callers): skip rather
				// than reporting a failure.
				continue
			}
			r.Summary.RemoteSkills += len(res.RemoteSkills)
			for _, rs := range res.RemoteSkills {
				if owners := localSkills[rs.Name]; len(owners) > 0 {
					r.Findings = append(r.Findings, Finding{
						Severity: "warning", Kind: "remote_skill_collision", Tool: m.Tool, Name: m.Name, Key: rs.Name,
						Message: "remote skill " + rs.Name + " collides with local skill(s) in " + strings.Join(owners, ", ") + "; import only after reviewing and rename to avoid shadowing",
					})
				}
			}
			r.Summary.HealthChecked++
			if opts.Baseline != nil {
				if diff := opts.Baseline.ApprovedToolDiff(m.Key(), res.ToolFingerprints); len(diff) > 0 {
					r.Summary.ToolChanges++
					r.Findings = append(r.Findings, Finding{
						Severity: "warning",
						Kind:     "tool_changed",
						Tool:     m.Tool,
						Name:     m.Name,
						Message:  "tool definitions changed since approval: " + strings.Join(diff, ", ") + " (review and run toolkitbox trust approve)",
					})
				}
				if msg := opts.Baseline.ObserveKey(m.Key(), res, now); msg != "" {
					r.Summary.Regressions++
					r.Findings = append(r.Findings, Finding{
						Severity: "warning",
						Kind:     "health_regression",
						Tool:     m.Tool,
						Name:     m.Name,
						Message:  msg,
					})
				}
			}
			if res.Status == "ok" {
				if res.Tools > 0 {
					toolsByAgent[m.Tool] += res.Tools
					tokensByAgent[m.Tool] += res.EstimatedTokens()
					r.Summary.ToolTokens += res.EstimatedTokens()
					loadsByAgent[m.Tool] = append(loadsByAgent[m.Tool],
						serverToolLoad{name: m.Name, tools: res.Tools})
				}
				continue
			}
			if res.Status == "auth" {
				r.Summary.AuthRequired++
				r.Findings = append(r.Findings, Finding{
					Severity: "info",
					Kind:     "auth_required",
					Tool:     m.Tool,
					Name:     m.Name,
					Message:  res.Message,
				})
				continue
			}
			msg := res.Message
			if msg == "" {
				msg = "health check returned " + res.Status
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

	agents := make([]string, 0, len(toolsByAgent))
	for name := range toolsByAgent {
		agents = append(agents, name)
	}
	sort.Strings(agents)
	tokenBudget := opts.TokenBudget
	if tokenBudget <= 0 {
		tokenBudget = DefaultTokenBudget
	}
	for _, name := range agents {
		count := toolsByAgent[name]
		tokens := tokensByAgent[name]
		r.Summary.ToolsLoaded += count
		loads := loadsByAgent[name]
		sort.Slice(loads, func(i, j int) bool {
			if loads[i].tools != loads[j].tools {
				return loads[i].tools > loads[j].tools
			}
			return loads[i].name < loads[j].name
		})
		top := make([]string, 0, 3)
		for i, l := range loads {
			if i == 3 {
				break
			}
			top = append(top, fmt.Sprintf("%s (%d)", l.name, l.tools))
		}
		if count > budget {
			r.Summary.OverBudgetAgents++
			msg := fmt.Sprintf("%d tools loaded across %d servers (budget %d)", count, len(loads), budget)
			if tokens > 0 {
				msg += fmt.Sprintf(", ~%dk upfront tokens", (tokens+999)/1000)
			}
			msg += "; largest: " + strings.Join(top, ", ")
			r.Findings = append(r.Findings, Finding{
				Severity: "warning",
				Kind:     "tool_budget",
				Tool:     name,
				Message:  msg,
			})
		}
		if tokens > tokenBudget {
			r.Findings = append(r.Findings, Finding{
				Severity: "warning",
				Kind:     "context_budget",
				Tool:     name,
				Message: fmt.Sprintf("~%dk estimated upfront tool tokens across %d tools (budget ~%dk); trim rarely used tools with the f filter",
					(tokens+999)/1000, count, (tokenBudget+999)/1000),
			})
		}
	}
	static := auditStaticRisks(snap, opts)
	for _, f := range static {
		switch f.Kind {
		case "risky_config":
			r.Summary.RiskyConfigs++
		case "tool_collision":
			r.Summary.ToolCollisions++
		}
	}
	r.Findings = append(r.Findings, static...)
	return r
}

// auditPlugins flags names that are defined both inside an installed Claude
// Code plugin and as direct MCP config. Plugin-managed entries should be
// changed through /plugin, not shadowed by canonical sync.
func auditPlugins(plugins []scanner.PluginInfo, servers []config.MCPServer) []Finding {
	if len(plugins) == 0 {
		return nil
	}
	byName := map[string][]string{}
	for _, m := range servers {
		byName[m.Name] = append(byName[m.Name], m.Tool)
	}
	var out []Finding
	seen := map[string]bool{}
	for _, p := range plugins {
		for _, name := range p.MCPServers {
			if len(byName[name]) == 0 {
				continue
			}
			key := p.Name + "/" + name
			if seen[key] {
				continue
			}
			seen[key] = true
			sort.Strings(byName[name])
			out = append(out, Finding{
				Severity: "warning", Kind: "plugin_shadow", Tool: "claude", Name: name, Key: p.Name,
				Message: "MCP server " + name + " is bundled by plugin " + p.Name + " and also defined directly (" + strings.Join(byName[name], ", ") + "); edit it through /plugin or remove the direct copy",
			})
		}
	}
	return out
}

// auditProbeConsent warns when a server's probe target changed after the user
// previously trusted it, and notes servers that have never been approved.
func auditProbeConsent(servers []config.MCPServer, opts Options) []Finding {
	if opts.ProbeConsent == nil {
		return nil
	}
	var out []Finding
	for _, m := range servers {
		if m.Command == "" && m.URL == "" {
			continue
		}
		trusted, changed := opts.ProbeConsent.Status(m)
		switch {
		case changed:
			out = append(out, Finding{Severity: "warning", Kind: "probe_changed", Tool: m.Tool, Name: m.Name, Key: m.Key(),
				Message: "probe target changed since it was trusted (" + scanner.ProbeTargetPreview(m) + "); review and re-probe to approve"})
		case !trusted && opts.Health:
			out = append(out, Finding{Severity: "info", Kind: "probe_untrusted", Tool: m.Tool, Name: m.Name, Key: m.Key(),
				Message: "probe target has not been explicitly approved yet (" + scanner.ProbeTargetPreview(m) + "); approved after this run"})
		}
	}
	return out
}

// auditGatewayEndpoints flags a remote endpoint reused across multiple tools
// when it looks like a local/shared MCP gateway. Toolkitbox manages the client
// configs only; the gateway process, auth, and policy stay external.
func auditGatewayEndpoints(servers []config.MCPServer) ([]Finding, int) {
	toolsByURL := map[string]map[string]bool{}
	namesByURL := map[string]map[string]bool{}
	for _, m := range servers {
		u := strings.TrimRight(strings.TrimSpace(m.URL), "/")
		if u == "" {
			continue
		}
		if toolsByURL[u] == nil {
			toolsByURL[u] = map[string]bool{}
			namesByURL[u] = map[string]bool{}
		}
		toolsByURL[u][m.Tool] = true
		namesByURL[u][m.Name] = true
	}
	urls := make([]string, 0, len(toolsByURL))
	for u := range toolsByURL {
		urls = append(urls, u)
	}
	sort.Strings(urls)
	var out []Finding
	count := 0
	for _, u := range urls {
		if len(toolsByURL[u]) < 2 || !looksLikeGatewayURL(u, namesByURL[u]) {
			continue
		}
		tools := make([]string, 0, len(toolsByURL[u]))
		for t := range toolsByURL[u] {
			tools = append(tools, t)
		}
		sort.Strings(tools)
		names := make([]string, 0, len(namesByURL[u]))
		for n := range namesByURL[u] {
			names = append(names, n)
		}
		sort.Strings(names)
		count++
		out = append(out, Finding{
			Severity: "info",
			Kind:     "gateway_endpoint",
			Name:     names[0],
			Message: fmt.Sprintf("remote endpoint %s is shared by %d tools (%s); likely a gateway entry. Toolkitbox manages the client configs; run and authenticate the gateway separately.",
				secrets.SanitizeURL(u), len(tools), strings.Join(tools, ", ")),
		})
	}
	return out, count
}

func looksLikeGatewayURL(raw string, names map[string]bool) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	low := strings.ToLower(u.Host + u.Path)
	for _, k := range []string{"mcpjungle", "mcphub", "toolport", "metamcp", "gateway"} {
		if strings.Contains(low, k) {
			return true
		}
	}
	for n := range names {
		ln := strings.ToLower(n)
		for _, k := range []string{"mcpjungle", "mcphub", "toolport", "metamcp", "gateway"} {
			if strings.Contains(ln, k) {
				return true
			}
		}
	}
	return false
}

func originHome(opts Options) string {
	if opts.Home != "" {
		return opts.Home
	}
	return config.UserHome()
}
