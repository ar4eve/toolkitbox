package scanner

import (
	"encoding/json"
	"fmt"
	"strings"

	toml "github.com/pelletier/go-toml/v2"
	"github.com/ar4eve/toolkitbox/internal/config"
	"gopkg.in/yaml.v3"
)

var mcpRootKeys = []string{"mcpServers", "mcp_servers", "mcp", "extensions", "context_servers", "servers"}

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

	server.Env = firstStringMap(fields, "env", "envs", "environment")
	server.URL = firstString(fields, "url", "serverUrl", "uri", "httpUrl")
	// Remote auth headers (Bearer/API keys). Values are masked in the TUI.
	server.Headers = firstStringMap(fields, "headers")

	hasStateKey := false
	if toolName == "copilot" {
		// Upstream IGNORES "disabled":true (open bug); the working lever
		// is tools:[] (no tools) vs absent/["*"] (all tools).
		if tools, ok := fields["tools"].([]any); ok {
			server.Enabled = len(tools) > 0
			hasStateKey = true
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
