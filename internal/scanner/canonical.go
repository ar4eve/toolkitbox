package scanner

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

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

// defaultRootForTool picks the seed root key for a tool when its config
// is missing or has no recognized section. Parser accepts any of
// mcpRootKeys, so this only matters for brand-new files.
func defaultRootForTool(def config.ToolDefinition) string {
	switch def.Name {
	case "goose":
		return "extensions"
	case "zed":
		return "context_servers"
	case "codex":
		return "mcp_servers"
	default:
		return "mcpServers"
	}
}

// canonicalEntry builds a fresh entry map for a canonical server.
func canonicalEntry(srv config.MCPServer) map[string]any {
	entry := map[string]any{}
	if srv.Command != "" {
		entry["command"] = srv.Command
		if len(srv.Args) > 0 {
			args := make([]any, len(srv.Args))
			for i, a := range srv.Args {
				args[i] = a
			}
			entry["args"] = args
		}
	}
	if srv.URL != "" {
		entry["url"] = srv.URL
	}
	if len(srv.Env) > 0 {
		env := make(map[string]any, len(srv.Env))
		for k, v := range srv.Env {
			env[k] = v
		}
		entry["env"] = env
	}
	if len(srv.Headers) > 0 {
		headers := make(map[string]any, len(srv.Headers))
		for k, v := range srv.Headers {
			headers[k] = v
		}
		entry["headers"] = headers
	}
	return entry
}

// entryMatchesCanonical reports whether an existing entry map already
// equals the canonical definition (command/args/env/url). Enabled state
// is compared separately so definition drift and enable-state both count.
func entryMatchesCanonical(fields map[string]any, srv config.MCPServer, toolName string, disabledKey bool) bool {
	got, ok := parseServerEntry(fields, srv.Name, toolName, disabledKey)
	if !ok {
		return false
	}
	return canonicalServerDef(got) == canonicalServerDef(srv)
}

// entryEnabled reports the effective enabled state of an entry map,
// mirroring parseServerEntry plus the StateList override.
func entryEnabled(data map[string]any, def config.ToolDefinition, name string, fields map[string]any) bool {
	enabled := true
	if def.Name == "copilot" {
		if tools, ok := fields["tools"].([]any); ok {
			enabled = len(tools) > 0
		}
	} else if def.DisabledKey {
		if d, ok := fields["disabled"].(bool); ok {
			enabled = !d
		}
	} else {
		if e, ok := fields["enabled"].(bool); ok {
			enabled = e
		} else if d, ok := fields["disabled"].(bool); ok {
			enabled = !d
		}
	}
	if def.StateList != nil {
		if disabled := stateListNames(data, def.StateList); disabled[name] {
			enabled = false
		}
	}
	return enabled
}

// ensureEnabledState marks name enabled in data (StateList removal or
// per-entry key). For map sections the entry must already exist.
func ensureEnabledState(data map[string]any, def config.ToolDefinition, name string) {
	if def.StateList != nil {
		_ = applyStateList(data, def.StateList, name, true)
		return
	}
	_ = setServerEnabled(data, def.Name, name, true, def.DisabledKey)
}

// SyncCanonical pushes canonical servers into selected tools' config files.
// dryRun = true only reports what would change (missing entries plus
// definition/enable-state drift). Returns per-tool change count.
// Tools with commented JSON or undecodable configs are skipped (reported
// with 0 changes) so a push never destroys comments.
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
	names := make([]string, 0, len(cf.Servers))
	for n := range cf.Servers {
		names = append(names, n)
	}
	sort.Strings(names)

	result := map[string]int{}
	for _, def := range config.ToolDefinitions {
		if !wantByTool[def.Name] {
			continue
		}
		path := def.GetMCPServersPath(s.home)
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			if !os.IsNotExist(rerr) {
				result[def.Name] = 0
				continue
			}
			if dryRun {
				result[def.Name] = len(cf.Servers)
				continue
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				result[def.Name] = 0
				continue
			}
			// Start from an empty in-memory doc; the file is only
			// written below after a successful encode + backup.
			raw = nil
		}
		var data map[string]any
		if len(raw) == 0 {
			data = map[string]any{}
		} else {
			var hadComments bool
			var derr error
			data, hadComments, derr = decodeConfig(raw, def.Format)
			if derr != nil {
				result[def.Name] = 0
				continue
			}
			if hadComments && (def.Format == config.FormatJSON || def.Format == config.FormatJSONC) {
				result[def.Name] = 0
				continue
			}
		}
		root := findRootKey(data)
		if root == "" {
			root = defaultRootForTool(def)
			data[root] = map[string]any{}
		}

		changed := 0
		mutated := false
		if section, ok := data[root].(map[string]any); ok {
			for _, name := range names {
				srv := cf.Servers[name]
				fields, exists := asObject(section[name])
				if !exists {
					changed++
					if !dryRun {
						section[name] = canonicalEntry(srv)
						ensureEnabledState(data, def, name)
						mutated = true
					}
					continue
				}
				if !entryMatchesCanonical(fields, srv, def.Name, def.DisabledKey) ||
					!entryEnabled(data, def, name, fields) {
					changed++
					if !dryRun {
						// Preserve unknown per-tool keys (e.g. type/provider)
						// by merging canonical fields into the entry.
						fresh := canonicalEntry(srv)
						for k, v := range fresh {
							fields[k] = v
						}
						ensureEnabledState(data, def, name)
						mutated = true
					}
				}
			}
		} else if list, ok := data[root].([]any); ok {
			// List-shaped configs (Continue.dev): match by "name".
			byName := map[string]map[string]any{}
			for _, item := range list {
				if fields, ok := asObject(item); ok {
					if n, _ := fields["name"].(string); n != "" {
						byName[n] = fields
					}
				}
			}
			for _, name := range names {
				srv := cf.Servers[name]
				fields, exists := byName[name]
				if !exists {
					changed++
					if !dryRun {
						entry := canonicalEntry(srv)
						entry["name"] = name
						stateKey, value := stateKeyFor(def.DisabledKey, true)
						entry[stateKey] = value
						list = append(list, entry)
						mutated = true
					}
					continue
				}
				if !entryMatchesCanonical(fields, srv, def.Name, def.DisabledKey) ||
					!entryEnabled(data, def, name, fields) {
					changed++
					if !dryRun {
						fresh := canonicalEntry(srv)
						for k, v := range fresh {
							fields[k] = v
						}
						stateKey, value := stateKeyFor(def.DisabledKey, true)
						fields[stateKey] = value
						mutated = true
					}
				}
			}
			if mutated {
				data[root] = list
			}
		} else {
			result[def.Name] = 0
			continue
		}

		result[def.Name] = changed
		if dryRun || !mutated {
			continue
		}
		var out []byte
		switch def.Format {
		case config.FormatYAML:
			out, err = yaml.Marshal(data)
		case config.FormatTOML:
			out, err = toml.Marshal(data)
		default:
			var raw2 []byte
			var e2 error
			raw2, e2 = json.MarshalIndent(data, "", "  ")
			if e2 == nil {
				raw2 = append(raw2, '\n')
			}
			out, err = raw2, e2
		}
		if err != nil {
			continue
		}
		// File may not have existed: backup only when possible.
		var bk string
		if _, serr := os.Stat(path); serr == nil {
			var berr error
			bk, berr = backupFile(s.home, path)
			if berr != nil {
				continue
			}
		} else {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				continue
			}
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
	}
	return result, nil
}
