package config

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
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
	Agents            []Agent     `json:"agents,omitempty" yaml:"agents,omitempty"`
	EnabledMCPCount   int         `json:"enabled_mcp_count" yaml:"enabled_mcp_count"`
	EnabledSkillCount int         `json:"enabled_skill_count" yaml:"enabled_skill_count"`
	EnabledAgentCount int         `json:"enabled_agent_count,omitempty" yaml:"enabled_agent_count,omitempty"`
	HasConfigDrift    bool        `json:"has_config_drift" yaml:"has_config_drift"`
	Installed         bool        `json:"installed" yaml:"installed"`
	Scope             string      `json:"scope" yaml:"scope"` // "global" | "project" (empty = global)
}

type MCPServer struct {
	Name         string            `json:"name" yaml:"name"`
	Command      string            `json:"command" yaml:"command"`
	Args         []string          `json:"args" yaml:"args"`
	Env          map[string]string `json:"env" yaml:"env"`
	URL          string            `json:"url" yaml:"url"`
	Headers      map[string]string `json:"headers,omitempty" yaml:"headers,omitempty"` // remote auth (values masked in TUI)
	Enabled      bool              `json:"enabled" yaml:"enabled"`
	Tool         string            `json:"tool" yaml:"tool"`
	Tools        []string          `json:"tools,omitempty" yaml:"tools,omitempty"`                 // allow-list of tool names exposed by this server (empty = all)
	ExcludeTools []string          `json:"exclude_tools,omitempty" yaml:"exclude_tools,omitempty"` // deny-list of tool names
	Drift        bool              `json:"drift" yaml:"drift"`
	SourcePath   string            `json:"source_path" yaml:"source_path"`           // file that defined this server
	Scope        string            `json:"scope" yaml:"scope"`                       // "global" | "project" | "local" (Claude per-project entry in ~/.claude.json)
	Health       string            `json:"health,omitempty" yaml:"health,omitempty"` // "" unknown, "ok", "fail"
	HealthMsg    string            `json:"health_msg,omitempty" yaml:"health_msg,omitempty"`
}

// Key is the stable identity of a server definition. tool + name is not
// unique: the same server name can exist in global and project configs,
// or as a Claude user-scope and local-scope (project-keyed) entry in the
// same ~/.claude.json file. Scope and SourcePath disambiguate them.
func (m MCPServer) Key() string {
	scope := m.Scope
	if scope == "" {
		scope = "global"
	}
	return m.Tool + "\x00" + scope + "\x00" + m.SourcePath + "\x00" + m.Name
}

type Skill struct {
	Name        string `json:"name" yaml:"name"`
	Path        string `json:"path" yaml:"path"`
	Tool        string `json:"tool" yaml:"tool"`
	Enabled     bool   `json:"enabled" yaml:"enabled"`
	Description string `json:"description" yaml:"description"`
}

// Agent is a user-defined custom agent/subagent: a markdown file with
// YAML frontmatter (description, tools/model permissions). Presence =
// active; toolkitbox disables by renaming *.md <-> *.md.disabled
// (reversible; only OpenCode/Gemini document native disable switches).
type Agent struct {
	Name        string `json:"name" yaml:"name"`
	Path        string `json:"path" yaml:"path"`
	Tool        string `json:"tool" yaml:"tool"`
	Enabled     bool   `json:"enabled" yaml:"enabled"`
	Description string `json:"description" yaml:"description"`
}

// StateList describes tools that track server enable-state in a name
// list (e.g. Claude's disabledMcpServers, Gemini's mcp.excluded)
// instead of a per-entry key.
type StateList struct {
	ParentKey string // "" = document root, otherwise nested object key
	ListKey   string // array of server names that are disabled
}

type ToolDefinition struct {
	Name          string
	DisplayName   string
	DefaultPath   string
	FallbackPaths []string
	Format        Format
	// SkillsPaths/AgentDirs: global (home-relative) dirs scanned for
	// SKILL.md / agent markdown files. ProjectSkillDirs/ProjectAgentDirs
	// are repo-relative dirs scanned under the project root (scope=project).
	SkillsPaths       []string
	ProjectSkillsDirs []string
	AgentDirs         []string
	ProjectAgentDirs  []string
	DisabledKey       bool       // per-entry "disabled" key (else "enabled")
	StateList         *StateList // list-based state overrides per-entry keys
	BinaryNames       []string   // CLI commands that indicate installation
}

var ToolDefinitions = []ToolDefinition{
	{
		// Claude stores MCP servers in its state file; disabling is done
		// via name lists (disabledMcpServers), not per-entry keys.
		Name:              "claude",
		DisplayName:       "Claude Code",
		DefaultPath:       "~/.claude.json",
		FallbackPaths:     []string{"~/.claude/settings.json"},
		Format:            FormatJSON,
		SkillsPaths:       []string{"~/.claude/skills/"},
		ProjectSkillsDirs: []string{".claude/skills/"},
		AgentDirs:         []string{"~/.claude/agents/"},
		ProjectAgentDirs:  []string{".claude/agents/"},
		StateList:         &StateList{ListKey: "disabledMcpServers"},
		BinaryNames:       []string{"claude"},
	},
	{
		Name:              "opencode",
		DisplayName:       "OpenCode",
		DefaultPath:       "~/.config/opencode/opencode.json",
		FallbackPaths:     []string{"~/.config/opencode/opencode.jsonc", "~/.config/opencode/config.json"},
		Format:            FormatJSON,
		SkillsPaths:       []string{"~/.config/opencode/skills/", "~/.agents/skills/", "~/.opencode/skills/", "~/.claude/skills/"},
		ProjectSkillsDirs: []string{".opencode/skills/", ".agents/skills/", ".claude/skills/"},
		AgentDirs:         []string{"~/.config/opencode/agents/"},
		ProjectAgentDirs:  []string{".opencode/agents/"},
		BinaryNames:       []string{"opencode"},
	},
	{
		Name:              "cursor",
		DisplayName:       "Cursor",
		DefaultPath:       "~/.cursor/mcp.json",
		Format:            FormatJSON,
		SkillsPaths:       []string{"~/.cursor/skills/", "~/.agents/skills/", "~/.claude/skills/", "~/.codex/skills/"},
		ProjectSkillsDirs: []string{".cursor/skills/", ".agents/skills/", ".claude/skills/", ".codex/skills/"},
		DisabledKey:       true,
		BinaryNames:       []string{"cursor-agent", "cursor"},
	},
	{
		// Official disable mechanism is the mcp.excluded name list.
		Name:              "gemini",
		DisplayName:       "Gemini CLI",
		DefaultPath:       "~/.gemini/settings.json",
		Format:            FormatJSON,
		SkillsPaths:       []string{"~/.gemini/skills/", "~/.agents/skills/"},
		ProjectSkillsDirs: []string{".gemini/skills/", ".agents/skills/"},
		AgentDirs:         []string{"~/.gemini/agents/"},
		ProjectAgentDirs:  []string{".gemini/agents/"},
		StateList:         &StateList{ParentKey: "mcp", ListKey: "excluded"},
		BinaryNames:       []string{"gemini"},
	},
	{
		// Skills: official .agents/skills (+ community ~/.codex/skills).
		// Disable lever is [[skills.config]] enabled=false in config.toml.
		Name:              "codex",
		DisplayName:       "Codex",
		DefaultPath:       "~/.codex/config.toml",
		Format:            FormatTOML,
		SkillsPaths:       []string{"~/.codex/skills/", "~/.agents/skills/"},
		ProjectSkillsDirs: []string{".agents/skills/", ".codex/skills/"},
		BinaryNames:       []string{"codex"},
	},
	{
		Name:              "cline",
		DisplayName:       "Cline",
		DefaultPath:       "~/.cline/data/settings/cline_mcp_settings.json",
		FallbackPaths:     []string{"~/.cline/mcp.json"},
		Format:            FormatJSON,
		SkillsPaths:       []string{"~/.cline/skills/", "~/.agents/skills/"},
		ProjectSkillsDirs: []string{".cline/skills/", ".agents/skills/"},
		DisabledKey:       true,
		BinaryNames:       []string{"cline"},
	},
	{
		Name:              "windsurf",
		DisplayName:       "Windsurf",
		DefaultPath:       "~/.codeium/windsurf/mcp_config.json",
		Format:            FormatJSON,
		SkillsPaths:       []string{"~/.codeium/windsurf/skills/", "~/.agents/skills/", "~/.claude/skills/"},
		ProjectSkillsDirs: []string{".windsurf/skills/", ".agents/skills/", ".claude/skills/"},
		DisabledKey:       true,
		BinaryNames:       []string{"windsurf", "devin-desktop"},
	},
	{
		Name:        "qwen",
		DisplayName: "Qwen Code",
		DefaultPath: "~/.qwen/settings.json",
		Format:      FormatJSON,
		// No documented skills dir; shares the .agents fabric.
		SkillsPaths: []string{"~/.agents/skills/"},
		StateList:   &StateList{ParentKey: "mcp", ListKey: "excluded"},
		BinaryNames: []string{"qwen"},
	},
	{
		// mcpServers is a LIST of entries with a "name" field.
		Name:              "continue",
		DisplayName:       "Continue.dev",
		DefaultPath:       "~/.continue/config.yaml",
		FallbackPaths:     []string{"~/.continue/config.yml"},
		Format:            FormatYAML,
		ProjectSkillsDirs: []string{".continue/skills/"},
		DisabledKey:       true, // best-effort; no official disable key in the YAML spec
		BinaryNames:       []string{"cn", "continue"},
	},
	{
		Name:        "amazonq",
		DisplayName: "Amazon Q",
		DefaultPath: "~/.aws/amazonq/mcp.json",
		Format:      FormatJSON,
		DisabledKey: true,
		BinaryNames: []string{"q", "qchat"},
	},
	{
		// Goose calls servers "extensions"; fields are cmd/envs/uri.
		Name:              "goose",
		DisplayName:       "Goose",
		DefaultPath:       "~/.config/goose/config.yaml",
		FallbackPaths:     []string{"~/.goose/config.yaml"},
		Format:            FormatYAML,
		SkillsPaths:       []string{"~/.agents/skills/", "~/.config/goose/skills/", "~/.claude/skills/"},
		ProjectSkillsDirs: []string{".agents/skills/", ".claude/skills/"},
		BinaryNames:       []string{"goose"},
	},
	{
		Name:        "trae",
		DisplayName: "Trae",
		DefaultPath: "~/.trae/mcp.json",
		Format:      FormatJSON,
		SkillsPaths: []string{"~/.agents/skills/"},
		DisabledKey: true,
		BinaryNames: []string{"trae"},
	},
	{
		Name:        "zed",
		DisplayName: "Zed",
		DefaultPath: "~/.config/zed/settings.json",
		Format:      FormatJSON,
		// No documented skills dir; shares the .agents fabric.
		SkillsPaths: []string{"~/.agents/skills/"},
		BinaryNames: []string{"zed"},
	},
	{
		Name:              "crush",
		DisplayName:       "Crush",
		DefaultPath:       "~/.config/crush/crush.json",
		Format:            FormatJSON,
		SkillsPaths:       []string{"~/.config/crush/skills/", "~/.config/agents/skills/", "~/.agents/skills/", "~/.claude/skills/"},
		ProjectSkillsDirs: []string{".agents/skills/", ".crush/skills/", ".claude/skills/", ".cursor/skills/"},
		DisabledKey:       true,
		BinaryNames:       []string{"crush"},
	},
	{
		Name:              "kilo",
		DisplayName:       "Kilo Code",
		DefaultPath:       "~/.config/kilo/kilo.json",
		FallbackPaths:     []string{"~/.config/kilo/kilo.jsonc"},
		Format:            FormatJSON,
		SkillsPaths:       []string{"~/.kilo/skills/", "~/.agents/skills/", "~/.claude/skills/"},
		ProjectSkillsDirs: []string{".kilo/skills/", ".agents/skills/", ".claude/skills/"},
		AgentDirs:         []string{"~/.config/kilo/agent/"},
		ProjectAgentDirs:  []string{".kilo/agents/", ".kilo/agent/"},
		BinaryNames:       []string{"kilo"},
	},
	{
		// Roo Code was archived upstream (2026-05-15); kept for existing configs.
		Name:          "roo",
		DisplayName:   "Roo Code",
		DefaultPath:   "~/.config/Code/User/globalStorage/rooveterinaryinc.roo-cline/settings/mcp_settings.json",
		FallbackPaths: []string{"~/.config/Code/User/globalStorage/rooveterinaryinc.roo-cline/settings/cline_mcp_settings.json"},
		Format:        FormatJSON,
		SkillsPaths:   []string{"~/.roo/skills/", "~/.agents/skills/"},
		DisabledKey:   true,
		BinaryNames:   []string{"roo"},
	},
	{
		// NOTE: "disabled":true in mcp-config.json is IGNORED upstream
		// (open bug); the working lever is tools:[] (none) vs absent/["*"].
		Name:              "copilot",
		DisplayName:       "Copilot CLI",
		DefaultPath:       "~/.copilot/mcp-config.json",
		Format:            FormatJSON,
		SkillsPaths:       []string{"~/.copilot/skills/", "~/.agents/skills/"},
		ProjectSkillsDirs: []string{".github/skills/", ".agents/skills/", ".claude/skills/"},
		AgentDirs:         []string{"~/.copilot/agents/"},
		ProjectAgentDirs:  []string{".github/agents/"},
		DisabledKey:       true, // remapped to the tools:[] gate in setServerEnabled
		BinaryNames:       []string{"copilot"},
	},
	{
		Name:              "antigravity",
		DisplayName:       "Antigravity",
		DefaultPath:       "~/.gemini/config/mcp_config.json",
		Format:            FormatJSON,
		SkillsPaths:       []string{"~/.gemini/config/skills/", "~/.agents/skills/"},
		ProjectSkillsDirs: []string{".agents/skills/"},
		BinaryNames:       []string{"antigravity", "antigravity-cli"},
	},
	{
		Name:              "kiro",
		DisplayName:       "Kiro",
		DefaultPath:       "~/.kiro/settings/mcp.json",
		Format:            FormatJSON,
		SkillsPaths:       []string{"~/.kiro/skills/", "~/.agents/skills/"},
		ProjectSkillsDirs: []string{".kiro/skills/", ".agents/skills/"},
		DisabledKey:       true,
		BinaryNames:       []string{"kiro", "kiro-cli"},
	},
	{
		Name:              "junie",
		DisplayName:       "Junie",
		DefaultPath:       "~/.junie/mcp/mcp.json",
		Format:            FormatJSON,
		SkillsPaths:       []string{"~/.junie/skills/", "~/.agents/skills/"},
		ProjectSkillsDirs: []string{".junie/skills/", ".agents/skills/"},
		DisabledKey:       true,
		BinaryNames:       []string{"junie"},
	},
	{
		Name:              "warp",
		DisplayName:       "Warp",
		DefaultPath:       "~/.warp/.mcp.json",
		Format:            FormatJSON,
		SkillsPaths:       []string{"~/.agents/skills/"},
		ProjectSkillsDirs: []string{".agents/skills/"},
		DisabledKey:       true,
		BinaryNames:       []string{"warp"},
	},
	{
		Name:              "openhands",
		DisplayName:       "OpenHands",
		DefaultPath:       "~/.openhands/mcp.json",
		Format:            FormatJSON,
		SkillsPaths:       []string{"~/.agents/skills/", "~/.openhands/skills/"},
		ProjectSkillsDirs: []string{".agents/skills/", ".openhands/skills/"},
		BinaryNames:       []string{"openhands"},
	},
	{
		Name:              "amp",
		DisplayName:       "Amp",
		DefaultPath:       "~/.config/amp/settings.json",
		Format:            FormatJSON,
		SkillsPaths:       []string{"~/.config/amp/skills/", "~/.config/agents/skills/", "~/.agents/skills/"},
		ProjectSkillsDirs: []string{".agents/skills/"},
		BinaryNames:       []string{"amp"},
	},
	{
		Name:              "hermes",
		DisplayName:       "Hermes Agent",
		DefaultPath:       "~/.hermes/config.yaml",
		Format:            FormatYAML,
		SkillsPaths:       []string{"~/.hermes/skills/", "~/.agents/skills/"},
		ProjectSkillsDirs: []string{".agents/skills/"},
		BinaryNames:       []string{"hermes"},
	},
	{
		Name:              "vibe",
		DisplayName:       "Mistral Vibe",
		DefaultPath:       "~/.vibe/config.toml",
		Format:            FormatTOML,
		SkillsPaths:       []string{"~/.vibe/skills/", "~/.agents/skills/"},
		ProjectSkillsDirs: []string{".agents/skills/"},
		BinaryNames:       []string{"vibe"},
	},
	{
		Name:              "openclaw",
		DisplayName:       "OpenClaw",
		DefaultPath:       "~/.openclaw/openclaw.json",
		Format:            FormatJSON,
		SkillsPaths:       []string{"~/.openclaw/skills/", "~/.agents/skills/"},
		ProjectSkillsDirs: []string{".agents/skills/"},
		BinaryNames:       []string{"openclaw"},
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

// ResolveConfigPath returns the first config path (default, then fallbacks)
// that exists on disk. Falls back to the default path when none exist.
func (t ToolDefinition) ResolveConfigPath(home string) string {
	if fileExists(t.GetConfigPath(home)) {
		return t.GetConfigPath(home)
	}
	for _, fallback := range t.FallbackPaths {
		p := ExpandPath(home, fallback)
		if fileExists(p) {
			return p
		}
	}
	return t.GetConfigPath(home)
}

// GetMCPServersPath resolves the config file that actually holds MCP
// servers (default path first, then fallbacks).
func (t ToolDefinition) GetMCPServersPath(home string) string {
	return t.ResolveConfigPath(home)
}

func (t ToolDefinition) GetSkillsPaths(home string) []string {
	paths := make([]string, 0, len(t.SkillsPaths))
	for _, p := range t.SkillsPaths {
		paths = append(paths, ExpandPath(home, p))
	}
	return paths
}

// GetAgentDirs resolves the global agent definition dirs for the tool.
func (t ToolDefinition) GetAgentDirs(home string) []string {
	paths := make([]string, 0, len(t.AgentDirs))
	for _, p := range t.AgentDirs {
		paths = append(paths, ExpandPath(home, p))
	}
	return paths
}

func (t ToolDefinition) ToolExists(home string) bool {
	return fileExists(t.ResolveConfigPath(home))
}

// pathIndex caches every basename found across PATH directories. It is
// built once per process with directory listings (a single ReadDir per
// PATH entry), which is dramatically faster than per-binary LookPath
// stat storms on slow filesystems.
var (
	pathIndexOnce sync.Once
	pathIndex     map[string]bool
)

func buildPathIndex() map[string]bool {
	pathIndexOnce.Do(func() {
		pathIndex = make(map[string]bool)
		for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
			if dir == "" {
				continue
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				pathIndex[e.Name()] = true
			}
		}
	})
	return pathIndex
}

// ResetPathIndex clears the cached PATH index (test hook).
func ResetPathIndex() {
	pathIndexOnce = sync.Once{}
	pathIndex = nil
}

// BinaryOnPath reports whether any of the tool's CLI commands is
// resolvable on the current PATH.
func (t ToolDefinition) BinaryOnPath() bool {
	index := buildPathIndex()
	for _, name := range t.BinaryNames {
		if name != "" && index[name] {
			return true
		}
	}
	return false
}

// IsInstalled reports whether the tool is usable: a config file or a
// CLI binary is present.
func (t ToolDefinition) IsInstalled(home string) bool {
	return t.ToolExists(home) || t.BinaryOnPath()
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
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
	return os.MkdirAll(BackupsDir(home), 0o700)
}
