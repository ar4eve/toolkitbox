package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestMCPServerKeyDisambiguatesScopeAndSource(t *testing.T) {
	a := MCPServer{Tool: "claude", Name: "x", Scope: "global", SourcePath: "/h/.claude.json"}
	b := MCPServer{Tool: "claude", Name: "x", Scope: "local", SourcePath: "/h/.claude.json"}
	c := MCPServer{Tool: "claude", Name: "x", Scope: "project", SourcePath: "/repo/.mcp.json"}
	d := MCPServer{Tool: "cursor", Name: "x", Scope: "global", SourcePath: "/h/.claude.json"}
	seen := map[string]bool{}
	for _, m := range []MCPServer{a, b, c, d} {
		seen[m.Key()] = true
	}
	if len(seen) != 4 {
		t.Errorf("keys collided: %v", seen)
	}
	emptyScope := MCPServer{Tool: "claude", Name: "x", SourcePath: "/h/.claude.json"}
	global := MCPServer{Tool: "claude", Name: "x", Scope: "global", SourcePath: "/h/.claude.json"}
	if emptyScope.Key() != global.Key() {
		t.Error("empty scope should default to global")
	}
}

func TestExpandPath(t *testing.T) {
	home := "/Users/test"
	cases := map[string]string{
		"":                 "",
		"~":                home,
		"~/.claude.json":   filepath.Join(home, ".claude.json"),
		"/abs/path/config": "/abs/path/config",
	}
	for in, want := range cases {
		if got := ExpandPath(home, in); got != want {
			t.Errorf("ExpandPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestToolDefinitionsCountAndLookup(t *testing.T) {
	if len(ToolDefinitions) != 26 {
		t.Errorf("ToolDefinitions = %d, want 26", len(ToolDefinitions))
	}
	if FindToolByName("claude") == nil {
		t.Error("claude tool missing")
	}
	if FindToolByName("nope") != nil {
		t.Error("unknown tool should return nil")
	}
	seen := map[string]bool{}
	for _, def := range ToolDefinitions {
		if seen[def.Name] {
			t.Errorf("duplicate tool name %q", def.Name)
		}
		seen[def.Name] = true
	}
}

func TestEnsureDirsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not honor POSIX directory permission bits")
	}
	home := t.TempDir()
	if err := EnsureDirs(home); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(BackupsDir(home))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("backup dir should not be group/world accessible: %v", fi.Mode().Perm())
	}
}
