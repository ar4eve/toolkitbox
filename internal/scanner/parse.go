package scanner

import (
	"encoding/json"
	"fmt"
	"strings"

	toml "github.com/pelletier/go-toml/v2"
	"github.com/toolkitbox/toolkitbox/internal/config"
	"gopkg.in/yaml.v3"
)

var mcpRootKeys = []string{"mcpServers", "mcp_servers", "mcp", "servers"}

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
	case config.FormatJSON:
		data, hadComments, err = decodeJSON(content, false)
	case config.FormatJSONC:
		data, hadComments, err = decodeJSON(content, true)
	case config.FormatYAML:
		data, err = decodeYAML(content)
	case config.FormatTOML:
		data, err = decodeTOML(content)
	default:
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
		out = append(out, fmt.Sprintf("%v", item))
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
		out[k] = fmt.Sprintf("%v", val)
	}
	return out
}

func parseServerEntries(entries map[string]any, toolName string, disabledKey bool) []config.MCPServer {
	servers := make([]config.MCPServer, 0, len(entries))
	for name, raw := range entries {
		fields, ok := asObject(raw)
		if !ok {
			continue
		}
		server := config.MCPServer{
			Name:    name,
			Tool:    toolName,
			Enabled: true,
		}
		if cmd, ok := fields["command"].(string); ok {
			server.Command = cmd
		} else if cmd, ok := fields["cmd"].(string); ok {
			server.Command = cmd
		}
		server.Args = coerceStringSlice(fields["args"])
		server.Env = coerceStringMap(fields["env"])

		if disabledKey {
			if disabled, ok := fields["disabled"].(bool); ok {
				server.Enabled = !disabled
			}
		} else {
			if enabled, ok := fields["enabled"].(bool); ok {
				server.Enabled = enabled
			} else if disabled, ok := fields["disabled"].(bool); ok {
				server.Enabled = !disabled
			}
		}
		servers = append(servers, server)
	}
	return servers
}

func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max]) + "..."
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
