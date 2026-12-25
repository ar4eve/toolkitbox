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

// InitProjectCanonical creates <repo>/.toolkitbox/canonical.json seeded
// from snapshot servers whose scope is project. The project root must be
// known (via New() in a repo or SetProjectRoot in tests).
func (s *Scanner) InitProjectCanonical() (string, int, error) {
	if s.projectRoot == "" {
		return "", 0, fmt.Errorf("no project root detected (run inside a git repository)")
	}
	path := filepath.Join(s.projectRoot, ".toolkitbox", "canonical.json")
	if fileExists(path) {
		return path, 0, fmt.Errorf("project canonical already exists at %s", path)
	}
	cf := &CanonicalFile{SchemaVersion: 1, Servers: map[string]config.MCPServer{}}
	for _, m := range s.snap.MCPServers {
		if m.Scope != "project" {
			continue
		}
		entry := config.MCPServer{
			Name:         m.Name,
			Command:      m.Command,
			Args:         append([]string(nil), m.Args...),
			URL:          m.URL,
			Enabled:      true,
			Tools:        append([]string(nil), m.Tools...),
			ExcludeTools: append([]string(nil), m.ExcludeTools...),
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
	if err := saveCanonicalPath(path, cf); err != nil {
		return "", 0, err
	}
	s.bumpRev()
	return path, len(cf.Servers), nil
}

// ValidateCanonical checks canonical.json for structural problems without
// modifying anything. Messages are user-facing and stable.
func (s *Scanner) ValidateCanonical() ([]string, error) {
	cf, err := s.loadCanonical()
	if err != nil {
		return nil, err
	}
	var issues []string
	names := make([]string, 0, len(cf.Servers))
	for n := range cf.Servers {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		srv := cf.Servers[n]
		if !validServerName(n) {
			issues = append(issues, fmt.Sprintf("server %q: invalid name (no spaces or slashes)", n))
		}
		if strings.TrimSpace(srv.Command) == "" && strings.TrimSpace(srv.URL) == "" {
			issues = append(issues, fmt.Sprintf("server %q: needs a command or URL", n))
		}
		if srv.URL != "" && srv.Command == "" && len(srv.Args) > 0 {
			issues = append(issues, fmt.Sprintf("server %q: args set without command", n))
		}
		allow := map[string]bool{}
		for _, t := range srv.Tools {
			allow[t] = true
		}
		for _, t := range srv.ExcludeTools {
			if allow[t] {
				issues = append(issues, fmt.Sprintf("server %q: tool %q is in both allow and deny lists", n, t))
			}
		}
	}
	validTools := map[string]bool{}
	for _, d := range config.ToolDefinitions {
		validTools[d.Name] = true
	}
	profiles := make([]string, 0, len(cf.Profiles))
	for p := range cf.Profiles {
		profiles = append(profiles, p)
	}
	sort.Strings(profiles)
	for _, pn := range profiles {
		p := cf.Profiles[pn]
		if err := validateProfileName(pn); err != nil {
			issues = append(issues, fmt.Sprintf("profile %q: %v", pn, err))
		}
		if len(p.Servers) == 0 {
			issues = append(issues, fmt.Sprintf("profile %q: has no servers", pn))
		}
		for _, srv := range p.Servers {
			if _, ok := cf.Servers[srv]; !ok {
				issues = append(issues, fmt.Sprintf("profile %q: references unknown canonical server %q", pn, srv))
			}
		}
		for _, t := range p.Tools {
			if !validTools[t] {
				issues = append(issues, fmt.Sprintf("profile %q: unknown tool %q", pn, t))
			}
		}
	}
	if cf.ActiveProfile != "" {
		if _, ok := cf.Profiles[cf.ActiveProfile]; !ok {
			issues = append(issues, fmt.Sprintf("active_profile %q does not exist", cf.ActiveProfile))
		}
	}
	return issues, nil
}

// UpdateProfile edits a profile including rename, description, server list
// and optional target-tool subset. ActiveProfile follows renames.
func (s *Scanner) UpdateProfile(oldName, newName, desc string, servers, tools []string) error {
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	cf, err := s.loadCanonical()
	if err != nil {
		return err
	}
	if _, ok := cf.Profiles[oldName]; !ok {
		return fmt.Errorf("profile %q not found", oldName)
	}
	if err := validateProfileName(newName); err != nil {
		return err
	}
	if newName != oldName {
		if _, exists := cf.Profiles[newName]; exists {
			return fmt.Errorf("profile %q already exists", newName)
		}
	}
	cleaned := normalizeToolList(servers)
	if len(cleaned) == 0 {
		return fmt.Errorf("profile %q needs at least one server", newName)
	}
	for _, srv := range cleaned {
		if !s.seedCanonicalServer(cf, srv) {
			return fmt.Errorf("profile %q references unknown canonical server %q", newName, srv)
		}
	}
	cleanTools := normalizeToolList(tools)
	validTools := map[string]bool{}
	for _, d := range config.ToolDefinitions {
		validTools[d.Name] = true
	}
	for _, t := range cleanTools {
		if !validTools[t] {
			return fmt.Errorf("profile %q: unknown tool %q", newName, t)
		}
	}
	sort.Strings(cleaned)
	sort.Strings(cleanTools)
	if newName != oldName {
		delete(cf.Profiles, oldName)
		if cf.ActiveProfile == oldName {
			cf.ActiveProfile = newName
		}
	}
	cf.Profiles[newName] = CanonicalProfile{
		Description: strings.TrimSpace(desc),
		Servers:     cleaned,
		Tools:       cleanTools,
	}
	if err := s.saveCanonical(cf); err != nil {
		return err
	}
	s.bumpRev()
	return nil
}

// DiffServerFields returns human-readable field differences between two
// server definitions without leaking secret values.
func DiffServerFields(a, b config.MCPServer) []string {
	var out []string
	if a.Command != b.Command {
		out = append(out, fmt.Sprintf("command: %q vs %q", a.Command, b.Command))
	}
	if len(a.Args) != len(b.Args) || strings.Join(a.Args, "\x00") != strings.Join(b.Args, "\x00") {
		out = append(out, fmt.Sprintf("args differ (%d vs %d entries)", len(a.Args), len(b.Args)))
	}
	if a.URL != b.URL {
		out = append(out, "URL differs")
	}
	out = append(out, mapDiff("env", a.Env, b.Env)...)
	out = append(out, mapDiff("headers", a.Headers, b.Headers)...)
	if !sameToolSet(a.Tools, b.Tools) {
		out = append(out, fmt.Sprintf("allow tools differ (%s vs %s)", strings.Join(a.Tools, ","), strings.Join(b.Tools, ",")))
	}
	if !sameToolSet(a.ExcludeTools, b.ExcludeTools) {
		out = append(out, fmt.Sprintf("deny tools differ (%s vs %s)", strings.Join(a.ExcludeTools, ","), strings.Join(b.ExcludeTools, ",")))
	}
	return out
}

func mapDiff(label string, a, b map[string]string) []string {
	keys := map[string]bool{}
	for k := range a {
		keys[k] = true
	}
	for k := range b {
		keys[k] = true
	}
	sorted := make([]string, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	var out []string
	for _, k := range sorted {
		av, aok := a[k]
		bv, bok := b[k]
		if aok && bok && av == bv {
			continue
		}
		switch {
		case !aok:
			out = append(out, fmt.Sprintf("%s: missing %s key", label, k))
		case !bok:
			out = append(out, fmt.Sprintf("%s: extra %s key", label, k))
		default:
			out = append(out, fmt.Sprintf("%s: %s differs", label, k))
		}
	}
	return out
}

// findServerEntry walks decoded config data to locate a server definition
// by name, handling map, list, nested and project-scoped layouts.
func findServerEntry(data map[string]any, name string) (map[string]any, bool) {
	var walk func(any) (map[string]any, bool)
	looksLikeServer := func(m map[string]any) bool {
		for _, k := range []string{"command", "cmd", "url", "serverUrl", "httpUrl", "type", "args", "env", "environment", "envs", "headers", "http_headers"} {
			if _, ok := m[k]; ok {
				return true
			}
		}
		return false
	}
	walk = func(v any) (map[string]any, bool) {
		switch node := v.(type) {
		case map[string]any:
			if n, _ := node["name"].(string); n == name && looksLikeServer(node) {
				return node, true
			}
			if child, ok := node[name]; ok {
				if m, ok := asObject(child); ok && looksLikeServer(m) {
					return m, true
				}
			}
			keys := make([]string, 0, len(node))
			for k := range node {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				if m, ok := walk(node[k]); ok {
					return m, true
				}
			}
		case []any:
			for _, item := range node {
				if m, ok := walk(item); ok {
					return m, true
				}
			}
		}
		return nil, false
	}
	return walk(data)
}

func encodeConfigData(format config.Format, data map[string]any) ([]byte, error) {
	switch format {
	case config.FormatYAML:
		return yaml.Marshal(data)
	case config.FormatTOML:
		return toml.Marshal(data)
	default:
		raw, err := json.MarshalIndent(data, "", "  ")
		if err != nil {
			return nil, err
		}
		return append(raw, '\n'), nil
	}
}

// ReplaceClientSecret rewrites a literal env/header value in one client's
// config file for one server to an ${ENV_VAR} reference. The file is backed
// up and the change is undoable; comments-sensitive formats are refused
// rather than rewritten.
func (s *Scanner) ReplaceClientSecret(server config.MCPServer, source, key, envVar string) error {
	envVar = strings.TrimSpace(envVar)
	if !validEnvVarName(envVar) {
		return fmt.Errorf("env var name %q is invalid (use letters, digits, underscore)", envVar)
	}
	def := config.FindToolByName(server.Tool)
	if def == nil {
		return fmt.Errorf("unknown tool %q", server.Tool)
	}
	path := server.SourcePath
	if path == "" {
		path = def.GetMCPServersPath(s.home)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	data, hadComments, derr := decodeConfig(raw, def.Format)
	if derr != nil {
		return derr
	}
	if hadComments && (def.Format == config.FormatJSON || def.Format == config.FormatJSONC) {
		return ErrCommentedConfig
	}
	if def.Format == config.FormatTOML && hasTOMLComments(raw) {
		return ErrCommentedConfig
	}
	if def.Format == config.FormatYAML && hasYAMLComments(raw) {
		return ErrCommentedConfig
	}
	entry, ok := findServerEntry(data, server.Name)
	if !ok {
		return fmt.Errorf("server %q not found in %s", server.Name, path)
	}
	spec := canonicalSpecFor(*def, data)
	ref := "${" + envVar + "}"
	desc := fmt.Sprintf("Replace literal %s in %s/%s with %s", key, server.Tool, server.Name, ref)
	switch source {
	case "env":
		envObj, ok := asObject(entry[spec.envKey])
		if !ok {
			envObj = nil
		}
		if envObj == nil {
			for _, alt := range []string{"env", "environment", "envs"} {
				if m, ok := asObject(entry[alt]); ok {
					envObj = m
					break
				}
			}
		}
		if envObj == nil {
			return fmt.Errorf("server %q has no env map in %s", server.Name, path)
		}
		old, ok := envObj[key]
		if !ok {
			return fmt.Errorf("server %q env %q not found in %s", server.Name, key, path)
		}
		if s, ok := old.(string); ok && strings.Contains(s, "${") {
			return fmt.Errorf("env %q is already an environment reference", key)
		}
		envObj[key] = ref
	case "headers":
		if spec.headersMode == "codex" {
			// Codex resolves env-backed headers through env_http_headers or
			// bearer_token_env_var; literal http_headers are removed.
			httpHeaders, _ := asObject(entry["http_headers"])
			old, ok := httpHeaders[key]
			if !ok {
				return fmt.Errorf("server %q header %q not found in %s", server.Name, key, path)
			}
			if s, ok := old.(string); ok && strings.Contains(s, "${") {
				return fmt.Errorf("header %q is already an environment reference", key)
			}
			delete(httpHeaders, key)
			if len(httpHeaders) == 0 {
				delete(entry, "http_headers")
			}
			if key == "Authorization" {
				entry["bearer_token_env_var"] = envVar
			} else {
				envHeaders, _ := asObject(entry["env_http_headers"])
				if envHeaders == nil {
					envHeaders = map[string]any{}
				}
				envHeaders[key] = envVar
				entry["env_http_headers"] = envHeaders
			}
		} else {
			headersKey := spec.headersMode
			if headersKey == "" {
				headersKey = "headers"
			}
			headersObj, ok := asObject(entry[headersKey])
			if !ok {
				if m, ok := asObject(entry["headers"]); ok {
					headersObj = m
				}
			}
			if headersObj == nil {
				return fmt.Errorf("server %q has no headers map in %s", server.Name, path)
			}
			old, ok := headersObj[key]
			if !ok {
				return fmt.Errorf("server %q header %q not found in %s", server.Name, key, path)
			}
			oldStr, _ := old.(string)
			if strings.Contains(oldStr, "${") {
				return fmt.Errorf("header %q is already an environment reference", key)
			}
			if strings.HasPrefix(oldStr, "Bearer ") {
				ref = "Bearer " + ref
			}
			headersObj[key] = ref
		}
	default:
		return fmt.Errorf("cannot rewrite %q secrets (only env/headers)", source)
	}
	out, err := encodeConfigData(def.Format, data)
	if err != nil {
		return err
	}
	bk, err := backupFile(s.home, path)
	if err != nil {
		return err
	}
	if err := atomicWrite(path, out, currentMode(path)); err != nil {
		return err
	}
	s.recordOp(undoOp{kind: opConfigWrite, desc: desc, path: path, backup: bk})
	// Reflect the change in the in-memory snapshot so Audit updates without
	// waiting for a rescan; UndoLast triggers a rescan in the TUI.
	update := func(m *config.MCPServer) {
		if m.Key() != server.Key() {
			return
		}
		if source == "env" {
			if m.Env == nil {
				m.Env = map[string]string{}
			}
			m.Env[key] = "${" + envVar + "}"
		} else {
			if m.Headers == nil {
				m.Headers = map[string]string{}
			}
			val := "${" + envVar + "}"
			if key == "Authorization" {
				val = "Bearer ${" + envVar + "}"
			}
			m.Headers[key] = val
		}
	}
	for i := range s.snap.MCPServers {
		update(&s.snap.MCPServers[i])
	}
	for ti := range s.snap.Tools {
		for mi := range s.snap.Tools[ti].MCPServers {
			update(&s.snap.Tools[ti].MCPServers[mi])
		}
	}
	s.bumpRev()
	return nil
}
