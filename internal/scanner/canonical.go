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

// CanonicalProfile is a named subset of canonical servers used as a tool
// budget (e.g. "work" vs "personal"): syncing with an active profile
// writes only its servers and removes other canonical servers from the
// targeted tools. Unknown/custom servers in a tool config are untouched.
type CanonicalProfile struct {
	Description string   `json:"description,omitempty"`
	Servers     []string `json:"servers"`
	Tools       []string `json:"tools,omitempty"`  // optional target tool subset
	Skills      []string `json:"skills,omitempty"` // canonical skill names linked by stack apply
	Agents      []string `json:"agents,omitempty"` // custom agent names enabled by stack apply
}

// ProfileInfo is the TUI/CLI view of one profile.
type ProfileInfo struct {
	Name        string
	Description string
	Servers     []string
	Tools       []string
	Skills      []string
	Agents      []string
	Active      bool
}

// SyncChange is one per-server add/update/remove performed (or planned)
// by a canonical sync, used by the TUI preview and CLI diff output.
type SyncChange struct {
	Tool   string `json:"tool"`
	Name   string `json:"name"`
	Action string `json:"action"` // add | update | remove
}

// CanonicalFile is the SDK-agnostic single-source-of-truth for MCP servers.
// Users edit this once, then SyncCanonical pushes to N tools. Stored at
// ~/.toolkitbox/canonical.json.
type CanonicalFile struct {
	SchemaVersion int                         `json:"schema_version,omitempty"`
	Servers       map[string]config.MCPServer `json:"servers"` // name -> definition (tool ignored)
	Profiles      map[string]CanonicalProfile `json:"profiles,omitempty"`
	ActiveProfile string                      `json:"active_profile,omitempty"`
}

func canonicalPath(home string) string {
	return filepath.Join(config.ToolkitDir(home), "canonical.json")
}

// canonicalFilePath prefers a repo project canonical when one exists.
func (s *Scanner) canonicalFilePath() string {
	if s.projectRoot != "" {
		p := filepath.Join(s.projectRoot, ".toolkitbox", "canonical.json")
		if fileExists(p) {
			return p
		}
	}
	return canonicalPath(s.home)
}

// CanonicalScope reports "project" when a repo project canonical is active.
func (s *Scanner) CanonicalScope() string {
	if s.projectRoot != "" && fileExists(filepath.Join(s.projectRoot, ".toolkitbox", "canonical.json")) {
		return "project"
	}
	return "global"
}

func (s *Scanner) loadCanonical() (*CanonicalFile, error) {
	return loadCanonicalPath(s.canonicalFilePath())
}

func (s *Scanner) saveCanonical(cf *CanonicalFile) error {
	return saveCanonicalPath(s.canonicalFilePath(), cf)
}

// LoadCanonical reads the canonical file if it exists.
func LoadCanonical(home string) (*CanonicalFile, error) {
	return loadCanonicalPath(canonicalPath(home))
}

func loadCanonicalPath(path string) (*CanonicalFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &CanonicalFile{Servers: map[string]config.MCPServer{}, Profiles: map[string]CanonicalProfile{}}, nil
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
	if cf.Profiles == nil {
		cf.Profiles = map[string]CanonicalProfile{}
	}
	if cf.SchemaVersion == 0 {
		cf.SchemaVersion = 1
	}
	return &cf, nil
}

// validateProfileName rejects empty, reserved, or path-ish names.
func validateProfileName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("profile name is required")
	}
	if strings.EqualFold(name, "all") {
		return fmt.Errorf("profile name %q is reserved (means all servers)", name)
	}
	if strings.ContainsAny(name, " 	\n\r/\\") {
		return fmt.Errorf("profile name %q cannot contain whitespace or slashes", name)
	}
	return nil
}

// CanonicalProfiles lists profiles sorted by name plus the active profile
// (empty means all servers).
func (s *Scanner) CanonicalProfiles() ([]ProfileInfo, string, error) {
	cf, err := s.loadCanonical()
	if err != nil {
		return nil, "", err
	}
	names := make([]string, 0, len(cf.Profiles))
	for n := range cf.Profiles {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]ProfileInfo, 0, len(names))
	for _, n := range names {
		p := cf.Profiles[n]
		servers := append([]string(nil), p.Servers...)
		out = append(out, ProfileInfo{
			Name:        n,
			Description: p.Description,
			Servers:     servers,
			Tools:       append([]string(nil), p.Tools...),
			Skills:      append([]string(nil), p.Skills...),
			Agents:      append([]string(nil), p.Agents...),
			Active:      cf.ActiveProfile == n,
		})
	}
	return out, cf.ActiveProfile, nil
}

// seedCanonicalServer fills a missing canonical entry from the current
// snapshot (first matching server name), so profiles and tool filters can
// be authored in the TUI before the first canonical export.
func (s *Scanner) seedCanonicalServer(cf *CanonicalFile, name string) bool {
	if _, ok := cf.Servers[name]; ok {
		return true
	}
	for _, m := range s.snap.MCPServers {
		if m.Name != name {
			continue
		}
		srv := config.MCPServer{
			Name:    m.Name,
			Command: m.Command,
			Args:    append([]string(nil), m.Args...),
			URL:     m.URL,
			Enabled: true,
		}
		if len(m.Env) > 0 {
			srv.Env = map[string]string{}
			for k, v := range m.Env {
				srv.Env[k] = v
			}
		}
		if len(m.Headers) > 0 {
			srv.Headers = map[string]string{}
			for k, v := range m.Headers {
				srv.Headers[k] = v
			}
		}
		cf.Servers[name] = srv
		return true
	}
	return false
}

// SetProfile creates or updates a named profile. Servers missing from
// canonical.json are seeded from the current snapshot when possible.
func (s *Scanner) SetProfile(name, desc string, servers []string) error {
	name = strings.TrimSpace(name)
	if err := validateProfileName(name); err != nil {
		return err
	}
	cf, err := s.loadCanonical()
	if err != nil {
		return err
	}
	cleaned := normalizeToolList(servers)
	if len(cleaned) == 0 {
		return fmt.Errorf("profile %q needs at least one server", name)
	}
	for _, srv := range cleaned {
		if !s.seedCanonicalServer(cf, srv) {
			return fmt.Errorf("profile %q references unknown canonical server %q", name, srv)
		}
	}
	sort.Strings(cleaned)
	if cf.Profiles == nil {
		cf.Profiles = map[string]CanonicalProfile{}
	}
	existing := cf.Profiles[name]
	cf.Profiles[name] = CanonicalProfile{
		Description: strings.TrimSpace(desc),
		Servers:     cleaned,
		Tools:       existing.Tools,
		Skills:      existing.Skills,
		Agents:      existing.Agents,
	}
	if err := s.saveCanonicalUndo(cf, "Set profile "+name); err != nil {
		return err
	}
	s.bumpRev()
	return nil
}

// SetProfileTools restricts a profile to a subset of tools (empty clears).
func (s *Scanner) SetProfileTools(name string, tools []string) error {
	name = strings.TrimSpace(name)
	cf, err := s.loadCanonical()
	if err != nil {
		return err
	}
	p, ok := cf.Profiles[name]
	if !ok {
		return fmt.Errorf("profile %q not found", name)
	}
	cleaned := normalizeToolList(tools)
	valid := map[string]bool{}
	for _, def := range config.ToolDefinitions {
		valid[def.Name] = true
	}
	for _, t := range cleaned {
		if !valid[t] {
			return fmt.Errorf("unknown tool %q in profile %q", t, name)
		}
	}
	p.Tools = cleaned
	cf.Profiles[name] = p
	if err := s.saveCanonicalUndo(cf, "Set profile targets "+name); err != nil {
		return err
	}
	s.bumpRev()
	return nil
}

// SetProfileExtras sets the stack skill and agent selections for a profile.
func (s *Scanner) SetProfileExtras(name string, skills, agents []string) error {
	name = strings.TrimSpace(name)
	cf, err := s.loadCanonical()
	if err != nil {
		return err
	}
	p, ok := cf.Profiles[name]
	if !ok {
		return fmt.Errorf("profile %q not found", name)
	}
	p.Skills = normalizeToolList(skills)
	p.Agents = normalizeToolList(agents)
	cf.Profiles[name] = p
	if err := s.saveCanonicalUndo(cf, "Set stack extras "+name); err != nil {
		return err
	}
	s.bumpRev()
	return nil
}

// DeleteProfile removes a named profile; servers are untouched.
func (s *Scanner) DeleteProfile(name string) error {
	name = strings.TrimSpace(name)
	if _, ok := map[string]bool{"": true, "all": true}[strings.ToLower(name)]; ok {
		return fmt.Errorf("cannot delete %q", name)
	}
	cf, err := s.loadCanonical()
	if err != nil {
		return err
	}
	if _, ok := cf.Profiles[name]; !ok {
		return fmt.Errorf("profile %q not found", name)
	}
	delete(cf.Profiles, name)
	if cf.ActiveProfile == name {
		cf.ActiveProfile = ""
	}
	if err := s.saveCanonicalUndo(cf, "Delete profile "+name); err != nil {
		return err
	}
	s.bumpRev()
	return nil
}

// UseProfile sets the active profile. "" or "all" clears it.
func (s *Scanner) UseProfile(name string) error {
	name = strings.TrimSpace(name)
	if name == "" || strings.EqualFold(name, "all") {
		name = ""
	}
	cf, err := s.loadCanonical()
	if err != nil {
		return err
	}
	if name != "" {
		if _, ok := cf.Profiles[name]; !ok {
			return fmt.Errorf("profile %q not found", name)
		}
	}
	cf.ActiveProfile = name
	desc := "Activate profile " + name
	if name == "" {
		desc = "Activate all canonical servers"
	}
	if err := s.saveCanonicalUndo(cf, desc); err != nil {
		return err
	}
	s.bumpRev()
	return nil
}

// CanonicalServers returns a copy of the canonical server map (used by
// audit to scan canonical.json for literal secrets).
func (s *Scanner) CanonicalServers() map[string]config.MCPServer {
	cf, err := s.loadCanonical()
	if err != nil || cf == nil {
		return nil
	}
	out := make(map[string]config.MCPServer, len(cf.Servers))
	for k, v := range cf.Servers {
		out[k] = v
	}
	return out
}

// CanonicalPath exposes the active canonical file path (project or global).
func (s *Scanner) CanonicalPath() string {
	return s.canonicalFilePath()
}

// CanonicalServer returns a canonical server definition by name, if present.
func (s *Scanner) CanonicalServer(name string) (*config.MCPServer, error) {
	cf, err := s.loadCanonical()
	if err != nil {
		return nil, err
	}
	srv, ok := cf.Servers[name]
	if !ok {
		return nil, fmt.Errorf("server %q not found in canonical.json", name)
	}
	return &srv, nil
}

// SetServerToolFilter stores per-server allow/deny tool names in canonical
// .json. If the server is not canonical yet it is seeded from the current
// snapshot (first matching definition) so the filter can be authored from
// the TUI before the first sync. It also updates snapshot copies in memory.
func (s *Scanner) SetServerToolFilter(serverName string, allow, deny []string) error {
	allow = normalizeToolList(allow)
	deny = normalizeToolList(deny)
	if allow != nil && deny != nil {
		inAllow := map[string]bool{}
		for _, t := range allow {
			inAllow[t] = true
		}
		for _, t := range deny {
			if inAllow[t] {
				return fmt.Errorf("tool %q appears in both allow and deny lists", t)
			}
		}
	}
	cf, err := s.loadCanonical()
	if err != nil {
		return err
	}
	srv, ok := cf.Servers[serverName]
	if !ok {
		if !s.seedCanonicalServer(cf, serverName) {
			return fmt.Errorf("server %q not found in snapshot or canonical.json", serverName)
		}
		srv = cf.Servers[serverName]
	}
	srv.Tools = allow
	srv.ExcludeTools = deny
	cf.Servers[serverName] = srv
	if err := s.saveCanonical(cf); err != nil {
		return err
	}
	for i := range s.snap.MCPServers {
		if s.snap.MCPServers[i].Name == serverName {
			s.snap.MCPServers[i].Tools = allow
			s.snap.MCPServers[i].ExcludeTools = deny
		}
	}
	for ti := range s.snap.Tools {
		for mi := range s.snap.Tools[ti].MCPServers {
			m := &s.snap.Tools[ti].MCPServers[mi]
			if m.Name == serverName {
				s.snap.Tools[ti].MCPServers[mi].Tools = allow
				s.snap.Tools[ti].MCPServers[mi].ExcludeTools = deny
			}
		}
	}
	s.bumpRev()
	return nil
}

func validServerName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 {
		return false
	}
	for _, r := range name {
		if r <= ' ' || r == '/' || r == '\\' {
			return false
		}
	}
	return true
}

// SaveCanonicalServer creates or replaces one canonical server definition.
func (s *Scanner) SaveCanonicalServer(name string, srv config.MCPServer) error {
	name = strings.TrimSpace(name)
	if !validServerName(name) {
		return fmt.Errorf("server name is required (no spaces or slashes)")
	}
	if strings.TrimSpace(srv.Command) == "" && strings.TrimSpace(srv.URL) == "" {
		return fmt.Errorf("server %q needs a command or URL", name)
	}
	cf, err := s.loadCanonical()
	if err != nil {
		return err
	}
	entry := config.MCPServer{
		Name:         name,
		Command:      strings.TrimSpace(srv.Command),
		Args:         append([]string(nil), srv.Args...),
		URL:          strings.TrimSpace(srv.URL),
		Enabled:      true,
		Tools:        normalizeToolList(srv.Tools),
		ExcludeTools: normalizeToolList(srv.ExcludeTools),
	}
	if len(srv.Env) > 0 {
		entry.Env = map[string]string{}
		for k, v := range srv.Env {
			entry.Env[k] = v
		}
	}
	if len(srv.Headers) > 0 {
		entry.Headers = map[string]string{}
		for k, v := range srv.Headers {
			entry.Headers[k] = v
		}
	}
	cf.Servers[name] = entry
	if err := s.saveCanonicalUndo(cf, "Save server "+name+" in canonical.json"); err != nil {
		return err
	}
	s.bumpRev()
	return nil
}

// saveCanonicalUndo writes canonical.json after backing it up and records
// an undo entry so TUI edits stay reversible.
func (s *Scanner) saveCanonicalUndo(cf *CanonicalFile, desc string) error {
	path := s.canonicalFilePath()
	var bk string
	if fileExists(path) {
		bk, _ = backupFile(s.home, path)
	}
	if err := s.saveCanonical(cf); err != nil {
		return err
	}
	s.recordOp(undoOp{kind: opConfigWrite, desc: desc, path: path, backup: bk})
	return nil
}

// DeleteCanonicalServer removes a server from canonical.json (client
// configs are untouched; sync or toggle handles those separately).
func (s *Scanner) DeleteCanonicalServer(name string) error {
	cf, err := s.loadCanonical()
	if err != nil {
		return err
	}
	if _, ok := cf.Servers[name]; !ok {
		return fmt.Errorf("server %q not found in canonical.json", name)
	}
	delete(cf.Servers, name)
	for pn, p := range cf.Profiles {
		kept := make([]string, 0, len(p.Servers))
		for _, srv := range p.Servers {
			if srv != name {
				kept = append(kept, srv)
			}
		}
		p.Servers = kept
		cf.Profiles[pn] = p
	}
	if err := s.saveCanonicalUndo(cf, "Delete server "+name+" from canonical.json"); err != nil {
		return err
	}
	s.bumpRev()
	return nil
}

// AdoptServerDefinition copies one observed client definition into
// canonical.json (preserving existing canonical tool filters when the
// source has none). The caller can then preview and sync.
func (s *Scanner) AdoptServerDefinition(server config.MCPServer) error {
	if !validServerName(server.Name) {
		return fmt.Errorf("server name is missing or invalid")
	}
	if server.Command == "" && server.URL == "" {
		return fmt.Errorf("server %q has no command or URL", server.Name)
	}
	cf, err := s.loadCanonical()
	if err != nil {
		return err
	}
	entry := config.MCPServer{
		Name:    server.Name,
		Command: server.Command,
		Args:    append([]string(nil), server.Args...),
		URL:     server.URL,
		Enabled: true,
	}
	if len(server.Env) > 0 {
		entry.Env = map[string]string{}
		for k, v := range server.Env {
			entry.Env[k] = v
		}
	}
	if len(server.Headers) > 0 {
		entry.Headers = map[string]string{}
		for k, v := range server.Headers {
			entry.Headers[k] = v
		}
	}
	if old, ok := cf.Servers[server.Name]; ok {
		entry.Tools = append([]string(nil), old.Tools...)
		entry.ExcludeTools = append([]string(nil), old.ExcludeTools...)
	}
	if len(server.Tools) > 0 {
		entry.Tools = append([]string(nil), server.Tools...)
	}
	if len(server.ExcludeTools) > 0 {
		entry.ExcludeTools = append([]string(nil), server.ExcludeTools...)
	}
	cf.Servers[server.Name] = entry
	if err := s.saveCanonicalUndo(cf, "Adopt "+server.Name+" from "+server.Tool+" into canonical.json"); err != nil {
		return err
	}
	s.bumpRev()
	return nil
}

func validEnvVarName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		if r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
			continue
		}
		if i > 0 && r >= '0' && r <= '9' {
			continue
		}
		return false
	}
	return true
}

// ReplaceCanonicalSecret replaces a literal env/header credential in one
// canonical server with an ${ENV_VAR} reference. canonical.json is backed
// up and the change is undoable; client configs are only updated on the
// next canonical sync.
func (s *Scanner) ReplaceCanonicalSecret(serverName, source, key, envVar string) error {
	envVar = strings.TrimSpace(envVar)
	if !validEnvVarName(envVar) {
		return fmt.Errorf("env var name %q is invalid (use letters, digits, underscore)", envVar)
	}
	cf, err := s.loadCanonical()
	if err != nil {
		return err
	}
	srv, ok := cf.Servers[serverName]
	if !ok {
		return fmt.Errorf("server %q is not in canonical.json; adopt or edit it first", serverName)
	}
	path := s.canonicalFilePath()
	desc := fmt.Sprintf("Replace literal %s in canonical %s with ${%s}", key, serverName, envVar)
	changed := false
	switch source {
	case "env":
		if old, ok := srv.Env[key]; ok {
			if strings.Contains(old, "${") {
				return fmt.Errorf("%s %s is already an environment reference", source, key)
			}
			if srv.Env == nil {
				srv.Env = map[string]string{}
			}
			srv.Env[key] = "${" + envVar + "}"
			changed = true
		}
	case "headers":
		if old, ok := srv.Headers[key]; ok {
			if strings.Contains(old, "${") {
				return fmt.Errorf("%s %s is already an environment reference", source, key)
			}
			ref := "${" + envVar + "}"
			if strings.HasPrefix(old, "Bearer ") {
				ref = "Bearer " + ref
			}
			if srv.Headers == nil {
				srv.Headers = map[string]string{}
			}
			srv.Headers[key] = ref
			changed = true
		}
	default:
		return fmt.Errorf("cannot rewrite %q secrets (only env/headers)", source)
	}
	if !changed {
		return fmt.Errorf("no literal %s %q found in canonical server %q", source, key, serverName)
	}
	var bk string
	if fileExists(path) {
		bk, _ = backupFile(s.home, path)
	}
	cf.Servers[serverName] = srv
	if err := s.saveCanonical(cf); err != nil {
		return err
	}
	s.recordOp(undoOp{kind: opConfigWrite, desc: desc, path: path, backup: bk})
	s.bumpRev()
	return nil
}

func SaveCanonical(home string, cf *CanonicalFile) error {
	return saveCanonicalPath(canonicalPath(home), cf)
}

func saveCanonicalPath(path string, cf *CanonicalFile) error {
	if cf.SchemaVersion == 0 {
		cf.SchemaVersion = 1
	}
	dir := filepath.Dir(path)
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
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

// ExportSnapshotToCanonical seeds canonical.json from the current snapshot
// (first run helper). Does not overwrite existing file unless force=true.
func ExportSnapshotToCanonical(home string, snap Snapshot, force bool) (string, error) {
	return exportSnapshotToPath(canonicalPath(home), snap, force)
}

// ExportCanonical is the scanner-aware export: it writes the active
// canonical path, or the project canonical when project=true.
func (s *Scanner) ExportCanonical(force, project bool) (string, error) {
	path := s.canonicalFilePath()
	if project {
		if s.projectRoot == "" {
			return "", fmt.Errorf("no project root detected")
		}
		path = filepath.Join(s.projectRoot, ".toolkitbox", "canonical.json")
	}
	out, err := exportSnapshotToPath(path, s.snap, force)
	if err == nil {
		s.bumpRev()
	}
	return out, err
}

func exportSnapshotToPath(path string, snap Snapshot, force bool) (string, error) {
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
	allowKey     string // per-entry allow-list field (includeTools, Copilot tools)
	denyKey      string // per-entry deny-list field (excludeTools)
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
		spec.allowKey = "enabled_tools"
		spec.denyKey = "disabled_tools"
		spec.stateKey = "disabled"
		spec.stateEnabled = false
	case "kilo":
		spec.root = "mcp"
		spec.stateKey = "enabled"
		spec.stateEnabled = true
	case "gemini", "qwen":
		spec.urlKey = "httpUrl"
		spec.allowKey = "includeTools"
		spec.denyKey = "excludeTools"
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
		spec.allowKey = "enabled_tools"
		spec.denyKey = "disabled_tools"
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
		spec.allowKey = "tools"
		spec.stateKey = ""
	case "amp":
		spec.root = "amp.mcpServers"
		spec.stateKey = ""
	case "hermes":
		spec.root = "mcp_servers"
		spec.stateKey = ""
	case "vibe":
		spec.root = "mcp_servers"
		spec.list = true
		spec.includeName = true
		spec.stateKey = ""
	case "openclaw":
		spec.root = "mcp"
		spec.nested = "servers"
		spec.stateKey = ""
	case "antigravity", "kiro", "junie", "warp", "openhands":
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
	if spec.allowKey != "" && len(srv.Tools) > 0 {
		vals := make([]any, len(srv.Tools))
		for i, t := range srv.Tools {
			vals[i] = t
		}
		entry[spec.allowKey] = vals
	}
	if spec.denyKey != "" && len(srv.ExcludeTools) > 0 {
		vals := make([]any, len(srv.ExcludeTools))
		for i, t := range srv.ExcludeTools {
			vals[i] = t
		}
		entry[spec.denyKey] = vals
	}
	if spec.stateKey != "" {
		entry[spec.stateKey] = spec.stateEnabled
	}
	return entry
}

func sameToolSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	ca := append([]string(nil), a...)
	cb := append([]string(nil), b...)
	sort.Strings(ca)
	sort.Strings(cb)
	for i := range ca {
		if ca[i] != cb[i] {
			return false
		}
	}
	return true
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
	// Compare the base definition first (command/args/env/url/header keys);
	// tool filters are checked separately below only where the client
	// supports them, so unsupported canonical filters do not loop sync.
	gotBase, srvBase := got, srv
	gotBase.Tools, gotBase.ExcludeTools = nil, nil
	srvBase.Tools, srvBase.ExcludeTools = nil, nil
	if canonicalServerDef(gotBase) != canonicalServerDef(srvBase) {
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
	if spec.allowKey == "tools" && len(srv.Tools) == 0 {
		// Copilot's tools[] field doubles as its enable gate; preserve a
		// tool-level allowlist/empty gate when canonical has no filter.
	} else if spec.allowKey != "" && !sameToolSet(coerceStringSlice(fields[spec.allowKey]), srv.Tools) {
		return false
	}
	if spec.denyKey != "" && !sameToolSet(coerceStringSlice(fields[spec.denyKey]), srv.ExcludeTools) {
		return false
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
		"bearer_token", "bearer_token_env_var", "includeTools", "excludeTools",
		"include_tools", "exclude_tools", "allowed_tools", "enabled_tools", "disabled_tools"} {
		delete(fields, k)
	}
	if spec.allowKey != "" && spec.allowKey != "tools" {
		delete(fields, spec.allowKey)
	}
	if spec.denyKey != "" {
		delete(fields, spec.denyKey)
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

// ToolFilterSupport reports the per-entry allow/deny field names a client
// understands (empty when the client has no per-server filter in its
// MCP entry schema).
func ToolFilterSupport(toolName string) (allowField, denyField string) {
	def := config.FindToolByName(toolName)
	if def == nil {
		return "", ""
	}
	spec := canonicalSpecFor(*def, map[string]any{})
	return spec.allowKey, spec.denyKey
}

// SyncOptions controls one canonical sync run. Profile "" uses the active
// profile from canonical.json (or all servers when none is active);
// Profile "all" ignores the active profile.
type SyncOptions struct {
	Targets []string
	DryRun  bool
	Profile string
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
	return s.SyncCanonicalOptions(SyncOptions{Targets: targetTools, DryRun: dryRun})
}

// SyncCanonicalOptions is SyncCanonical with profile selection. When a
// profile is active (or explicitly requested), only its servers are
// written and other canonical servers are removed from targeted tools
// (backups + undo cover every write); custom servers absent from
// canonical.json are left alone.
func (s *Scanner) SyncCanonicalOptions(opts SyncOptions) (map[string]int, error) {
	targetTools := opts.Targets
	dryRun := opts.DryRun
	cf, err := s.loadCanonical()
	if err != nil {
		return nil, err
	}
	if len(cf.Servers) == 0 {
		return nil, fmt.Errorf("canonical is empty at %s; run: toolkitbox --export-canonical", s.canonicalFilePath())
	}
	profileName := strings.TrimSpace(opts.Profile)
	if profileName == "" {
		profileName = cf.ActiveProfile
	}
	if profileName == "" && s.defaultProfile != "" {
		// Settings default_profile only applies when canonical has no
		// active profile of its own.
		if _, ok := cf.Profiles[s.defaultProfile]; ok {
			profileName = s.defaultProfile
		}
	}
	if strings.EqualFold(profileName, "all") {
		profileName = ""
	}
	projectMode := s.CanonicalScope() == "project"
	projectMap := map[string]string{}
	if projectMode {
		projectMap = config.ResolveProjectPaths(s.projectRoot)
	}
	s.syncProfile = profileName
	wantByTool := map[string]bool{}
	for _, t := range targetTools {
		wantByTool[t] = true
	}
	auto := len(wantByTool) == 0
	if auto {
		if projectMode {
			for name := range projectMap {
				if config.FindToolByName(name) != nil {
					wantByTool[name] = true
				}
			}
		} else {
			for _, def := range config.ToolDefinitions {
				if def.IsInstalled(s.home) {
					wantByTool[def.Name] = true
				}
			}
		}
	}
	var names []string
	profileActive := profileName != ""
	excluded := map[string]bool{}
	if profileActive {
		p, ok := cf.Profiles[profileName]
		if !ok {
			return nil, fmt.Errorf("profile %q not found in %s", profileName, s.canonicalFilePath())
		}
		if len(p.Tools) > 0 {
			restricted := map[string]bool{}
			for _, t := range p.Tools {
				if wantByTool[t] {
					restricted[t] = true
				}
			}
			wantByTool = restricted
		}
		wanted := map[string]bool{}
		for _, n := range p.Servers {
			if _, ok := cf.Servers[n]; !ok {
				return nil, fmt.Errorf("profile %q references unknown server %q", profileName, n)
			}
			if !wanted[n] {
				wanted[n] = true
				names = append(names, n)
			}
		}
		sort.Strings(names)
		for n := range cf.Servers {
			if !wanted[n] {
				excluded[n] = true
			}
		}
	} else {
		names = make([]string, 0, len(cf.Servers))
		for n := range cf.Servers {
			names = append(names, n)
		}
		sort.Strings(names)
	}

	result := map[string]int{}
	skipped := map[string]string{}
	changes := []SyncChange{}
	notes := []string{}
	plans := []syncWritePlan{}
	wroteAny := false
	defer func() {
		s.syncSkipped = skipped
		s.syncChanges = changes
		s.syncNotes = notes
	}()
	for _, def := range config.ToolDefinitions {
		if !wantByTool[def.Name] {
			continue
		}
		path := def.GetMCPServersPath(s.home)
		if projectMode {
			if p, ok := projectMap[def.Name]; ok {
				path = p
			} else if rels := config.ProjectRelPaths[def.Name]; len(rels) > 0 {
				path = filepath.Join(s.projectRoot, filepath.FromSlash(rels[0]))
			} else {
				result[def.Name] = 0
				skipped[def.Name] = "no project config path"
				continue
			}
		}
		raw, rerr := os.ReadFile(path)
		existed := rerr == nil
		if rerr != nil {
			if !os.IsNotExist(rerr) {
				result[def.Name] = 0
				skipped[def.Name] = "cannot read config"
				continue
			}
			if auto && !projectMode && !def.IsInstalled(s.home) {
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
		hasAllow, hasDeny := false, false
		for _, n := range names {
			srv := cf.Servers[n]
			if len(srv.Tools) > 0 {
				hasAllow = true
			}
			if len(srv.ExcludeTools) > 0 {
				hasDeny = true
			}
		}
		if (hasAllow && spec.allowKey == "") || (hasDeny && (spec.denyKey == "" || spec.allowKey == "tools")) {
			notes = append(notes, def.Name+": filters not supported in this client's entry (kept in canonical only)")
		}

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
					changes = append(changes, SyncChange{Tool: def.Name, Name: name, Action: "add"})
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
					changes = append(changes, SyncChange{Tool: def.Name, Name: name, Action: "update"})
					if !dryRun {
						mergeCanonicalEntry(fields, name, srv, spec)
						mutated = true
					}
				}
			}
			if profileActive {
				kept := make([]any, 0, len(list))
				for _, item := range list {
					name := ""
					if fields, ok := asObject(item); ok {
						name, _ = fields["name"].(string)
					}
					if excluded[name] {
						changed++
						changes = append(changes, SyncChange{Tool: def.Name, Name: name, Action: "remove"})
						if !dryRun {
							mutated = true
						}
						continue
					}
					kept = append(kept, item)
				}
				list = kept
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
					changes = append(changes, SyncChange{Tool: def.Name, Name: name, Action: "add"})
					if !dryRun {
						container[name] = canonicalEntry(srv, spec)
						mutated = true
					}
					continue
				}
				if !entryMatchesSpec(fields, name, srv, def, spec) {
					changed++
					changes = append(changes, SyncChange{Tool: def.Name, Name: name, Action: "update"})
					if !dryRun {
						mergeCanonicalEntry(fields, name, srv, spec)
						mutated = true
					}
				}
			}
			if profileActive {
				for ex := range excluded {
					if _, exists := container[ex]; !exists {
						continue
					}
					changed++
					changes = append(changes, SyncChange{Tool: def.Name, Name: ex, Action: "remove"})
					if !dryRun {
						delete(container, ex)
						mutated = true
					}
				}
				if !dryRun && def.StateList != nil {
					for ex := range excluded {
						_ = applyStateList(data, def.StateList, ex, true)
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
			result[def.Name] = 0
			skipped[def.Name] = "cannot encode config"
			continue
		}
		desc := fmt.Sprintf("Sync canonical %d servers → %s", changed, def.DisplayName)
		if profileActive {
			desc = fmt.Sprintf("Sync profile %s (%d changes) → %s", profileName, changed, def.DisplayName)
		}
		plans = append(plans, syncWritePlan{
			def: def, path: path, out: out, existed: existed, changed: changed, desc: desc,
		})
	}

	// Second phase: all targets were validated above; only now touch files.
	// Every successful write joins one undo batch so u reverses the whole sync.
	if !dryRun && len(plans) > 0 {
		var ops []undoOp
		for _, pl := range plans {
			var bk string
			var err error
			if pl.existed {
				bk, err = backupFile(s.home, pl.path)
				if err != nil {
					result[pl.def.Name] = 0
					skipped[pl.def.Name] = "backup failed"
					continue
				}
			} else if err := os.MkdirAll(filepath.Dir(pl.path), 0o755); err != nil {
				result[pl.def.Name] = 0
				skipped[pl.def.Name] = "mkdir failed"
				continue
			}
			mode := os.FileMode(0o600)
			if pl.existed {
				mode = currentMode(pl.path)
			}
			if err := atomicWrite(pl.path, pl.out, mode); err != nil {
				_ = bk
				result[pl.def.Name] = 0
				skipped[pl.def.Name] = "write failed"
				continue
			}
			wroteAny = true
			ops = append(ops, undoOp{kind: opConfigWrite, desc: pl.desc, path: pl.path, backup: bk})
		}
		if len(ops) > 0 {
			suffix := "s"
			if len(ops) == 1 {
				suffix = ""
			}
			desc := fmt.Sprintf("Sync canonical to %d tool%s", len(ops), suffix)
			if profileActive {
				desc = fmt.Sprintf("Sync profile %s to %d tool%s", profileName, len(ops), suffix)
			}
			s.recordOp(undoOp{kind: opSyncBatch, desc: desc, batch: ops})
		}
	}
	if wroteAny {
		s.bumpRev()
	}
	return result, nil
}

type syncWritePlan struct {
	def     config.ToolDefinition
	path    string
	out     []byte
	existed bool
	changed int
	desc    string
}
