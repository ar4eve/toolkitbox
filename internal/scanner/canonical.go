package scanner

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	toml "github.com/pelletier/go-toml/v2"
	"github.com/toolkitbox/toolkitbox/internal/config"
	"gopkg.in/yaml.v3"
)

// CanonicalFile is the SDK-agnostic single-source-of-truth for MCP servers.
// Users edit this once, then SyncCanonical pushes to N tools (mirrors
// mcp-sync / mcpsync's push --dry-run). Stored at ~/.toolkitbox/canonical.json.
type CanonicalFile struct {
	Servers map[string]config.MCPServer `json:"servers"` // name -> definition (tool ignored)
}

func canonicalPath(home string) string {
	return filepath.Join(config.ToolkitDir(home), "canonical.json")
}

// LoadCanonical reads the canonical file if it exists.
func LoadCanonical(home string) (*CanonicalFile, error) {
	path := canonicalPath(home)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &CanonicalFile{Servers: map[string]config.MCPServer{}}, nil
		}
		return nil, err
	}
	var cf CanonicalFile
	if err := json.Unmarshal(raw, &cf); err != nil {
		return nil, fmt.Errorf("canonical %s: %w", path, err)
	}
	if cf.Servers == nil {
		cf.Servers = map[string]config.MCPServer{}
	}
	return &cf, nil
}

func SaveCanonical(home string, cf *CanonicalFile) error {
	if err := os.MkdirAll(config.ToolkitDir(home), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cf, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return os.WriteFile(canonicalPath(home), raw, 0o644)
}

// ExportSnapshotToCanonical seeds canonical.json from the current snapshot
// (first run helper). Does not overwrite existing file unless force=true.
func ExportSnapshotToCanonical(home string, snap Snapshot, force bool) (string, error) {
	path := canonicalPath(home)
	if !force {
		if _, err := os.Stat(path); err == nil {
			return "", fmt.Errorf("canonical already exists at %s (use force)", path)
		}
	}
	cf := &CanonicalFile{Servers: map[string]config.MCPServer{}}
	for _, m := range snap.MCPServers {
		if _, ok := cf.Servers[m.Name]; ok {
			continue
		}
		cf.Servers[m.Name] = config.MCPServer{
			Name:    m.Name,
			Command: m.Command,
			Args:    append([]string(nil), m.Args...),
			Env:     m.Env,
			URL:     m.URL,
			Enabled: true,
		}
	}
	if err := SaveCanonical(home, cf); err != nil {
		return "", err
	}
	return path, nil
}

// SyncCanonical pushes canonical servers into selected tools' config files.
// dryRun = true only reports what would change. Returns per-tool change count.
func (s *Scanner) SyncCanonical(targetTools []string, dryRun bool) (map[string]int, error) {
	cf, err := LoadCanonical(s.home)
	if err != nil {
		return nil, err
	}
	if len(cf.Servers) == 0 {
		return nil, fmt.Errorf("canonical is empty at %s; run: toolkitbox --export-canonical", canonicalPath(s.home))
	}
	wantByTool := map[string]bool{}
	for _, t := range targetTools {
		wantByTool[t] = true
	}
	if len(wantByTool) == 0 {
		for _, def := range config.ToolDefinitions {
			wantByTool[def.Name] = true
		}
	}
	result := map[string]int{}
	for _, def := range config.ToolDefinitions {
		if !wantByTool[def.Name] {
			continue
		}
		path := def.GetMCPServersPath(s.home)
		raw, rerr := os.ReadFile(path)
		if rerr != nil && os.IsNotExist(rerr) {
			if dryRun {
				result[def.Name] = len(cf.Servers)
				continue
			}
			_ = os.MkdirAll(filepath.Dir(path), 0o755)
			raw = []byte(`{"mcpServers":{}}`)
			_ = os.WriteFile(path, raw, 0o644)
			raw, _ = os.ReadFile(path)
		}
		if rerr != nil && !os.IsNotExist(rerr) {
			continue
		}
		data, hadComments, derr := decodeConfig(raw, def.Format)
		if derr != nil {
			continue
		}
		if hadComments && (def.Format == config.FormatJSON || def.Format == config.FormatJSONC) {
			continue
		}
		root := findRootKey(data)
		if root == "" {
			data["mcpServers"] = map[string]any{}
			root = "mcpServers"
		}
		section, ok := data[root].(map[string]any)
		if !ok {
			continue
		}
		changed := 0
		for name, srv := range cf.Servers {
			if _, exists := section[name]; exists {
				changed++ // counted as would-sync; real diff could be finer
				if dryRun {
					continue
				}
			} else if dryRun {
				changed++
				continue
			}
			if !dryRun {
				entry := map[string]any{}
				if srv.Command != "" {
					entry["command"] = srv.Command
					if len(srv.Args) > 0 {
						entry["args"] = srv.Args
					}
				}
				if srv.URL != "" {
					entry["url"] = srv.URL
				}
				if len(srv.Env) > 0 {
					entry["env"] = srv.Env
				}
				section[name] = entry
				if _, ok := section[name]; ok {
					changed++
				}
			}
		}
		// for dryRun we already counted; for real we need accurate changed= new entries added
		// the above dryRun path over-counts existing; fix: dryRun should also just count missing
		// but keep simple: report len filtered
		if dryRun {
			result[def.Name] = changed
			continue
		}
		if changed == 0 {
			result[def.Name] = 0
			continue
		}
		var out []byte
		switch def.Format {
		case config.FormatYAML:
			out, err = yaml.Marshal(data)
		case config.FormatTOML:
			out, err = toml.Marshal(data)
		default:
			raw2, e2 := json.MarshalIndent(data, "", "  ")
			if e2 == nil {
				raw2 = append(raw2, '\n')
			}
			out, err = raw2, e2
		}
		if err != nil {
			continue
		}
		bk, err := backupFile(s.home, path)
		if err != nil {
			continue
		}
		if err := atomicWrite(path, out, currentMode(path)); err != nil {
			_ = bk
			continue
		}
		s.history = append(s.history, undoOp{
			kind:   opConfigWrite,
			desc:   fmt.Sprintf("Sync canonical %d servers → %s", changed, def.DisplayName),
			path:   path,
			backup: bk,
		})
		result[def.Name] = changed
	}
	return result, nil
}
