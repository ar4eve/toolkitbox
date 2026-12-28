package scanner

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ar4eve/toolkitbox/internal/config"
	toml "github.com/pelletier/go-toml/v2"
	"gopkg.in/yaml.v3"
)

var mcpRootKeys = []string{"mcpServers", "mcp_servers", "mcp", "extensions", "context_servers", "servers", "amp.mcpServers"}

func findRootKey(data map[string]any) string {
	for _, key := range mcpRootKeys {
		if _, ok := data[key]; ok {
			return key
		}
	}
	return ""
}

func stripJSONComments(content string) (string, bool) {
	var b strings.Builder
	b.Grow(len(content))
	inString := false
	escaped := false
	hasComments := false
	i := 0
	for i < len(content) {
		c := content[i]
		if inString {
			b.WriteByte(c)
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
			i++
			continue
		}
		switch {
		case c == '"':
			inString = true
			b.WriteByte(c)
			i++
		case c == '/' && i+1 < len(content) && content[i+1] == '/':
			hasComments = true
			for i < len(content) && content[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(content) && content[i+1] == '*':
			hasComments = true
			i += 2
			for i < len(content) {
				if content[i] == '*' && i+1 < len(content) && content[i+1] == '/' {
					i += 2
					break
				}
				i++
			}
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String(), hasComments
}

// normalizeJSON5 handles the JSON5 subset used by agent configs: single
// quoted strings, unquoted object keys, and trailing commas. It returns
// changed=true when normalization was needed; callers treat that like
// comments so writes never destroy the original JSON5 formatting.
func normalizeJSON5(raw string) (string, bool) {
	var b strings.Builder
	b.Grow(len(raw) + 16)
	changed := false
	i := 0
	for i < len(raw) {
		c := raw[i]
		switch {
		case c == '"':
			b.WriteByte(c)
			i++
			for i < len(raw) {
				b.WriteByte(raw[i])
				if raw[i] == '\\' && i+1 < len(raw) {
					i++
					b.WriteByte(raw[i])
					i++
					continue
				}
				if raw[i] == '"' {
					i++
					break
				}
				i++
			}
		case c == '\'':
			changed = true
			b.WriteByte('"')
			i++
			for i < len(raw) {
				ch := raw[i]
				if ch == '\\' && i+1 < len(raw) {
					n := raw[i+1]
					switch n {
					case '\'':
						b.WriteByte('\'')
					case '"':
						b.WriteString(`\"`)
					default:
						b.WriteByte('\\')
						b.WriteByte(n)
					}
					i += 2
					continue
				}
				if ch == '\'' {
					b.WriteByte('"')
					i++
					break
				}
				if ch == '"' {
					b.WriteString(`\"`)
				} else {
					b.WriteByte(ch)
				}
				i++
			}
		case isJSON5IdentStart(c):
			start := i
			i++
			for i < len(raw) && isJSON5IdentPart(raw[i]) {
				i++
			}
			j := i
			for j < len(raw) && (raw[j] == ' ' || raw[j] == '\t' || raw[j] == '\n' || raw[j] == '\r') {
				j++
			}
			if j < len(raw) && raw[j] == ':' {
				changed = true
				b.WriteByte('"')
				b.WriteString(raw[start:i])
				b.WriteByte('"')
			} else {
				b.WriteString(raw[start:i])
			}
		case c == ',':
			j := i + 1
			for j < len(raw) && (raw[j] == ' ' || raw[j] == '\t' || raw[j] == '\n' || raw[j] == '\r') {
				j++
			}
			if j < len(raw) && (raw[j] == '}' || raw[j] == ']') {
				changed = true
				i++
				continue
			}
			b.WriteByte(c)
			i++
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String(), changed
}

func isJSON5IdentStart(c byte) bool {
	return c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isJSON5IdentPart(c byte) bool {
	return isJSON5IdentStart(c) || (c >= '0' && c <= '9') || c == '-' || c == '.'
}

func decodeJSON(content []byte, allowComments bool) (map[string]any, bool, error) {
	raw := string(content)
	hadComments := false
	if allowComments {
		raw, hadComments = stripJSONComments(raw)
	}
	// Empty (or comment-only) configs mean "no servers", matching the YAML
	// and TOML decoders. Without this, a 0-byte config produced a scan error.
	// hadComments is preserved so toggles still refuse to rewrite such files.
	if strings.TrimSpace(raw) == "" {
		return map[string]any{}, hadComments, nil
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		if norm, changed := normalizeJSON5(raw); changed {
			if err2 := json.Unmarshal([]byte(norm), &data); err2 == nil {
				return data, true, nil
			}
		}
		return nil, hadComments, err
	}
	return data, hadComments, nil
}

func decodeYAML(content []byte) (map[string]any, error) {
	var data map[string]any
	if err := yaml.Unmarshal(content, &data); err != nil {
		return nil, err
	}
	if data == nil {
		data = map[string]any{}
	}
	return data, nil
}

func decodeTOML(content []byte) (map[string]any, error) {
	var data map[string]any
	if err := toml.Unmarshal(content, &data); err != nil {
		return nil, err
	}
	if data == nil {
		data = map[string]any{}
	}
	return data, nil
}

func decodeConfig(content []byte, format config.Format) (data map[string]any, hadComments bool, err error) {
	switch format {
	case config.FormatYAML:
		data, err = decodeYAML(content)
	case config.FormatTOML:
		data, err = decodeTOML(content)
	default:
		// JSON and JSONC: strip comments for scanning. hadComments is
		// tracked so writes can refuse to destroy them.
		data, hadComments, err = decodeJSON(content, true)
	}
	return data, hadComments, err
}

func asObject(v any) (map[string]any, bool) {
	obj, ok := v.(map[string]any)
	return obj, ok
}

func coerceStringSlice(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		// Strict: only scalars become args. Nested maps/slices would
		// otherwise stringify into garbage like "map[...]" or "[...]".
		switch t := item.(type) {
		case string:
			out = append(out, t)
		case bool, float64, int, int64, json.Number:
			out = append(out, fmt.Sprintf("%v", item))
		default:
			continue
		}
	}
	return out
}

func coerceStringMap(v any) map[string]string {
	obj, ok := asObject(v)
	if !ok {
		return nil
	}
	out := make(map[string]string, len(obj))
	for k, val := range obj {
		// Strict: only scalars become env values; nested objects are
		// skipped instead of stringified into "map[...]".
		switch val.(type) {
		case string, bool, float64, int, int64, json.Number:
			out[k] = fmt.Sprintf("%v", val)
		default:
			continue
		}
	}
	return out
}

// parseServerEntries accepts both map-shaped configs (name -> entry,
// the common shape) and list-shaped configs (entries with a "name"
// field, e.g. Continue.dev).
func parseServerEntries(raw any, toolName string, disabledKey bool) []config.MCPServer {
	switch entries := raw.(type) {
	case map[string]any:
		servers := make([]config.MCPServer, 0, len(entries))
		for name, entry := range entries {
			fields, ok := asObject(entry)
			if !ok {
				continue
			}
			if server, ok := parseServerEntry(fields, name, toolName, disabledKey); ok {
				servers = append(servers, server)
			}
		}
		return servers
	case []any:
		servers := make([]config.MCPServer, 0, len(entries))
		for _, entry := range entries {
			fields, ok := asObject(entry)
			if !ok {
				continue
			}
			name, _ := fields["name"].(string)
			if name == "" {
				continue
			}
			if server, ok := parseServerEntry(fields, name, toolName, disabledKey); ok {
				servers = append(servers, server)
			}
		}
		return servers
	default:
		return nil
	}
}

// parseServerEntry decodes one server definition, tolerating field
// aliases across tools (cmd, envs, environment, serverUrl, uri,
// httpUrl, array-style command). Entries with no addressable payload
// (no command/url/state key) are skipped — e.g. Zed extension stubs.
// ParseServerEntry parses one raw server map using the same aliases and
// normalization the scanner applies (used by the TUI JSON import flow).
func ParseServerEntry(fields map[string]any, name, toolName string) config.MCPServer {
	srv, _ := parseServerEntry(fields, name, toolName, false)
	return srv
}

func parseServerEntry(fields map[string]any, name, toolName string, disabledKey bool) (config.MCPServer, bool) {
	server := config.MCPServer{
		Name:    name,
		Tool:    toolName,
		Enabled: true,
	}

	switch cmd := fields["command"].(type) {
	case string:
		if cmd == "" {
			if c, ok := fields["cmd"].(string); ok {
				server.Command = c
			}
		} else {
			server.Command = cmd
		}
	case []any:
		// OpenCode/Kilo style: command is an array, no separate args.
		parts := coerceStringSlice(cmd)
		if len(parts) > 0 {
			server.Command = parts[0]
			server.Args = parts[1:]
		}
	case map[string]any:
		// Legacy Zed context_servers shape: command: {path, args, env}.
		if p, ok := cmd["path"].(string); ok {
			server.Command = p
		}
		if args := coerceStringSlice(cmd["args"]); len(args) > 0 {
			server.Args = append(server.Args, args...)
		}
		if env := coerceStringMap(cmd["env"]); len(env) > 0 {
			server.Env = env
		}
	default:
		if cmd, ok := fields["cmd"].(string); ok {
			server.Command = cmd
		}
	}
	// Merge any explicit `args` field. When `command` was an array
	// the tail already seeded Args; otherwise this is the sole source.
	if extra := coerceStringSlice(fields["args"]); extra != nil {
		server.Args = append(server.Args, extra...)
	}

	legacyEnv := server.Env
	env := firstStringMap(fields, "env", "envs", "environment")
	if len(legacyEnv) > 0 {
		if env == nil {
			env = map[string]string{}
		}
		for k, v := range legacyEnv {
			if _, ok := env[k]; !ok {
				env[k] = v
			}
		}
	}
	// Codex: env_vars lists environment variables passed through by
	// name. Represent them as references so they render and never get
	// flagged as literal credentials.
	if vars, ok := fields["env_vars"].([]any); ok {
		if env == nil {
			env = map[string]string{}
		}
		for _, raw := range vars {
			if v, ok := raw.(string); ok && v != "" {
				if _, exists := env[v]; !exists {
					env[v] = "${" + v + "}"
				}
			}
		}
	}
	server.Env = env
	server.URL = firstString(fields, "httpUrl", "serverUrl", "url", "uri")
	// Remote auth headers (Bearer/API keys). Values are masked in the TUI.
	// Codex uses http_headers for literal headers, env_http_headers
	// (header -> env var name), and bearer_token_env_var / bearer_token.
	server.Headers = parseRemoteHeaders(fields)
	// Per-server tool allow/deny filters (tool-budget lever). Gemini/Qwen
	// use includeTools/excludeTools; Copilot uses tools[] as its allow gate.
	if toolName != "copilot" {
		server.Tools = firstStringSlice(fields, "includeTools", "include_tools", "allowed_tools", "enabled_tools")
		server.ExcludeTools = firstStringSlice(fields, "excludeTools", "exclude_tools", "disabled_tools")
	}

	hasStateKey := false
	if toolName == "copilot" {
		// Upstream IGNORES "disabled":true (open bug); the working lever
		// is tools:[] (no tools) vs absent/["*"] (all tools). Non-empty
		// non-wildcard lists double as the allow-list.
		if tools, ok := fields["tools"].([]any); ok {
			names := coerceStringSlice(tools)
			server.Enabled = len(names) > 0
			hasStateKey = true
			if len(names) > 0 && (len(names) != 1 || names[0] != "*") {
				server.Tools = names
			}
		}
	} else if disabledKey {
		if disabled, ok := fields["disabled"].(bool); ok {
			server.Enabled = !disabled
			hasStateKey = true
		}
	} else {
		if enabled, ok := fields["enabled"].(bool); ok {
			server.Enabled = enabled
			hasStateKey = true
		} else if disabled, ok := fields["disabled"].(bool); ok {
			server.Enabled = !disabled
			hasStateKey = true
		}
	}

	if server.Command == "" && server.URL == "" && !hasStateKey {
		return config.MCPServer{}, false
	}
	return server, true
}

func firstString(fields map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := fields[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func firstStringMap(fields map[string]any, keys ...string) map[string]string {
	for _, k := range keys {
		if m := coerceStringMap(fields[k]); m != nil {
			return m
		}
	}
	return nil
}

// firstStringSlice returns the first string array among keys, trimmed and
// de-duplicated while preserving order.
func firstStringSlice(fields map[string]any, keys ...string) []string {
	for _, k := range keys {
		if arr := coerceStringSlice(fields[k]); len(arr) > 0 {
			return normalizeToolList(arr)
		}
	}
	return nil
}

// normalizeToolList trims, drops blanks, and removes duplicates while
// keeping the caller's order.
func normalizeToolList(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		name := strings.TrimSpace(raw)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// parseRemoteHeaders normalizes header fields across clients. Codex
// stores literal headers in http_headers, header->env-var maps in
// env_http_headers, and bearer tokens in bearer_token_env_var or
// bearer_token. References are rendered as ${VAR} so they stay visible
// as indirection and are never flagged as literal credentials.
func parseRemoteHeaders(fields map[string]any) map[string]string {
	headers := map[string]string{}
	for _, k := range []string{"headers", "http_headers"} {
		for hk, hv := range coerceStringMap(fields[k]) {
			if _, exists := headers[hk]; !exists {
				headers[hk] = hv
			}
		}
	}
	if envHeaders := coerceStringMap(fields["env_http_headers"]); envHeaders != nil {
		for hk, envName := range envHeaders {
			if _, exists := headers[hk]; !exists && envName != "" {
				headers[hk] = "${" + envName + "}"
			}
		}
	}
	_, hasAuth := headers["Authorization"]
	if !hasAuth {
		if envName, ok := fields["bearer_token_env_var"].(string); ok && envName != "" {
			headers["Authorization"] = "Bearer ${" + envName + "}"
		} else if tok, ok := fields["bearer_token"].(string); ok && tok != "" {
			headers["Authorization"] = "Bearer " + tok
		}
	}
	if len(headers) == 0 {
		return nil
	}
	return headers
}

func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max]) + "..."
}

// extractFrontmatterField returns the value of a top-level YAML
// frontmatter key (e.g. description, name, disabled) from a markdown
// file. Quotes are stripped; empty when absent.
func extractFrontmatterField(content []byte, key string) string {
	lines := strings.Split(string(content), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return ""
	}
	prefix := key + ":"
	for _, line := range lines[1:] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "---" {
			break
		}
		if v, ok := strings.CutPrefix(trimmed, prefix); ok {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}

func extractSkillDescription(content []byte) string {
	text := string(content)
	lines := strings.Split(text, "\n")
	inFrontmatter := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if i == 0 && trimmed == "---" {
			inFrontmatter = true
			continue
		}
		if inFrontmatter {
			if trimmed == "---" {
				inFrontmatter = false
				continue
			}
			if desc, ok := strings.CutPrefix(trimmed, "description:"); ok {
				desc = strings.Trim(strings.TrimSpace(desc), `"'`)
				if desc != "" {
					return truncateRunes(desc, 100)
				}
			}
			continue
		}
		if strings.HasPrefix(trimmed, "# ") {
			return truncateRunes(strings.TrimSpace(strings.TrimPrefix(trimmed, "#")), 100)
		}
	}
	return ""
}
