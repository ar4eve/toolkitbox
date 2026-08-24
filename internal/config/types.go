package config

import (
	"os"
	"path/filepath"
	"strings"
)

type Format string

const (
	FormatJSON  Format = "json"
	FormatJSONC Format = "jsonc"
	FormatYAML  Format = "yaml"
	FormatTOML  Format = "toml"
)

type Tool struct {
	Name              string      `json:"name" yaml:"name"`
	DisplayName       string      `json:"display_name" yaml:"display_name"`
	ConfigPath        string      `json:"config_path" yaml:"config_path"`
	MCPServers        []MCPServer `json:"mcp_servers" yaml:"mcp_servers"`
	Skills            []Skill     `json:"skills" yaml:"skills"`
	EnabledMCPCount   int         `json:"enabled_mcp_count" yaml:"enabled_mcp_count"`
	EnabledSkillCount int         `json:"enabled_skill_count" yaml:"enabled_skill_count"`
	HasConfigDrift    bool        `json:"has_config_drift" yaml:"has_config_drift"`
	Installed         bool        `json:"installed" yaml:"installed"`
}

type MCPServer struct {
	Name    string            `json:"name" yaml:"name"`
	Command string            `json:"command" yaml:"command"`
	Args    []string          `json:"args" yaml:"args"`
	Env     map[string]string `json:"env" yaml:"env"`
	Enabled bool              `json:"enabled" yaml:"enabled"`
	Tool    string            `json:"tool" yaml:"tool"`
	Drift   bool              `json:"drift" yaml:"drift"`
}

type Skill struct {
	Name        string `json:"name" yaml:"name"`
	Path        string `json:"path" yaml:"path"`
	Tool        string `json:"tool" yaml:"tool"`
	Enabled     bool   `json:"enabled" yaml:"enabled"`
	Description string `json:"description" yaml:"description"`
}

type ToolDefinition struct {
	Name          string
	DisplayName   string
	DefaultPath   string
	FallbackPaths []string
	Format        Format
	MCPPath       string
	SkillsPaths   []string
	DisabledKey   bool
}

var ToolDefinitions = []ToolDefinition{
	{
		Name:          "claude",
		DisplayName:   "Claude Code",
		DefaultPath:   "~/.claude.json",
		FallbackPaths: []string{"~/.claude/settings.json"},
		Format:        FormatJSON,
		MCPPath:       "~/.claude.json",
		SkillsPaths:   []string{"~/.claude/skills/"},
	},
	{
		Name:          "opencode",
		DisplayName:   "OpenCode",
		DefaultPath:   "~/.config/opencode/opencode.json",
		FallbackPaths: []string{"~/.config/opencode/config.json"},
		Format:        FormatJSON,
		MCPPath:       "~/.config/opencode/opencode.json",
		SkillsPaths:   []string{"~/.config/opencode/skills/", "~/.opencode/skills/"},
	},
	{
		Name:        "cursor",
		DisplayName: "Cursor",
		DefaultPath: "~/.cursor/mcp.json",
		Format:      FormatJSON,
		MCPPath:     "~/.cursor/mcp.json",
		DisabledKey: true,
	},
	{
		Name:        "gemini",
		DisplayName: "Gemini CLI",
		DefaultPath: "~/.gemini/settings.json",
		Format:      FormatJSON,
		MCPPath:     "~/.gemini/settings.json",
		SkillsPaths: []string{"~/.gemini/skills/"},
		DisabledKey: true,
	},
	{
		Name:        "codex",
		DisplayName: "Codex",
		DefaultPath: "~/.codex/config.toml",
		Format:      FormatTOML,
		MCPPath:     "~/.codex/config.toml",
		SkillsPaths: []string{"~/.codex/skills/"},
	},
	{
		Name:        "cline",
		DisplayName: "Cline",
		DefaultPath: "~/.cline/data/settings/cline_mcp_settings.json",
		Format:      FormatJSON,
		MCPPath:     "~/.cline/data/settings/cline_mcp_settings.json",
		DisabledKey: true,
	},
	{
		Name:        "windsurf",
		DisplayName: "Windsurf",
		DefaultPath: "~/.codeium/windsurf/mcp_config.json",
		Format:      FormatJSON,
		MCPPath:     "~/.codeium/windsurf/mcp_config.json",
		DisabledKey: true,
	},
	{
		Name:        "qwen",
		DisplayName: "Qwen Code",
		DefaultPath: "~/.qwen/settings.json",
		Format:      FormatJSON,
		MCPPath:     "~/.qwen/settings.json",
		DisabledKey: true,
	},
	{
		Name:          "continue",
		DisplayName:   "Continue.dev",
		DefaultPath:   "~/.continue/config.yaml",
		FallbackPaths: []string{"~/.continue/config.yml"},
		Format:        FormatYAML,
		MCPPath:       "~/.continue/config.yaml",
	},
	{
		Name:        "amazonq",
		DisplayName: "Amazon Q",
		DefaultPath: "~/.aws/amazonq/mcp.json",
		Format:      FormatJSON,
		MCPPath:     "~/.aws/amazonq/mcp.json",
		DisabledKey: true,
	},
	{
		Name:          "goose",
		DisplayName:   "Goose",
		DefaultPath:   "~/.config/goose/config.yaml",
		FallbackPaths: []string{"~/.goose/config.yaml"},
		Format:        FormatYAML,
		MCPPath:       "~/.config/goose/config.yaml",
	},
	{
		Name:        "trae",
		DisplayName: "Trae",
		DefaultPath: "~/.trae/mcp.json",
		Format:      FormatJSON,
		MCPPath:     "~/.trae/mcp.json",
		DisabledKey: true,
	},
}

func UserHome() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "."
	}
	return home
}

func ExpandPath(home, path string) string {
	if path == "" {
		return ""
	}
	if path == "~" {
		return home
	}
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, "~\\") {
		return filepath.Join(home, path[2:])
	}
	return path
}

func (t ToolDefinition) GetConfigPath(home string) string {
	return ExpandPath(home, t.DefaultPath)
}

func (t ToolDefinition) GetMCPServersPath(home string) string {
	return ExpandPath(home, t.MCPPath)
}

func (t ToolDefinition) GetSkillsPaths(home string) []string {
	paths := make([]string, 0, len(t.SkillsPaths))
	for _, p := range t.SkillsPaths {
		paths = append(paths, ExpandPath(home, p))
	}
	return paths
}

func (t ToolDefinition) PrimaryConfigExists(home string) bool {
	_, err := os.Stat(t.GetConfigPath(home))
	return err == nil
}

func (t ToolDefinition) ToolExists(home string) bool {
	if t.PrimaryConfigExists(home) {
		return true
	}
	for _, fallback := range t.FallbackPaths {
		if _, err := os.Stat(ExpandPath(home, fallback)); err == nil {
			return true
		}
	}
	return false
}

func FindToolByName(name string) *ToolDefinition {
	for i := range ToolDefinitions {
		if ToolDefinitions[i].Name == name {
			return &ToolDefinitions[i]
		}
	}
	return nil
}

func ToolkitDir(home string) string {
	return filepath.Join(home, ".toolkitbox")
}

func BackupsDir(home string) string {
	return filepath.Join(ToolkitDir(home), "backups")
}

func EnsureDirs(home string) error {
	return os.MkdirAll(BackupsDir(home), 0o755)
}
