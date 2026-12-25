package config

import (
	"os"
	"path/filepath"
)

// ProjectRelPaths maps tool name → possible project-relative config files.
// Checked in order; first existing file wins per tool. Paths are relative to
// the project root (git repo root, else cwd).
var ProjectRelPaths = map[string][]string{
	"claude":      {".mcp.json", ".claude.json"},
	"opencode":    {"opencode.json", "opencode.jsonc", ".opencode.json"},
	"cursor":      {".cursor/mcp.json", ".cursor/mcp.jsonc"},
	"gemini":      {".gemini/settings.json"},
	"codex":       {".codex/config.toml"},
	"cline":       {".cline/mcp.json", ".cline/mcp_settings.json"},
	"windsurf":    {".windsurf/mcp.json", ".codeium/windsurf/mcp_config.json"},
	"qwen":        {".qwen/settings.json"},
	"continue":    {".continue/config.yaml", ".continue/config.yml"},
	"amazonq":     {".aws/amazonq/mcp.json", ".amazonq/mcp.json"},
	"goose":       {".goose/config.yaml", "goose.yaml"},
	"trae":        {".trae/mcp.json"},
	"zed":         {".zed/settings.json"},
	"crush":       {".crush/crush.json", "crush.json"},
	"kilo":        {".kilo/kilo.json", "kilo.json"},
	"roo":         {".roo/mcp_settings.json", ".roo/cline_mcp_settings.json"},
	"copilot":     {".copilot/mcp-config.json", ".github/copilot/mcp.json", ".vscode/mcp.json"},
	"antigravity": {".agents/mcp_config.json"},
	"kiro":        {".kiro/settings/mcp.json"},
	"junie":       {".junie/mcp/mcp.json"},
	"warp":        {".warp/.mcp.json"},
	"openhands":   {".openhands/mcp.json"},
	"amp":         {".amp/settings.json"},
	"vibe":        {".vibe/config.toml"},
}

// FindProjectRoot walks upward from start looking for a .git directory.
// Returns the repo root, or "" when none is found (callers then skip
// project-scope merging). Never walks past the home directory, so running
// in $HOME or /tmp can't misclassify stray dotfiles as project configs.
func FindProjectRoot(start string) string {
	if start == "" {
		if wd, err := os.Getwd(); err == nil {
			start = wd
		} else {
			return ""
		}
	}
	abs, err := filepath.Abs(start)
	if err != nil {
		abs = start
	}
	cur := abs
	for {
		if fi, err := os.Stat(filepath.Join(cur, ".git")); err == nil && fi.IsDir() {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return ""
		}
		// stop at home — don't walk past global config area
		if home, _ := os.UserHomeDir(); home != "" && cur == home {
			return ""
		}
		cur = parent
	}
}

// ResolveProjectPaths returns per-tool absolute paths for any project configs
// that exist. The key is tool name, value is the absolute path that exists.
func ResolveProjectPaths(projectRoot string) map[string]string {
	out := map[string]string{}
	for tool, rels := range ProjectRelPaths {
		for _, rel := range rels {
			abs := filepath.Join(projectRoot, filepath.FromSlash(rel))
			if fileExists(abs) {
				out[tool] = abs
				break
			}
		}
	}
	return out
}

// isSubPath reports whether child is under (or equal to) parent after cleaning.
