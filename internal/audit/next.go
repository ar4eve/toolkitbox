package audit

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

// auditStaticRisks adds local, offline risk findings: unpinned npx packages,
// shell-pipe installs, plain HTTP remotes, and duplicate tool names exposed
// by multiple probed servers for the same client.
func auditStaticRisks(snap scanner.Snapshot, opts Options) []Finding {
	var findings []Finding
	seenRisk := map[string]bool{}
	add := func(sev, kind, tool, name, msg string) {
		key := kind + "\x00" + tool + "\x00" + name + "\x00" + msg
		if seenRisk[key] {
			return
		}
		seenRisk[key] = true
		findings = append(findings, Finding{Severity: sev, Kind: kind, Tool: tool, Name: name, Message: msg})
	}
	for _, m := range snap.MCPServers {
		if !m.Enabled {
			continue
		}
		if risk := unpinnedRisk(m); risk != "" {
			add("warning", "risky_config", m.Tool, m.Name, risk)
		}
		if m.URL != "" {
			if u, err := url.Parse(m.URL); err == nil && u.Scheme == "http" {
				host := strings.ToLower(u.Hostname())
				if host != "localhost" && host != "127.0.0.1" && host != "::1" {
					add("warning", "risky_config", m.Tool, m.Name, "remote MCP URL uses plain HTTP; prefer HTTPS")
				}
			}
		}
	}
	// Tool name collisions come from cached/probed names in the baseline,
	// grouped per client. Only enabled server copies are considered.
	if opts.Baseline != nil {
		enabled := map[string]bool{}
		for _, m := range snap.MCPServers {
			if m.Enabled {
				enabled[m.Key()] = true
			}
		}
		type exposure struct {
			server string
			tool   string
		}
		byTool := map[string]map[string][]exposure{}
		keys := make([]string, 0, len(opts.Baseline.Servers))
		for k := range opts.Baseline.Servers {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if len(enabled) > 0 && !enabled[key] {
				continue
			}
			tool, name := baselineIdentity(key)
			st := opts.Baseline.Servers[key]
			for _, tn := range st.ToolNames {
				if byTool[tool] == nil {
					byTool[tool] = map[string][]exposure{}
				}
				byTool[tool][tn] = append(byTool[tool][tn], exposure{server: name, tool: tool})
			}
		}
		tools := make([]string, 0, len(byTool))
		for t := range byTool {
			tools = append(tools, t)
		}
		sort.Strings(tools)
		for _, tool := range tools {
			names := make([]string, 0, len(byTool[tool]))
			for n := range byTool[tool] {
				names = append(names, n)
			}
			sort.Strings(names)
			for _, tn := range names {
				ex := byTool[tool][tn]
				uniq := map[string]bool{}
				var servers []string
				for _, e := range ex {
					if !uniq[e.server] {
						uniq[e.server] = true
						servers = append(servers, e.server)
					}
				}
				if len(servers) < 2 {
					continue
				}
				sort.Strings(servers)
				add("info", "tool_collision", tool, tn,
					fmt.Sprintf("tool %q is exposed by %d servers: %s; prefix or disable unused copies", tn, len(servers), strings.Join(servers, ", ")))
			}
		}
	}
	return findings
}

func baselineIdentity(key string) (tool, name string) {
	if parts := strings.Split(key, "\x00"); len(parts) >= 4 {
		return parts[0], parts[len(parts)-1]
	}
	if i := strings.LastIndex(key, "|"); i > 0 {
		return key[:i], key[i+1:]
	}
	return "", key
}

func unpinnedRisk(m config.MCPServer) string {
	joined := strings.ToLower(m.Command + " " + strings.Join(m.Args, " "))
	if strings.Contains(joined, "curl") && strings.Contains(joined, "|") && strings.Contains(joined, "sh") {
		return "command pipes a download into a shell; review before running"
	}
	if strings.Contains(strings.ToLower(m.Command), "npx") {
		for _, arg := range m.Args {
			if strings.HasPrefix(arg, "-") || arg == "" {
				continue
			}
			if strings.Contains(arg, "@latest") {
				return fmt.Sprintf("unpinned npx package %q uses @latest; pin an explicit version", arg)
			}
			// Scoped package @scope/name@version or plain name@version.
			if at := strings.LastIndex(arg, "@"); at <= 0 {
				return fmt.Sprintf("unpinned npx package %q has no version; pin @version", arg)
			}
			return ""
		}
	}
	return ""
}
