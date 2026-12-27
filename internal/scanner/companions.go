package scanner

import (
	"os/exec"
	"sort"
)

// CompanionCLI describes another tool in the MCP/skills ecosystem that works
// alongside toolkitbox. Toolkitbox detects these for hints and never invokes
// or manages them.
type CompanionCLI struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Purpose string `json:"purpose"`
}

var companionSpecs = []struct {
	name    string
	purpose string
}{
	{"mcporter", "call and inspect MCP tools from scripts or a CLI"},
	{"mcpm", "MCP package manager and profiles"},
	{"mcpjungle", "self-hosted MCP gateway endpoint"},
	{"docker", "Docker MCP Toolkit and containerized servers"},
}

// DetectCompanions returns installed companion CLIs found on PATH.
func DetectCompanions() []CompanionCLI {
	var out []CompanionCLI
	for _, spec := range companionSpecs {
		if path, err := exec.LookPath(spec.name); err == nil {
			out = append(out, CompanionCLI{Name: spec.name, Path: path, Purpose: spec.purpose})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
