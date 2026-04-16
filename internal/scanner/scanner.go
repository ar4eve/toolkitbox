package scanner

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/samber/lo"
	"github.com/toolkitbox/toolkitbox/internal/config"
	"gopkg.in/yaml.v3"
)

// Scanner handles detection of AI tools and their MCP/skill configurations
type Scanner struct {
	Tools       []config.Tool
	MCPServers  []config.MCPServer
	Skills      []config.Skill
	configHashes map[string]string
}

// New creates a new Scanner instance
func New() *Scanner {
	return &Scanner{
		Tools:       []config.Tool{},
		MCPServers:  []config.MCPServer{},
		Skills:      []config.Skill{},
		configHashes: make(map[string]string),
	}
}

// ScanAll detects all tools and their configurations
func (s *Scanner) ScanAll() error {
	for _, def := range config.ToolDefinitions {
		tool := config.Tool{
			Name:        def.Name,
			DisplayName: def.DisplayName,
		}

		if def.ToolExists() {
			// Scan MCP servers
			if mcpPath := def.GetMCPServersPath(); mcpPath != "" {
				if mcpServers, err := s.scanMCPConfig(mcpPath, def.ConfigFormat, def.Name); err == nil {
					tool.MCPServers = mcpServers
					tool.EnabledMCPCount = lo.CountBy(mcpServers, func(m config.MCPServer) bool {
						return m.Enabled
					})
				}
			}

			// Scan skills
			for _, skillsPath := range def.GetSkillsPaths() {
				if skills, err := s.scanSkillDirectory(skillsPath, def.Name); err == nil {
					tool.Skills = append(tool.Skills, skills...)
				}
			}
			tool.EnabledSkillCount = lo.CountBy(tool.Skills, func(sk config.Skill) bool {
				return sk.Enabled
			})
		}

		s.Tools = append(s.Tools, tool)
		s.MCPServers = append(s.MCPServers, tool.MCPServers...)
		s.Skills = append(s.Skills, tool.Skills...)
	}

	return nil
}

// scanMCPConfig parses MCP server configuration from a file
func (s *Scanner) scanMCPConfig(path string, format string, toolName string) ([]config.MCPServer, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	// Hash the content for drift detection
	hash := hashConfig(content)
	s.configHashes[path] = hash

	// Parse based on format
	var data map[string]interface{}
	switch format {
	case "json":
		if err := json.Unmarshal(content, &data); err != nil {
			return nil, err
		}
	case "yaml":
		if err := yaml.Unmarshal(content, &data); err != nil {
			return nil, err
		}
	case "toml":
		// TOML parsing would require additional library
		// For now, try as JSON first
		if err := json.Unmarshal(content, &data); err != nil {
			return nil, err
		}
	default:
		if err := json.Unmarshal(content, &data); err != nil {
			return nil, err
		}
	}

	// Try different key names for MCP servers
	var servers []config.MCPServer
	if mcpServers, ok := data["mcpServers"].(map[string]interface{}); ok {
		servers = parseMcpServers(mcpServers, toolName)
	} else if serversMap, ok := data["servers"].(map[string]interface{}); ok {
		servers = parseMcpServers(serversMap, toolName)
	} else if mcp, ok := data["mcp"].(map[string]interface{}); ok {
		servers = parseMcpServers(mcp, toolName)
	} else if mcpServers, ok := data["mcp_servers"].(map[string]interface{}); ok {
		servers = parseMcpServers(mcpServers, toolName)
	}

	return servers, nil
}

func parseMcpServers(servers map[string]interface{}, toolName string) []config.MCPServer {
	result := make([]config.MCPServer, 0, len(servers))
	for name, cfg := range servers {
		m := cfg.(map[string]interface{})
		server := config.MCPServer{
			Name:    name,
			Tool:   toolName,
			Enabled: true,
		}

		if cmd, ok := m["command"].(string); ok {
			server.Command = cmd
		} else if cmd, ok := m["cmd"].(string); ok {
			server.Command = cmd
		}

		if args, ok := m["args"].([]interface{}); ok {
			server.Args = lo.Map(args, func(arg any, _ int) string {
				return fmt.Sprintf("%v", arg)
			})
		}

		if env, ok := m["env"].(map[string]interface{}); ok {
			server.Env = make(map[string]string)
			for k, v := range env {
				server.Env[k] = fmt.Sprintf("%v", v)
			}
		}

		// Check enabled status
		if enabled, ok := m["enabled"].(bool); ok {
			server.Enabled = enabled
		} else if disabled, ok := m["disabled"].(bool); ok {
			server.Enabled = !disabled
		}

		result = append(result, server)
	}
	return result
}

// scanSkillDirectory scans a directory for skills
func (s *Scanner) scanSkillDirectory(dirPath string, toolName string) ([]config.Skill, error) {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil, err
	}

	var skills []config.Skill
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		skillPath := filepath.Join(dirPath, entry.Name(), "SKILL.md")
		if _, err := os.Stat(skillPath); err != nil {
			continue
		}

		skill := config.Skill{
			Name:    entry.Name(),
			Path:    skillPath,
			Tool:    toolName,
			Enabled: true,
		}

		// Try to read description from SKILL.md
		if content, err := os.ReadFile(skillPath); err == nil {
			lines := strings.Split(string(content), "\n")
			for _, line := range lines {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "# ") {
					desc := strings.TrimPrefix(line, "# ")
					if len(desc) > 100 {
						desc = desc[:100] + "..."
					}
					skill.Description = desc
					break
				}
			}
		}

		skills = append(skills, skill)
	}

	return skills, nil
}

// hashConfig creates a simple hash for config content
func hashConfig(content []byte) string {
	hash := 0
	for _, b := range content {
		hash = ((hash << 5) - hash) + int(b)
		hash = hash & hash
	}
	if hash < 0 {
		hash = -hash
	}
	return fmt.Sprintf("%08x", hash)
}

// GetMCPServers returns MCP servers for a specific tool
func (s *Scanner) GetMCPServers(toolName string) []config.MCPServer {
	return lo.Filter(s.MCPServers, func(m config.MCPServer, _ int) bool {
		return m.Tool == toolName
	})
}

// GetSkills returns skills for a specific tool
func (s *Scanner) GetSkills(toolName string) []config.Skill {
	return lo.Filter(s.Skills, func(sk config.Skill, _ int) bool {
		return sk.Tool == toolName
	})
}

// GetTools returns all detected tools
func (s *Scanner) GetTools() []config.Tool {
	return s.Tools
}

// ToggleMCPServer enables/disables an MCP server in the config
func (s *Scanner) ToggleMCPServer(toolName string, serverName string, enabled bool) error {
	def := config.FindToolByName(toolName)
	if def == nil {
		return fmt.Errorf("tool not found: %s", toolName)
	}

	path := def.GetMCPServersPath()
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	var data map[string]interface{}
	if err := json.Unmarshal(content, &data); err != nil {
		return err
	}

	// Update the MCP server enabled status
	if mcpServers, ok := data["mcpServers"].(map[string]interface{}); ok {
		if server, ok := mcpServers[serverName].(map[string]interface{}); ok {
			server["enabled"] = enabled
			mcpServers[serverName] = server
		}
	}

	// Write back
	output, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, output, 0644)
}

// GetConfigDrift returns tools with config changes
func (s *Scanner) GetConfigDrift() map[string]bool {
	drift := make(map[string]bool)
	for _, tool := range s.Tools {
		if tool.HasConfigDrift {
			drift[tool.Name] = true
		}
	}
	return drift
}

// HasMCPServer checks if a tool has an MCP server with given name
func (s *Scanner) HasMCPServer(toolName string, serverName string) bool {
	return lo.ContainsBy(s.MCPServers, func(m config.MCPServer) bool {
		return m.Tool == toolName && m.Name == serverName
	})
}

// HasSkill checks if a tool has a skill with given name
func (s *Scanner) HasSkill(toolName string, skillName string) bool {
	return lo.ContainsBy(s.Skills, func(sk config.Skill) bool {
		return sk.Tool == toolName && sk.Name == skillName
	})
}

// GetEnabledTools returns tools that are installed and have MCP or skills
func (s *Scanner) GetEnabledTools() []config.Tool {
	return lo.Filter(s.Tools, func(t config.Tool, _ int) bool {
		return len(t.MCPServers) > 0 || len(t.Skills) > 0
	})
}

// Refresh rescans all configurations
func (s *Scanner) Refresh() error {
	s.Tools = []config.Tool{}
	s.MCPServers = []config.MCPServer{}
	s.Skills = []config.Skill{}
	return s.ScanAll()
}

// ReadFileContent reads a file and returns its content
func ReadFileContent(path string) ([]byte, error) {
	return os.ReadFile(path)
}

// fileExists checks if a file exists
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// expandPath expands ~ to home directory
func expandPath(path string) string {
	if strings.HasPrefix(path, "~") {
		home, err := os.UserHomeDir()
		if err != nil {
			return path
		}
		return strings.Replace(path, "~", home, 1)
	}
	return path
}

// stripJsonComments removes // and /* */ comments from JSON
func stripJsonComments(content string) string {
	var result strings.Builder
	inString := false
	inSingleLineComment := false
	inMultiLineComment := false

	for i := 0; i < len(content); i++ {
		char := string(content[i])

		if inSingleLineComment {
			if char == "\n" {
				inSingleLineComment = false
				result.WriteString(char)
			}
			continue
		}

		if inMultiLineComment {
			if i+1 < len(content) && char == "*" && string(content[i+1]) == "/" {
				inMultiLineComment = false
				i++
			}
			continue
		}

		if char == `"` && (i == 0 || string(content[i-1]) != `\`) {
			inString = !inString
		}

		if !inString {
			if i+1 < len(content) && char == "/" && string(content[i+1]) == "/" {
				inSingleLineComment = true
				i++
				continue
			}
			if i+1 < len(content) && char == "/" && string(content[i+1]) == "*" {
				inMultiLineComment = true
				i++
				continue
			}
		}

		result.WriteString(char)
	}

	return result.String()
}

// ReadJSONFile reads and parses a JSON file
func ReadJSONFile(path string) (map[string]interface{}, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	// Handle JSONC (JSON with comments)
	cleanContent := stripJsonComments(string(content))

	var data map[string]interface{}
	if err := json.Unmarshal([]byte(cleanContent), &data); err != nil {
		return nil, err
	}

	return data, nil
}

// ReadYAMLFile reads and parses a YAML file
func ReadYAMLFile(path string) (map[string]interface{}, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var data map[string]interface{}
	if err := yaml.Unmarshal(content, &data); err != nil {
		return nil, err
	}

	return data, nil
}

// parseJSONWithComments parses JSON that may contain comments
func parseJSONWithComments(content string) (map[string]interface{}, error) {
	cleanContent := stripJsonComments(content)
	var data map[string]interface{}
	err := json.Unmarshal([]byte(cleanContent), &data)
	return data, err
}

// copyFile copies a file from src to dst
func copyFile(src, dst string) error {
	sourceFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sourceFile.Close()

	destFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer destFile.Close()

	_, err = io.Copy(destFile, sourceFile)
	return err
}

// GetMCPServerPath returns the MCP config path for a tool
func GetMCPServerPath(toolName string) string {
	def := config.FindToolByName(toolName)
	if def == nil {
		return ""
	}
	return def.GetMCPServersPath()
}

// GetSkillPaths returns skill paths for a tool
func GetSkillPaths(toolName string) []string {
	def := config.FindToolByName(toolName)
	if def == nil {
		return []string{}
	}
	return def.GetSkillsPaths()
}