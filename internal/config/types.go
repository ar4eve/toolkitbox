package config

import (
	"os"
	"path/filepath"

	"github.com/mitchellh/go-homedir"
)

// Tool represents an AI coding tool that can have MCP servers and skills
type Tool struct {
	Name              string      `json:"name" yaml:"name"`
	DisplayName       string      `json:"display_name" yaml:"display_name"`
	ConfigPath        string      `json:"config_path" yaml:"config_path"`
	FallbackPaths     []string    `json:"fallback_paths" yaml:"fallback_paths"`
	ConfigFormat      string      `json:"config_format" yaml:"config_format"` // json, yaml, toml
	MCPServers        []MCPServer `json:"mcp_servers" yaml:"mcp_servers"`
	Skills            []Skill     `json:"skills" yaml:"skills"`
	EnabledMCPCount   int         `json:"enabled_mcp_count" yaml:"enabled_mcp_count"`
	EnabledSkillCount int         `json:"enabled_skill_count" yaml:"enabled_skill_count"`
	ConfigHash        string      `json:"config_hash" yaml:"config_hash"`
	HasConfigDrift    bool        `json:"has_config_drift" yaml:"has_config_drift"`
}

// MCPServer represents an MCP server configuration
type MCPServer struct {
	Name    string            `json:"name" yaml:"name"`
	Command string            `json:"command" yaml:"command"`
	Args    []string          `json:"args" yaml:"args"`
	Env     map[string]string `json:"env" yaml:"env"`
	Enabled bool              `json:"enabled" yaml:"enabled"`
	Tool    string            `json:"tool" yaml:"tool"`
}

// Skill represents a skill installed for an AI tool
type Skill struct {
	Name        string `json:"name" yaml:"name"`
	Path        string `json:"path" yaml:"path"`
	Tool        string `json:"tool" yaml:"tool"`
	Enabled     bool   `json:"enabled" yaml:"enabled"`
	Description string `json:"description" yaml:"description"`
}

// ToolDefinition defines the known tools and their config paths
var ToolDefinitions = []ToolDefinition{
	{
		Name:          "claude",
		DisplayName:   "Claude Code",
		DefaultPath:   "~/.claude.json",
		FallbackPaths: []string{"~/.claude/settings.json"},
		ConfigFormat:  "json",
		MCPPath:       "~/.claude.json",
		SkillsPaths:   []string{"~/.claude/skills/", ".claude/skills/"},
	},
	{
		Name:          "opencode",
		DisplayName:   "OpenCode",
		DefaultPath:   "~/.config/opencode/opencode.json",
		FallbackPaths: []string{"~/.opencode/config.json", "~/.config/opencode/config.json"},
		ConfigFormat:  "json",
		MCPPath:       "~/.config/opencode/opencode.json",
		SkillsPaths:   []string{"~/.config/opencode/skills/", "~/.opencode/skills/", ".opencode/skills/"},
	},
	{
		Name:          "cursor",
		DisplayName:   "Cursor",
		DefaultPath:   "~/.cursor/mcp.json",
		FallbackPaths: []string{},
		ConfigFormat:  "json",
		MCPPath:       "~/.cursor/mcp.json",
		SkillsPaths:   []string{},
	},
	{
		Name:          "gemini",
		DisplayName:   "Gemini CLI",
		DefaultPath:   "~/.gemini/settings.json",
		FallbackPaths: []string{},
		ConfigFormat:  "json",
		MCPPath:       "~/.gemini/settings.json",
		SkillsPaths:   []string{"~/.gemini/skills/", ".gemini/skills/"},
	},
	{
		Name:          "codex",
		DisplayName:   "Codex",
		DefaultPath:   "~/.codex/config.toml",
		FallbackPaths: []string{},
		ConfigFormat:  "toml",
		MCPPath:       "~/.codex/config.toml",
		SkillsPaths:   []string{"~/.codex/skills/", ".codex/skills/"},
	},
	{
		Name:          "cline",
		DisplayName:   "Cline",
		DefaultPath:   "~/.cline/data/settings/cline_mcp_settings.json",
		FallbackPaths: []string{},
		ConfigFormat:  "json",
		MCPPath:       "~/.cline/data/settings/cline_mcp_settings.json",
		SkillsPaths:   []string{},
	},
	{
		Name:          "windsurf",
		DisplayName:   "Windsurf",
		DefaultPath:   "~/.codeium/windsurf/mcp_config.json",
		FallbackPaths: []string{},
		ConfigFormat:  "json",
		MCPPath:       "~/.codeium/windsurf/mcp_config.json",
		SkillsPaths:   []string{},
	},
	{
		Name:          "qwen",
		DisplayName:   "Qwen Code",
		DefaultPath:   "~/.qwen/settings.json",
		FallbackPaths: []string{},
		ConfigFormat:  "json",
		MCPPath:       "~/.qwen/settings.json",
		SkillsPaths:   []string{},
	},
	{
		Name:          "continue",
		DisplayName:   "Continue.dev",
		DefaultPath:   "~/.continue/config.yaml",
		FallbackPaths: []string{"~/.continue/config.yml"},
		ConfigFormat:  "yaml",
		MCPPath:       "~/.continue/config.yaml",
		SkillsPaths:   []string{},
	},
	{
		Name:          "amazonq",
		DisplayName:   "Amazon Q",
		DefaultPath:   "~/.aws/amazonq/mcp.json",
		FallbackPaths: []string{},
		ConfigFormat:  "json",
		MCPPath:       "~/.aws/amazonq/mcp.json",
		SkillsPaths:   []string{},
	},
	{
		Name:          "goose",
		DisplayName:   "Goose",
		DefaultPath:   "~/.config/goose/config.yaml",
		FallbackPaths: []string{"~/.goose/config.yaml"},
		ConfigFormat:  "yaml",
		MCPPath:       "~/.config/goose/config.yaml",
		SkillsPaths:   []string{},
	},
	{
		Name:          "trae",
		DisplayName:   "Trae",
		DefaultPath:   "~/.trae/mcp.json",
		FallbackPaths: []string{},
		ConfigFormat:  "json",
		MCPPath:       "~/.trae/mcp.json",
		SkillsPaths:   []string{},
	},
}

// ToolDefinition defines the configuration for a known tool
type ToolDefinition struct {
	Name          string
	DisplayName   string
	DefaultPath   string
	FallbackPaths []string
	ConfigFormat  string
	MCPPath       string
	SkillsPaths   []string
}

// ExpandPath expands ~ to home directory
func ExpandPath(path string) string {
	if path == "" {
		return ""
	}
	expanded, err := homedir.Expand(path)
	if err != nil {
		return path
	}
	return expanded
}

// GetConfigPath returns the expanded config path for a tool
func (t *ToolDefinition) GetConfigPath() string {
	return ExpandPath(t.DefaultPath)
}

// ConfigExists checks if the config file exists
func (t *ToolDefinition) ConfigExists() bool {
	_, err := os.Stat(t.GetConfigPath())
	return err == nil
}

// GetMCPServersPath returns the expanded MCP config path
func (t *ToolDefinition) GetMCPServersPath() string {
	return ExpandPath(t.MCPPath)
}

// GetSkillsPaths returns expanded skill paths
func (t *ToolDefinition) GetSkillsPaths() []string {
	paths := make([]string, len(t.SkillsPaths))
	for i, p := range t.SkillsPaths {
		paths[i] = ExpandPath(p)
	}
	return paths
}

// ToolExists checks if a tool is installed by checking its primary config
func (t *ToolDefinition) ToolExists() bool {
	path := ExpandPath(t.DefaultPath)
	if _, err := os.Stat(path); err == nil {
		return true
	}
	for _, fallback := range t.FallbackPaths {
		fp := ExpandPath(fallback)
		if _, err := os.Stat(fp); err == nil {
			return true
		}
	}
	return false
}

func FindToolByName(name string) *ToolDefinition {
	for i, def := range ToolDefinitions {
		if def.Name == name {
			return &ToolDefinitions[i]
		}
	}
	return nil
}

func GetToolByIndex(index int) *ToolDefinition {
	if index < 0 || index >= len(ToolDefinitions) {
		return nil
	}
	return &ToolDefinitions[index]
}

func GetDefaultConfigDir() string {
	home, err := homedir.Dir()
	if err != nil {
		return ".toolkitbox"
	}
	return filepath.Join(home, ".toolkitbox")
}

func EnsureConfigDir() error {
	configDir := GetDefaultConfigDir()
	return os.MkdirAll(configDir, 0755)
}

func ConfigPath() string {
	return filepath.Join(GetDefaultConfigDir(), "config.toml")
}

func fmtBool(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
