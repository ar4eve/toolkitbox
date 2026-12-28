// Package capabilities summarizes what an MCP server definition can reach
// without running it. It intentionally reports names and shapes, never secret
// values, and gives the TUI and audit report a plain-language capability card.
package capabilities

import (
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/secrets"
)

var windowsDrivePath = regexp.MustCompile(`^[A-Za-z]:[\\/]`)

// Summary is a read-only, best-effort capability view of one MCP server.
// Process access is declared by the config; filesystem paths are heuristic
// references found in arguments; toolkitbox cannot sandbox what it launches.
type Summary struct {
	Transport        string   `json:"transport"`
	Process          string   `json:"process,omitempty"`
	Network          bool     `json:"network,omitempty"`
	Hosts            []string `json:"hosts,omitempty"`
	EnvKeys          []string `json:"env_keys,omitempty"`
	HeaderKeys       []string `json:"header_keys,omitempty"`
	PathRefs         []string `json:"path_refs,omitempty"`
	ToolScope        string   `json:"tool_scope"`
	ToolScopeDetail  string   `json:"tool_scope_detail"`
	Unrestricted     bool     `json:"unrestricted_process,omitempty"`
	Capabilities     []string `json:"capabilities"`
	Warnings         []string `json:"warnings,omitempty"`
	PlaintextSecrets bool     `json:"plaintext_secrets,omitempty"`
}

// Analyze builds the capability summary for a server definition.
func Analyze(m config.MCPServer) Summary {
	s := Summary{
		Transport:    "none",
		ToolScope:    "all",
		Capabilities: []string{},
	}
	var capsOut []string
	if strings.TrimSpace(m.Command) != "" {
		proc := filepath.Base(strings.Fields(strings.TrimSpace(m.Command))[0])
		if proc == "." || proc == string(filepath.Separator) || proc == "" {
			proc = strings.TrimSpace(m.Command)
		}
		s.Transport = "local process"
		s.Process = proc
		s.Unrestricted = true
		capsOut = append(capsOut, "starts local process "+proc+" (not sandboxed)")
	}
	if strings.TrimSpace(m.URL) != "" {
		host := ""
		if u, err := url.Parse(strings.TrimSpace(m.URL)); err == nil {
			host = strings.ToLower(u.Hostname())
			s.Network = true
			if host != "" {
				s.Hosts = append(s.Hosts, host)
				if u.Scheme == "http" && host != "localhost" && host != "127.0.0.1" && host != "::1" {
					s.Warnings = append(s.Warnings, "remote endpoint uses plain HTTP; prefer HTTPS")
				}
			} else if u.Scheme == "http" {
				s.Warnings = append(s.Warnings, "remote endpoint uses plain HTTP; prefer HTTPS")
			}
		}
		if s.Transport == "none" {
			s.Transport = "remote URL"
		}
		if len(s.Hosts) > 0 {
			capsOut = append(capsOut, "connects to "+strings.Join(s.Hosts, ", "))
		} else if s.Network {
			capsOut = append(capsOut, "connects to a remote endpoint")
		}
	}
	if len(m.Env) > 0 {
		s.EnvKeys = sortedKeys(m.Env)
		capsOut = append(capsOut, fmt.Sprintf("reads %d environment variable(s)", len(s.EnvKeys)))
	}
	if len(m.Headers) > 0 {
		s.HeaderKeys = sortedKeys(m.Headers)
		capsOut = append(capsOut, fmt.Sprintf("sends %d custom request header(s)", len(s.HeaderKeys)))
	}
	s.PathRefs = pathRefs(m.Args)
	if len(s.PathRefs) > 0 {
		capsOut = append(capsOut, fmt.Sprintf("references %d local path(s)", len(s.PathRefs)))
	}

	switch {
	case len(m.Tools) > 0 && len(m.ExcludeTools) > 0:
		s.ToolScope = "allow-list and deny-list"
		s.ToolScopeDetail = fmt.Sprintf("%d allowed · %d excluded", len(m.Tools), len(m.ExcludeTools))
		capsOut = append(capsOut, "exposes "+s.ToolScopeDetail)
	case len(m.Tools) > 0:
		s.ToolScope = "allow-list"
		s.ToolScopeDetail = fmt.Sprintf("%d allowed", len(m.Tools))
		capsOut = append(capsOut, "exposes "+s.ToolScopeDetail)
	case len(m.ExcludeTools) > 0:
		s.ToolScope = "deny-list"
		s.ToolScopeDetail = fmt.Sprintf("%d excluded", len(m.ExcludeTools))
		capsOut = append(capsOut, "exposes all except "+s.ToolScopeDetail)
	default:
		s.ToolScope = "all"
		s.ToolScopeDetail = "all server tools exposed"
		capsOut = append(capsOut, "exposes all server tools")
		s.Warnings = append(s.Warnings, "exposes every tool the server offers; use an allow-list to narrow access")
	}

	// Secret presence is reported by location only; values never enter Summary.
	plaintext := []string{}
	for _, k := range sortedKeys(m.Env) {
		if secrets.LooksLikeSecret(k, m.Env[k]) {
			plaintext = append(plaintext, "env "+k)
		}
	}
	for _, k := range sortedKeys(m.Headers) {
		if secrets.LooksLikeSecret(k, m.Headers[k]) {
			plaintext = append(plaintext, "header "+k)
		}
	}
	if len(secrets.ScanArgs(m.Args)) > 0 {
		plaintext = append(plaintext, "arguments")
	}
	if len(secrets.ScanURL(m.URL)) > 0 {
		plaintext = append(plaintext, "URL")
	}
	if len(plaintext) > 0 {
		s.PlaintextSecrets = true
		s.Warnings = append(s.Warnings, "plaintext credential detected in "+strings.Join(dedupe(plaintext), ", ")+"; use an environment variable reference and rotate it")
	}
	if riskyProcess(m) != "" {
		s.Warnings = append(s.Warnings, riskyProcess(m))
	}
	s.Capabilities = dedupe(capsOut)
	s.Warnings = dedupe(s.Warnings)
	return s
}

func sortedKeys(m map[string]string) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func dedupe(items []string) []string {
	if len(items) < 2 {
		return items
	}
	seen := make(map[string]bool, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}

func pathRefs(args []string) []string {
	const maxPaths = 12
	seen := make(map[string]bool)
	var out []string
	add := func(v string) {
		v = strings.TrimSpace(strings.Trim(v, `"'`))
		if v == "" || len(v) > 240 || seen[v] {
			return
		}
		seen[v] = true
		out = append(out, v)
	}
	for _, arg := range args {
		candidate := arg
		if strings.Contains(candidate, "=") {
			candidate = candidate[strings.LastIndex(candidate, "=")+1:]
		}
		candidate = strings.Trim(candidate, `"'`)
		if isPathLike(candidate) {
			add(candidate)
		}
	}
	sort.Strings(out)
	if len(out) > maxPaths {
		out = out[:maxPaths]
	}
	return out
}

func isPathLike(v string) bool {
	if v == "" || strings.Contains(v, "://") || strings.HasPrefix(v, "-") {
		return false
	}
	if v == "/" || v == "." || v == ".." {
		return false
	}
	return strings.HasPrefix(v, "~/") || strings.HasPrefix(v, "./") || strings.HasPrefix(v, "../") ||
		strings.HasPrefix(v, "/") || windowsDrivePath.MatchString(v)
}

func riskyProcess(m config.MCPServer) string {
	if m.Command == "" {
		return ""
	}
	joined := strings.ToLower(m.Command + " " + strings.Join(m.Args, " "))
	if strings.Contains(joined, "curl") && strings.Contains(joined, "|") && strings.Contains(joined, "sh") {
		return "command pipes a download into a shell; review before running"
	}
	base := strings.ToLower(filepath.Base(strings.Fields(strings.TrimSpace(m.Command))[0]))
	if base == "npx" || base == "pnpm" || base == "bunx" || base == "uvx" {
		for _, arg := range m.Args {
			if strings.HasPrefix(arg, "-") || arg == "" {
				continue
			}
			if strings.Contains(arg, "@latest") {
				return fmt.Sprintf("unpinned %s package %q uses @latest; pin an explicit version", base, arg)
			}
			if base == "npx" || base == "pnpm" || base == "bunx" {
				if at := strings.LastIndex(arg, "@"); at <= 0 {
					return fmt.Sprintf("unpinned %s package %q has no version; pin @version", base, arg)
				}
			}
			if base == "uvx" || base == "pipx" {
				if strings.Contains(strings.ToLower(arg), "latest") {
					return fmt.Sprintf("unpinned %s package %q uses latest; pin an explicit version", base, arg)
				}
			}
			return ""
		}
	}
	return ""
}
