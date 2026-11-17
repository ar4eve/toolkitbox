package scanner

import (
	"path/filepath"
	"testing"
	"unicode/utf8"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func TestStripJSONComments(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantClean   string
		wantComment bool
	}{
		{
			name:        "plain json untouched",
			input:       `{"a": 1}`,
			wantClean:   `{"a": 1}`,
			wantComment: false,
		},
		{
			name:        "line comment removed",
			input:       "{\n  // note\n  \"a\": 1\n}",
			wantClean:   "{\n  \n  \"a\": 1\n}",
			wantComment: true,
		},
		{
			name:        "block comment removed",
			input:       "{\"a\": /* x */ 1}",
			wantClean:   "{\"a\":  1}",
			wantComment: true,
		},
		{
			name:        "slashes inside string kept",
			input:       `{"url": "https://example.com"}`,
			wantClean:   `{"url": "https://example.com"}`,
			wantComment: false,
		},
		{
			name:        "escaped quote inside string",
			input:       `{"s": "a\"// b"}`,
			wantClean:   `{"s": "a\"// b"}`,
			wantComment: false,
		},
		{
			name:        "backslash before quote",
			input:       `{"s": "\\", "u": "//"}`,
			wantClean:   `{"s": "\\", "u": "//"}`,
			wantComment: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, has := stripJSONComments(tt.input)
			if got != tt.wantClean {
				t.Errorf("clean = %q, want %q", got, tt.wantClean)
			}
			if has != tt.wantComment {
				t.Errorf("hasComments = %v, want %v", has, tt.wantComment)
			}
		})
	}
}

func TestFindRootKey(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{`{"mcpServers": {}}`, "mcpServers"},
		{`{"servers": {}}`, "servers"},
		{`{"mcp": {}}`, "mcp"},
		{`{"mcp_servers": {}}`, "mcp_servers"},
		{`{"unrelated": {"x": 1}}`, ""},
	}
	for _, tc := range cases {
		data, _, err := decodeJSON([]byte(tc.input), false)
		if err != nil {
			t.Fatalf("decode %s: %v", tc.input, err)
		}
		if got := findRootKey(data); got != tc.want {
			t.Errorf("findRootKey(%s) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestDecodeConfigFormats(t *testing.T) {
	yamlDoc := []byte("mcpServers:\n  git:\n    command: uvx\n")
	data, _, err := decodeConfig(yamlDoc, config.FormatYAML)
	if err != nil {
		t.Fatalf("yaml decode: %v", err)
	}
	if findRootKey(data) != "mcpServers" {
		t.Fatal("yaml root key not found")
	}

	tomlDoc := []byte("[mcp_servers.files]\ncommand = \"python\"\n")
	data, _, err = decodeConfig(tomlDoc, config.FormatTOML)
	if err != nil {
		t.Fatalf("toml decode: %v", err)
	}
	if findRootKey(data) != "mcp_servers" {
		t.Fatal("toml root key not found")
	}

	if _, _, err := decodeConfig([]byte("not json"), config.FormatJSON); err == nil {
		t.Fatal("expected json decode error")
	}
}

func TestDecodeJSONEmptyContentIsEmptyObject(t *testing.T) {
	for _, input := range []string{"", "   \n\t"} {
		data, _, err := decodeJSON([]byte(input), false)
		if err != nil {
			t.Errorf("empty JSON %q should not error: %v", input, err)
			continue
		}
		if data == nil || len(data) != 0 {
			t.Errorf("empty JSON %q should decode to an empty object, got %v", input, data)
		}
	}
}

func TestEmptyConfigFileIsNotAScanError(t *testing.T) {
	home := t.TempDir()
	writeTestFile(t, filepath.Join(home, ".cursor", "mcp.json"), "")

	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	for _, e := range sc.Errors() {
		if e.Tool == "cursor" {
			t.Errorf("empty config should not produce a scan error: %v", e.Err)
		}
	}
	for _, tool := range sc.Tools() {
		if tool.Name == "cursor" && len(tool.MCPServers) != 0 {
			t.Errorf("empty config should yield no servers, got %+v", tool.MCPServers)
		}
	}
}

func TestParseServerEntriesSafeAndCorrect(t *testing.T) {
	raw := map[string]any{
		"good": map[string]any{
			"command": "npx",
			"args":    []any{"-y", float64(3), "pkg"},
			"env":     map[string]any{"KEY": "value", "N": float64(5)},
		},
		"cmd-fallback": map[string]any{"cmd": "run-me"},
		"disabled-flag": map[string]any{
			"command":  "x",
			"disabled": true,
		},
		"enabled-flag": map[string]any{
			"command": "y",
			"enabled": false,
		},
		"not-an-object": "garbage",
		"nested-bad":    map[string]any{"command": []any{"not", "string"}},
	}

	servers := parseServerEntries(raw, "claude", false)
	if len(servers) != 5 {
		t.Fatalf("expected 5 servers (scalar entry skipped), got %d", len(servers))
	}
	byName := map[string]config.MCPServer{}
	for _, s := range servers {
		byName[s.Name] = s
	}

	good := byName["good"]
	if good.Command != "npx" || good.Tool != "claude" || !good.Enabled {
		t.Errorf("good server parsed wrong: %+v", good)
	}
	if len(good.Args) != 3 || good.Args[1] != "3" {
		t.Errorf("args coercion wrong: %+v", good.Args)
	}
	if good.Env["KEY"] != "value" || good.Env["N"] != "5" {
		t.Errorf("env coercion wrong: %+v", good.Env)
	}

	if byName["cmd-fallback"].Command != "run-me" {
		t.Error("cmd fallback not applied")
	}
	if byName["disabled-flag"].Enabled {
		t.Error("disabled flag should yield Enabled=false")
	}
	if byName["enabled-flag"].Enabled {
		t.Error("enabled:false must yield Enabled=false")
	}
	if byName["nested-bad"].Command != "not" || len(byName["nested-bad"].Args) != 1 || byName["nested-bad"].Args[0] != "string" {
		t.Errorf("array-style command should split into command+args: %+v", byName["nested-bad"])
	}
}

func TestExtractSkillDescription(t *testing.T) {
	frontmatter := []byte("---\nname: web\ndescription: Builds responsive UI layouts\n---\n\n# Web\n")
	if got := extractSkillDescription(frontmatter); got != "Builds responsive UI layouts" {
		t.Errorf("frontmatter description = %q", got)
	}

	h1 := []byte("# My Skill Title\nbody")
	if got := extractSkillDescription(h1); got != "My Skill Title" {
		t.Errorf("h1 description = %q", got)
	}

	long := make([]rune, 150)
	for i := range long {
		long[i] = 'α'
	}
	got := extractSkillDescription([]byte("# " + string(long)))
	runes := []rune(got)
	if len(runes) > 103 {
		t.Errorf("truncation failed: %d runes", len(runes))
	}
	if !utf8.ValidString(got) {
		t.Errorf("truncation produced invalid utf-8")
	}

	empty := extractSkillDescription([]byte("no heading here"))
	if empty != "" {
		t.Errorf("expected empty description, got %q", empty)
	}
}
