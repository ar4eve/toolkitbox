package scanner

import (
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func FuzzDecodeConfig(f *testing.F) {
	seeds := []string{
		`{"mcpServers":{"a":{"command":"npx"}}}`,
		"// comment\n{\"mcpServers\": {}}",
		"mcp_servers:\n  a:\n    command: npx\n",
		"[mcp_servers.a]\ncommand = \"npx\"\n",
		"\x00\xff not config",
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, format := range []config.Format{config.FormatJSON, config.FormatYAML, config.FormatTOML} {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("decodeConfig panicked for format %v: %v", format, r)
					}
				}()
				_, _, _ = decodeConfig(data, format)
			}()
		}
	})
}

func FuzzParseServerEntry(f *testing.F) {
	f.Add("github", "npx", "-y server", "https://example.com/mcp", "key=value")
	f.Add("s", "", "", "", "")
	f.Fuzz(func(t *testing.T, name, command, argsRaw, url, envRaw string) {
		fields := map[string]any{
			"command": command,
			"args":    strings.Fields(argsRaw),
			"url":     url,
			"env":     map[string]any{"X": envRaw},
		}
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("parseServerEntry panicked: %v", r)
			}
		}()
		_, _ = parseServerEntry(fields, name, "claude", false)
		_, _ = parseServerEntry(fields, name, "opencode", false)
	})
}
