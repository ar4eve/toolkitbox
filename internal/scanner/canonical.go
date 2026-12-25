package scanner

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ar4eve/toolkitbox/internal/config"
	toml "github.com/pelletier/go-toml/v2"
	"gopkg.in/yaml.v3"
)

// CanonicalFile is the SDK-agnostic single-source-of-truth for MCP servers.
// Users edit this once, then SyncCanonical pushes to N tools. Stored at
// ~/.toolkitbox/canonical.json.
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
	dir := config.ToolkitDir(home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cf, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	// canonical.json can contain literal env/header values: keep it 0600.
	tmp, err := os.CreateTemp(dir, ".canonical-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, canonicalPath(home)); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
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
		entry := config.MCPServer{
			Name:    m.Name,
			Command: m.Command,
			Args:    append([]string(nil), m.Args...),
			URL:     m.URL,
			Enabled: true,
		}
		if len(m.Env) > 0 {
			entry.Env = map[string]string{}
			for k, v := range m.Env {
				entry.Env[k] = v
			}
		}
		if len(m.Headers) > 0 {
			entry.Headers = map[string]string{}
			for k, v := range m.Headers {
				entry.Headers[k] = v
			}
		}
		cf.Servers[m.Name] = entry
	}
	if err := SaveCanonical(home, cf); err != nil {
		return "", err
	}
	return path, nil
}

// canonicalSpec describes how one client stores a server definition.
// The read parser tolerates aliases, which is why sync must compare and
// write against this per-tool shape instead: real clients ignore fields
// they do not know.
type canonicalSpec struct {
	root         string
	nested       string // e.g. OpenCode V2 "servers" under "mcp"
	list         bool   // Continue.dev: mcpServers is an array of entries
	commandKey   string // "command" or Goose "cmd"
	commandArray bool   // OpenCode: command is [exe, args...]
	envKey       string // "env", "environment", "envs"
	urlKey       string
	headersMode  string // "headers", "codex", or "" for none
	includeName  bool
	includeType  bool
	stateKey     string // "enabled", "disabled", or "" when the entry has no state key
	stateEnabled bool   // value written to stateKey for an enabled new entry
}

func baseSpec(def config.ToolDefinition) canonicalSpec {
	return canonicalSpec{
		root:        "mcpServers",
		commandKey:  "command",
		envKey:      "env",
		urlKey:      "url",
		headersMode: "headers",
	}
}

// canonicalSpecFor resolves the exact layout a tool reads. OpenCode has
// two layouts (V1 flat mcp.<name> with enabled, V2 nested
// mcp.servers.<name> with disabled, array command, environment).
func canonicalSpecFor(def config.ToolDefinition, data map[string]any) canonicalSpec {
	spec := baseSpec(def)
	switch def.Name {
	case "opencode":
		spec.root = "mcp"
		spec.commandArray = true
		spec.envKey = "environment"
		spec.includeType = true
		spec.headersMode = "headers"
		if opencodeUsesV2(data) {
			spec.nested = "servers"
			spec.stateKey = "disabled"
			spec.stateEnabled = false
		} else {
			spec.stateKey = "enabled"
			spec.stateEnabled = true
		}
	case "cursor", "cline", "windsurf", "trae", "amazonq", "roo":
		spec.stateKey = "disabled"
		spec.stateEnabled = false
		if def.Name == "windsurf" {
			spec.urlKey = "serverUrl"
		}
	case "crush":
		spec.root = "mcp"
		spec.stateKey = "disabled"
		spec.stateEnabled = false
	case "kilo":
		spec.root = "mcp"
		spec.stateKey = "enabled"
		spec.stateEnabled = true
	case "gemini", "qwen":
		spec.urlKey = "httpUrl"
		// State is in mcp.excluded (StateList); entries have no key.
	case "claude":
		spec.stateKey = ""
	case "continue":
		spec.list = true
		spec.includeName = true
		spec.stateKey = "disabled"
		spec.stateEnabled = false
	case "codex":
		spec.root = "mcp_servers"
		spec.headersMode = "codex"
		spec.stateKey = "enabled"
		spec.stateEnabled = true
	case "goose":
		spec.root = "extensions"
		spec.commandKey = "cmd"
		spec.envKey = "envs"
		spec.urlKey = "uri"
		spec.includeName = true
		spec.includeType = true
		spec.stateKey = "enabled"
		spec.stateEnabled = true
	case "zed":
		spec.root = "context_servers"
		spec.stateKey = ""
	case "copilot":
		spec.stateKey = ""
	}
	return spec
}

func opencodeUsesV2(data map[string]any) bool {
	mcp, ok := asObject(data["mcp"])
	if !ok || len(mcp) == 0 {
		return true
	}
	if _, ok := asObject(mcp["servers"]); ok {
		return true
	}
	// Non-empty flat mcp with at least one server-shaped value is V1.
	for k, v := range mcp {
		if k == "servers" {
			continue
		}
		if obj, ok := asObject(v); ok {
			if _, hasCmd := obj["command"]; hasCmd {
				return false
			}
			if _, hasURL := obj["url"]; hasURL {
				return false
			}
		}
	}
	return true
}

func (s canonicalSpec) typeFor(srv config.MCPServer) string {
	if srv.URL != "" {
		if s.root == "extensions" { // Goose
			return "streamable_http"
		}
		return "remote"
	}
	if s.root == "extensions" { // Goose
		return "stdio"
	}
	return "local"
}

func (s canonicalSpec) effectiveURLKey(srv config.MCPServer) string {
	// Gemini/Qwen: httpUrl is streamable HTTP; url is legacy SSE.
	if s.urlKey == "httpUrl" {
		if strings.HasSuffix(strings.TrimRight(srv.URL, "/"), "/sse") {
			return "url"
		}
	}
	return s.urlKey
}

func canonicalEntry(srv config.MCPServer, spec canonicalSpec) map[string]any {
	entry := map[string]any{}
	if spec.includeName {
		entry["name"] = srv.Name
	}
	if spec.includeType {
		entry["type"] = spec.typeFor(srv)
	}
	if srv.Command != "" {
		if spec.commandArray {
			cmd := make([]any, 0, 1+len(srv.Args))
			cmd = append(cmd, srv.Command)
			for _, a := range srv.Args {
				cmd = append(cmd, a)
			}
			entry["command"] = cmd
		} else {
			entry[spec.commandKey] = srv.Command
			if len(srv.Args) > 0 {
				args := make([]any, len(srv.Args))
				for i, a := range srv.Args {
					args[i] = a
				}
				entry["args"] = args
			}
		}
	}
	if srv.URL != "" {
		entry[spec.effectiveURLKey(srv)] = srv.URL
	}
	if len(srv.Env) > 0 {
		entry[spec.envKey] = stringMapAny(srv.Env)
	}
	if len(srv.Headers) > 0 {
		applyCanonicalHeaders(entry, srv.Headers, spec.headersMode)
	}
	if spec.stateKey != "" {
		entry[spec.stateKey] = spec.stateEnabled
	}
	return entry
}

func stringMapAny(in map[string]string) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func applyCanonicalHeaders(entry map[string]any, headers map[string]string, mode string) {
	if mode == "" {
		mode = "headers"
	}
	if mode != "codex" {
		entry[mode] = stringMapAny(headers)
		return
	}
	httpHeaders := map[string]any{}
	envHeaders := map[string]any{}
	bearerEnv := ""
	for k, v := range headers {
		if k == "Authorization" && strings.HasPrefix(v, "Bearer ${") && strings.HasSuffix(v, "}") {
			name := strings.TrimSuffix(strings.TrimPrefix(v, "Bearer ${"), "}")
			if name != "" {
				bearerEnv = name
				continue
			}
		}
		if strings.HasPrefix(v, "${") && strings.HasSuffix(v, "}") {
			name := strings.TrimSuffix(strings.TrimPrefix(v, "${"), "}")
			if name != "" {
				envHeaders[k] = name
				continue
			}
		}
		httpHeaders[k] = v
	}
	if len(httpHeaders) > 0 {
		entry["http_headers"] = httpHeaders
	}
	if len(envHeaders) > 0 {
		entry["env_http_headers"] = envHeaders
	}
	if bearerEnv != "" {
		entry["bearer_token_env_var"] = bearerEnv
	}
}

func mapsEqualStrings(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}

// entryMatchesSpec reports whether an existing entry has both the right
// values and the exact field shape the client reads.
func entryMatchesSpec(fields map[string]any, name string, srv config.MCPServer, def config.ToolDefinition, spec canonicalSpec) bool {
	got, ok := parseServerEntry(fields, name, def.Name, def.DisabledKey)
	if !ok {
		return false
	}
	if canonicalServerDef(got) != canonicalServerDef(srv) {
		return false
	}
	if len(srv.Headers) > 0 && !mapsEqualStrings(parseRemoteHeaders(fields), srv.Headers) {
		return false
	}
	if srv.Command != "" {
		if spec.commandArray {
			if _, ok := fields["command"].([]any); !ok {
				return false
			}
			if _, ok := fields["args"]; ok {
				return false
			}
		} else if _, ok := fields[spec.commandKey].(string); !ok {
			return false
		}
	} else if spec.commandKey == "cmd" {
		if _, ok := fields["cmd"]; ok {
			return false
		}
	}
	if srv.URL != "" {
		if v, ok := fields[spec.effectiveURLKey(srv)].(string); !ok || v != srv.URL {
			return false
		}
	}
	if len(srv.Env) > 0 {
		if !mapsEqualStrings(coerceStringMap(fields[spec.envKey]), srv.Env) {
			return false
		}
	}
	if spec.includeName {
		if n, _ := fields["name"].(string); n != name {
			return false
		}
	}
	if spec.includeType {
		if t, _ := fields["type"].(string); t != spec.typeFor(srv) {
			return false
		}
	}
	return true
}

// mergeCanonicalEntry rewrites the canonical fields in an existing
// entry while leaving unknown per-tool keys and state keys untouched.
func mergeCanonicalEntry(fields map[string]any, name string, srv config.MCPServer, spec canonicalSpec) {
	for _, k := range []string{"command", "cmd", "args", "env", "envs", "environment",
		"url", "serverUrl", "uri", "httpUrl", "headers", "http_headers", "env_http_headers",
		"bearer_token", "bearer_token_env_var"} {
		delete(fields, k)
	}
	freshSpec := spec
	freshSpec.stateKey = "" // preserve per-tool enable state
	fresh := canonicalEntry(srv, freshSpec)
	for k, v := range fresh {
		fields[k] = v
	}
	if spec.includeName {
		fields["name"] = name
	}
}

// hasYAMLComments reports whether raw YAML has a # comment outside
// quotes. yaml.Marshal drops comments, so callers refuse to rewrite.
func hasYAMLComments(raw []byte) bool {
	for _, line := range strings.Split(string(raw), "\n") {
		inSingle, inDouble := false, false
		for i := 0; i < len(line); i++ {
			c := line[i]
			switch c {
			case '\'':
				if !inDouble {
					inSingle = !inSingle
				}
			case '"':
				if !inSingle {
					inDouble = !inDouble
				}
			case '#':
				if !inSingle && !inDouble && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t') {
					return true
				}
			}
		}
	}
	return false
}

// SyncCanonical pushes canonical servers into selected tools' config files.
// dryRun = true only reports what would change (missing entries plus
// definition mismatches). Enable state is preserved per tool.
//
// Safety: with no explicit target list only installed tools are touched
// (config exists or CLI on PATH); commented JSON/JSONC/YAML/TOML configs
// are skipped rather than rewritten; existing entries keep their
// enabled/disabled state.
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
	auto := len(wantByTool) == 0
	if auto {
		for _, def := range config.ToolDefinitions {
			if def.IsInstalled(s.home) {
				wantByTool[def.Name] = true
			}
		}
	}
	names := make([]string, 0, len(cf.Servers))
	for n := range cf.Servers {
		names = append(names, n)
	}
	sort.Strings(names)

	result := map[string]int{}
	skipped := map[string]string{}
	defer func() { s.syncSkipped = skipped }()
	for _, def := range config.ToolDefinitions {
		if !wantByTool[def.Name] {
			continue
		}
		path := def.GetMCPServersPath(s.home)
		raw, rerr := os.ReadFile(path)
		existed := rerr == nil
		if rerr != nil {
			if !os.IsNotExist(rerr) {
				result[def.Name] = 0
				skipped[def.Name] = "cannot read config"
				continue
			}
			if auto && !def.IsInstalled(s.home) {
				result[def.Name] = 0
				continue
			}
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
				skipped[def.Name] = "cannot decode config"
				continue
			}
			if hadComments && (def.Format == config.FormatJSON || def.Format == config.FormatJSONC) {
				result[def.Name] = 0
				skipped[def.Name] = "config has comments"
				continue
			}
			if def.Format == config.FormatTOML && hasTOMLComments(raw) {
				result[def.Name] = 0
				skipped[def.Name] = "config has comments"
				continue
			}
			if def.Format == config.FormatYAML && hasYAMLComments(raw) {
				result[def.Name] = 0
				skipped[def.Name] = "config has comments"
				continue
			}
		}

		spec := canonicalSpecFor(def, data)

		changed := 0
		mutated := false
		if spec.list {
			list, _ := data[spec.root].([]any)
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
				srv.Name = name
				fields, exists := byName[name]
				if !exists {
					changed++
					if !dryRun {
						entry := canonicalEntry(srv, spec)
						list = append(list, entry)
						byName[name] = entry
						mutated = true
					}
					continue
				}
				if !entryMatchesSpec(fields, name, srv, def, spec) {
					changed++
					if !dryRun {
						mergeCanonicalEntry(fields, name, srv, spec)
						mutated = true
					}
				}
			}
			if !dryRun && mutated {
				data[spec.root] = list
			}
		} else {
			var container map[string]any
			rootVal, rootOK := data[spec.root]
			if !rootOK {
				container = map[string]any{}
				if !dryRun {
					data[spec.root] = container
				}
			} else if m, ok := asObject(rootVal); ok {
				container = m
			} else {
				result[def.Name] = 0
				skipped[def.Name] = "unexpected config layout"
				continue
			}
			if spec.nested != "" {
				if nv, ok := asObject(container[spec.nested]); ok {
					container = nv
				} else if container[spec.nested] != nil {
					result[def.Name] = 0
					skipped[def.Name] = "unexpected config layout"
					continue
				} else {
					nested := map[string]any{}
					if !dryRun {
						container[spec.nested] = nested
					}
					container = nested
				}
			}
			for _, name := range names {
				srv := cf.Servers[name]
				srv.Name = name
				fields, exists := asObject(container[name])
				if !exists {
					changed++
					if !dryRun {
						container[name] = canonicalEntry(srv, spec)
						mutated = true
					}
					continue
				}
				if !entryMatchesSpec(fields, name, srv, def, spec) {
					changed++
					if !dryRun {
						mergeCanonicalEntry(fields, name, srv, spec)
						mutated = true
					}
				}
			}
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
		var bk string
		if existed {
			bk, err = backupFile(s.home, path)
			if err != nil {
				continue
			}
		} else {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				continue
			}
		}
		mode := os.FileMode(0o600)
		if existed {
			mode = currentMode(path)
		}
		if err := atomicWrite(path, out, mode); err != nil {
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
