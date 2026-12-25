package scanner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// PluginInfo describes a locally installed Claude Code plugin. Plugins can
// bundle skills, agents, hooks, and MCP servers; toolkitbox reports them as
// read-only metadata so direct sync knows plugin-managed names exist.
type PluginInfo struct {
	Name        string   `json:"name"`
	Version     string   `json:"version,omitempty"`
	Path        string   `json:"path,omitempty"`
	Marketplace string   `json:"marketplace,omitempty"`
	MCPServers  []string `json:"mcpServers,omitempty"`
	Skills      []string `json:"skills,omitempty"`
	Agents      []string `json:"agents,omitempty"`
}

// ScanClaudePlugins walks ~/.claude/plugins for plugin manifests. Missing or
// malformed plugin files are ignored: this is an additive inventory, never a
// scan error.
func ScanClaudePlugins(home string) []PluginInfo {
	root := filepath.Join(home, ".claude", "plugins")
	if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
		return nil
	}
	seen := map[string]bool{}
	var out []PluginInfo
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if name := d.Name(); name == "node_modules" || name == ".git" {
				return filepath.SkipDir
			}
			// only inspect plugin manifests and sibling skills/agents
			if filepath.Base(path) == ".claude-plugin" {
				if info, ok := readPluginManifest(path); ok {
					if info.Path == "" {
						info.Path = filepath.Dir(path)
					}
					if !seen[info.Name+"@"+info.Path] {
						seen[info.Name+"@"+info.Path] = true
						out = append(out, info)
					}
				}
			}
			return nil
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func readPluginManifest(dir string) (PluginInfo, bool) {
	raw, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		return PluginInfo{}, false
	}
	clean, _ := stripJSONComments(string(raw))
	var m map[string]any
	if json.Unmarshal([]byte(clean), &m) != nil {
		return PluginInfo{}, false
	}
	name, _ := m["name"].(string)
	if name == "" {
		return PluginInfo{}, false
	}
	info := PluginInfo{Name: name}
	info.Version, _ = m["version"].(string)
	pluginRoot := filepath.Dir(dir)
	// Plugin components may sit in the manifest or in conventional dirs.
	for _, key := range []string{"mcpServers", "mcp_servers"} {
		if obj, ok := m[key].(map[string]any); ok {
			for srv := range obj {
				info.MCPServers = append(info.MCPServers, srv)
			}
		}
	}
	if mfile := filepath.Join(pluginRoot, ".mcp.json"); true {
		if raw, err := os.ReadFile(mfile); err == nil {
			clean, _ := stripJSONComments(string(raw))
			var mm map[string]any
			if json.Unmarshal([]byte(clean), &mm) == nil {
				if root := findRootKey(mm); root != "" {
					if obj, ok := mm[root].(map[string]any); ok {
						for srv := range obj {
							info.MCPServers = append(info.MCPServers, srv)
						}
					}
				}
			}
		}
	}
	info.Skills = listPluginComponentDirs(filepath.Join(pluginRoot, "skills"), "SKILL.md")
	info.Agents = listPluginAgents(filepath.Join(pluginRoot, "agents"))
	info.MCPServers = sortedUnique(info.MCPServers)
	// installed_plugins.json may record the marketplace label separately;
	// the parent directory name is the marketplace slug in the cache layout.
	if parent := filepath.Base(filepath.Dir(pluginRoot)); parent != "" && parent != "." && parent != "plugins" {
		info.Marketplace = parent
	}
	return info, true
}

func listPluginComponentDirs(dir, marker string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, e.Name(), marker)); err == nil {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

func listPluginAgents(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if strings.HasSuffix(e.Name(), ".md") {
			out = append(out, strings.TrimSuffix(e.Name(), ".md"))
		}
	}
	sort.Strings(out)
	return out
}

func sortedUnique(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}
