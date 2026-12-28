package scanner

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/settings"
	"github.com/ar4eve/toolkitbox/internal/system"
	toml "github.com/pelletier/go-toml/v2"
	"github.com/samber/lo"
)

type ScanError struct {
	Tool string `json:"tool"`
	Path string `json:"path"`
	Err  error  `json:"-"`
}

func (e ScanError) MarshalJSON() ([]byte, error) {
	msg := ""
	if e.Err != nil {
		msg = e.Err.Error()
	}
	return json.Marshal(struct {
		Tool  string `json:"tool"`
		Path  string `json:"path"`
		Error string `json:"error"`
	}{e.Tool, e.Path, msg})
}

type Snapshot struct {
	Tools      []config.Tool      `json:"tools"`
	MCPServers []config.MCPServer `json:"mcpServers"`
	Skills     []config.Skill     `json:"skills"`
	Agents     []config.Agent     `json:"agents"`
	Plugins    []PluginInfo       `json:"plugins,omitempty"`
	Errors     []ScanError        `json:"errors"`
}

type opKind int

const (
	opConfigWrite opKind = iota
	opSkillRename
	opSyncBatch
	opSkillSnapshot
)

type undoOp struct {
	kind       opKind
	desc       string
	path       string
	backup     string // state restored on undo (pre-write snapshot; "" = file was created)
	redoBackup string // state restored on redo (post-write snapshot captured at undo time)
	prevArg    string
	curArg     string
	batch      []undoOp // opSyncBatch: one entry per changed config file
	snapDir    string   // opSkillSnapshot: pre-operation skill tree snapshot
	snapRoots  []string // opSkillSnapshot: roots covered by the snapshot
}

type healthState struct {
	status       string
	msg          string
	tools        int
	toolNames    []string
	schemaBytes  int
	fingerprints map[string]string
	latencyMS    int64
	protocol     string
	capabilities map[string]any
	extensions   []string
	instructions string
	remoteSkills []RemoteSkill
	checked      time.Time
}

// HistoryEntry is one row of the action log (apply, undo, redo).
type HistoryEntry struct {
	Action string    `json:"action"`
	Desc   string    `json:"desc"`
	Time   time.Time `json:"time"`
}

type parseCacheEntry struct {
	format      config.Format
	digest      [32]byte
	data        map[string]any
	hadComments bool
	err         error
}

type Scanner struct {
	home           string
	sys            system.System
	parseCache     map[string]parseCacheEntry
	parseHits      int
	parseMisses    int
	heldBackups    map[string]bool
	projectRoot    string
	defaultProfile string
	rev            int
	snap           Snapshot
	history        []undoOp
	redo           []undoOp
	actionLog      []HistoryEntry
	health         map[string]healthState
	syncSkipped    map[string]string
	syncChanges    []SyncChange
	syncNotes      []string
	syncProfile    string
	skillChanges   []SkillLinkChange
}

func New() *Scanner {
	sc := NewWithHome(config.UserHome())
	sc.projectRoot = config.FindProjectRoot("")
	return sc
}

// NewWithHome binds the scanner to a home directory. Project canonical
// detection stays off until SetProjectRoot is called (tests and explicit
// project workflows); New() detects a repo root automatically.
func NewWithHome(home string) *Scanner {
	return NewWithSystem(home, system.Real())
}

// NewWithSystem builds a Scanner with injected host services. Nil fields fall
// back to the real implementation so partial test fakes stay easy to write.
func NewWithSystem(home string, sys system.System) *Scanner {
	real := system.Real()
	if sys.FS == nil {
		sys.FS = real.FS
	}
	if sys.Clock == nil {
		sys.Clock = real.Clock
	}
	if sys.HTTP == nil {
		sys.HTTP = real.HTTP
	}
	if sys.Commands == nil {
		sys.Commands = real.Commands
	}
	if sys.Env == nil {
		sys.Env = real.Env
	}
	if sys.Home == nil {
		sys.Home = real.Home
	}
	sc := &Scanner{home: home, sys: sys, parseCache: map[string]parseCacheEntry{}, health: map[string]healthState{}}
	if st, err := settings.Load(home); err == nil {
		st = settings.Normalize(st)
		sc.defaultProfile = st.DefaultProfile
	}
	return sc
}

func (s *Scanner) clockNow() time.Time {
	if s.sys.Clock != nil {
		return s.sys.Clock.Now()
	}
	return time.Now()
}

// ScanCacheStats reports incremental parse-cache hits and misses for the
// current Scanner lifetime.
func (s *Scanner) ScanCacheStats() (hits, misses int) {
	return s.parseHits, s.parseMisses
}

func (s *Scanner) decodeConfigCached(path string, format config.Format, raw []byte) (map[string]any, bool, error) {
	digest := sha256.Sum256(raw)
	if e, ok := s.parseCache[path]; ok && e.format == format && e.digest == digest {
		s.parseHits++
		return e.data, e.hadComments, e.err
	}
	s.parseMisses++
	data, hadComments, err := decodeConfig(raw, format)
	if s.parseCache == nil {
		s.parseCache = map[string]parseCacheEntry{}
	}
	if len(s.parseCache) >= 512 {
		s.parseCache = map[string]parseCacheEntry{}
	}
	s.parseCache[path] = parseCacheEntry{format: format, digest: digest, data: data, hadComments: hadComments, err: err}
	return data, hadComments, err
}

func (s *Scanner) forgetCachedConfig(path string) {
	delete(s.parseCache, path)
}

// SetProjectRoot switches canonical paths to <root>/.toolkitbox/canonical.json
// when that file exists; sync then targets project-scope configs.
func (s *Scanner) SetProjectRoot(root string) {
	s.projectRoot = root
}

// ProjectRoot returns the detected repo root ("" outside git repos).
func (s *Scanner) ProjectRoot() string { return s.projectRoot }

// ActiveProfileName returns the active canonical profile, or "".
func (s *Scanner) ActiveProfileName() string {
	cf, err := s.loadCanonical()
	if err != nil {
		return ""
	}
	return cf.ActiveProfile
}

// Revision increments whenever scanner state changes; TUI caches key off it.
func (s *Scanner) Revision() int {
	return s.rev
}

func (s *Scanner) bumpRev() {
	s.rev++
}

func (s *Scanner) Home() string {
	return s.home
}

func (s *Scanner) Snapshot() Snapshot {
	return s.snap
}

func (s *Scanner) Tools() []config.Tool {
	return s.snap.Tools
}

func (s *Scanner) MCPServers() []config.MCPServer {
	return s.snap.MCPServers
}

// EnabledMCPServers counts enabled servers across all tools.
func (s *Scanner) EnabledMCPServers() int {
	return lo.CountBy(s.snap.MCPServers, func(m config.MCPServer) bool { return m.Enabled })
}

func (s *Scanner) Skills() []config.Skill {
	return s.snap.Skills
}

func (s *Scanner) Agents() []config.Agent {
	return s.snap.Agents
}

func (s *Scanner) Errors() []ScanError {
	return s.snap.Errors
}

func (s *Scanner) HistoryTopDesc() (string, bool) {
	if len(s.history) == 0 {
		return "", false
	}
	return s.history[len(s.history)-1].desc, true
}

// HistoryLen is the undo depth (number of restorable changes).
func (s *Scanner) HistoryLen() int {
	return len(s.history)
}

// RedoTopDesc describes the next redoable change, if any.
func (s *Scanner) RedoTopDesc() (string, bool) {
	if len(s.redo) == 0 {
		return "", false
	}
	return s.redo[len(s.redo)-1].desc, true
}

// RedoLen is the redo depth.
func (s *Scanner) RedoLen() int {
	return len(s.redo)
}

// ActionLog returns a copy of the apply/undo/redo log, oldest first.
func (s *Scanner) ActionLog() []HistoryEntry {
	out := make([]HistoryEntry, len(s.actionLog))
	copy(out, s.actionLog)
	return out
}

// LastSyncProfile reports the profile used by the last sync ("" = all).
func (s *Scanner) LastSyncProfile() string {
	return s.syncProfile
}

// LastSyncChanges lists per-server add/update/remove from the most recent
// sync (dry-run or apply).
func (s *Scanner) LastSyncChanges() []SyncChange {
	return append([]SyncChange(nil), s.syncChanges...)
}

// LastSyncNotes lists capability warnings from the most recent sync.
func (s *Scanner) LastSyncNotes() []string {
	return append([]string(nil), s.syncNotes...)
}

// recordOp appends a new user action, clears the redo stack (standard
// undo/redo branching), and records the action log entry.
func (s *Scanner) recordOp(op undoOp) {
	s.history = append(s.history, op)
	s.redo = nil
	s.refreshBackupHolds()
	s.actionLog = append(s.actionLog, HistoryEntry{Action: "apply", Desc: op.desc, Time: s.clockNow()})
	s.appendPersistentHistory(op)
}

func (s *Scanner) appendLog(action, desc string) {
	s.actionLog = append(s.actionLog, HistoryEntry{Action: action, Desc: desc, Time: s.clockNow()})
	if len(s.actionLog) > 500 {
		s.actionLog = s.actionLog[len(s.actionLog)-500:]
	}
}

// LastSyncSkipped reports tools the most recent SyncCanonical run skipped
// and why (comments, undecodable config, layout mismatch).
func (s *Scanner) LastSyncSkipped() map[string]string {
	out := make(map[string]string, len(s.syncSkipped))
	for k, v := range s.syncSkipped {
		out[k] = v
	}
	return out
}

func (s *Scanner) ScanAll() error {
	// By design ScanAll never fails on per-file problems: they are
	// collected into snap.Errors (surfaced in the Errors tab and on
	// stderr in --json mode) while healthy tools still scan. A non-nil
	// return is reserved for catastrophic failures (currently none).
	snap := Snapshot{Tools: []config.Tool{}, MCPServers: []config.MCPServer{}, Skills: []config.Skill{}, Agents: []config.Agent{}, Plugins: ScanClaudePlugins(s.home), Errors: []ScanError{}}
	// Shared skill dirs (e.g. ~/.agents/skills) are read by many tools;
	// the global skill list dedupes by path so one file appears once.
	seenSkillPaths := map[string]int{}
	seenAgentPaths := map[string]bool{}

	for _, def := range config.ToolDefinitions {
		tool := config.Tool{
			Name:        def.Name,
			DisplayName: def.DisplayName,
			ConfigPath:  def.ResolveConfigPath(s.home),
			Installed:   def.IsInstalled(s.home),
			Scope:       "global",
		}

		tool.MCPServers = s.scanToolMCPs(def, &snap)
		// tag global scope + source path
		for i := range tool.MCPServers {
			if tool.MCPServers[i].SourcePath == "" {
				tool.MCPServers[i].SourcePath = def.GetMCPServersPath(s.home)
			}
			if tool.MCPServers[i].Scope == "" {
				tool.MCPServers[i].Scope = "global"
			}
		}
		tool.Skills = s.scanToolSkills(def)
		tool.Agents = s.scanToolAgents(def)

		tool.EnabledMCPCount = lo.CountBy(tool.MCPServers, func(m config.MCPServer) bool { return m.Enabled })
		tool.EnabledSkillCount = lo.CountBy(tool.Skills, func(sk config.Skill) bool { return sk.Enabled })
		tool.EnabledAgentCount = lo.CountBy(tool.Agents, func(a config.Agent) bool { return a.Enabled })

		snap.Tools = append(snap.Tools, tool)
		snap.MCPServers = append(snap.MCPServers, tool.MCPServers...)
		for _, sk := range tool.Skills {
			insertSkill(&snap, seenSkillPaths, sk)
		}
		for _, ag := range tool.Agents {
			if seenAgentPaths[ag.Path] {
				continue
			}
			seenAgentPaths[ag.Path] = true
			snap.Agents = append(snap.Agents, ag)
		}
	}
	// Project-scope configs: walk from cwd or git root, merge into same
	// tools (Scope=project) plus into global MCP list. Visible as extra
	// servers whose right-detail shows "· project" and toggle edits the
	// project file (SourcePath) transactionally per file.
	projectRoot := s.projectRoot
	if projectRoot == "" {
		projectRoot = config.FindProjectRoot("")
	}
	if projectRoot != "" {
		if projectMap := config.ResolveProjectPaths(projectRoot); len(projectMap) > 0 {
			for _, def := range config.ToolDefinitions {
				pPath, ok := projectMap[def.Name]
				if !ok {
					continue
				}
				projServers := s.scanToolMCPsAtPath(def, pPath, &snap)
				if len(projServers) == 0 {
					continue
				}
				for i := range projServers {
					projServers[i].Scope = "project"
					projServers[i].SourcePath = pPath
				}
				snap.MCPServers = append(snap.MCPServers, projServers...)
				// attach to the existing tool entry (so Tools tab stays single-row per tool)
				for ti := range snap.Tools {
					if snap.Tools[ti].Name == def.Name {
						snap.Tools[ti].MCPServers = append(snap.Tools[ti].MCPServers, projServers...)
						snap.Tools[ti].EnabledMCPCount = lo.CountBy(snap.Tools[ti].MCPServers, func(m config.MCPServer) bool { return m.Enabled })
						break
					}
				}
			}
		}
		// Project-scope skills and agents: repo-relative dirs resolved
		// under the project root, attributed to their tool.
		for _, def := range config.ToolDefinitions {
			if len(def.ProjectSkillsDirs) == 0 && len(def.ProjectAgentDirs) == 0 {
				continue
			}
			projSkills := scanProjectSkills(def, projectRoot)
			projAgents := scanProjectAgents(def, projectRoot)
			if len(projSkills) == 0 && len(projAgents) == 0 {
				continue
			}
			for _, sk := range projSkills {
				insertSkill(&snap, seenSkillPaths, sk)
			}
			for _, ag := range projAgents {
				if seenAgentPaths[ag.Path] {
					continue
				}
				seenAgentPaths[ag.Path] = true
				snap.Agents = append(snap.Agents, ag)
			}
			for ti := range snap.Tools {
				if snap.Tools[ti].Name == def.Name {
					snap.Tools[ti].Skills = append(snap.Tools[ti].Skills, projSkills...)
					snap.Tools[ti].Agents = append(snap.Tools[ti].Agents, projAgents...)
					snap.Tools[ti].EnabledSkillCount = lo.CountBy(snap.Tools[ti].Skills, func(sk config.Skill) bool { return sk.Enabled })
					snap.Tools[ti].EnabledAgentCount = lo.CountBy(snap.Tools[ti].Agents, func(a config.Agent) bool { return a.Enabled })
					break
				}
			}
		}
	}

	sort.SliceStable(snap.Tools, func(i, j int) bool {
		if snap.Tools[i].Installed != snap.Tools[j].Installed {
			return snap.Tools[i].Installed
		}
		return snap.Tools[i].DisplayName < snap.Tools[j].DisplayName
	})

	sort.SliceStable(snap.MCPServers, func(i, j int) bool {
		if snap.MCPServers[i].Tool != snap.MCPServers[j].Tool {
			return snap.MCPServers[i].Tool < snap.MCPServers[j].Tool
		}
		return snap.MCPServers[i].Name < snap.MCPServers[j].Name
	})
	for i := range snap.Tools {
		tool := &snap.Tools[i]
		sort.SliceStable(tool.MCPServers, func(a, b int) bool {
			return tool.MCPServers[a].Name < tool.MCPServers[b].Name
		})
		sort.SliceStable(tool.Skills, func(a, b int) bool {
			return tool.Skills[a].Name < tool.Skills[b].Name
		})
		sort.SliceStable(tool.Agents, func(a, b int) bool {
			return tool.Agents[a].Name < tool.Agents[b].Name
		})
	}
	sort.SliceStable(snap.Skills, func(i, j int) bool {
		if snap.Skills[i].Tool != snap.Skills[j].Tool {
			return snap.Skills[i].Tool < snap.Skills[j].Tool
		}
		return snap.Skills[i].Name < snap.Skills[j].Name
	})
	sort.SliceStable(snap.Agents, func(i, j int) bool {
		if snap.Agents[i].Tool != snap.Agents[j].Tool {
			return snap.Agents[i].Tool < snap.Agents[j].Tool
		}
		return snap.Agents[i].Name < snap.Agents[j].Name
	})

	computeDrift(&snap)
	// Health results are live state remembered by the Scanner so a rescan
	// (r, editor exit, canonical sync) does not wipe the health column.
	if len(s.health) > 0 {
		for i := range snap.MCPServers {
			if h, ok := s.health[snap.MCPServers[i].Key()]; ok {
				snap.MCPServers[i].Health = h.status
				snap.MCPServers[i].HealthMsg = h.msg
			}
		}
		for ti := range snap.Tools {
			for mi := range snap.Tools[ti].MCPServers {
				m := &snap.Tools[ti].MCPServers[mi]
				if h, ok := s.health[m.Key()]; ok {
					m.Health = h.status
					m.HealthMsg = h.msg
				}
			}
		}
	}
	s.snap = snap
	s.bumpRev()
	return nil
}

func (s *Scanner) scanToolMCPs(def config.ToolDefinition, snap *Snapshot) []config.MCPServer {
	path := def.GetMCPServersPath(s.home)
	return s.scanToolMCPsAtPath(def, path, snap)
}

func (s *Scanner) scanToolMCPsAtPath(def config.ToolDefinition, path string, snap *Snapshot) []config.MCPServer {
	raw, err := s.sys.FS.ReadFile(path)
	if err != nil {
		s.forgetCachedConfig(path)
		if !errors.Is(err, os.ErrNotExist) {
			snap.Errors = append(snap.Errors, ScanError{Tool: def.Name, Path: path, Err: err})
		}
		return nil
	}
	data, _, err := s.decodeConfigCached(path, def.Format, raw)
	if err != nil {
		snap.Errors = append(snap.Errors, ScanError{Tool: def.Name, Path: path, Err: err})
		return nil
	}
	if def.Name == "claude" {
		return s.scanClaudeMCPs(def, path, data)
	}
	root := findRootKey(data)
	if root == "" {
		return nil
	}
	servers := parseServerEntries(data[root], def.Name, def.DisabledKey)
	if root == "mcp" {
		// OpenCode V2 nests servers under mcp.servers.<name> while V1
		// keeps them directly under mcp.<name>; accept both shapes.
		if obj, ok := asObject(data[root]); ok {
			if nested, ok := asObject(obj["servers"]); ok {
				seen := map[string]bool{}
				for _, srv := range servers {
					seen[srv.Name] = true
				}
				for _, srv := range parseServerEntries(nested, def.Name, def.DisabledKey) {
					if !seen[srv.Name] {
						servers = append(servers, srv)
					}
				}
			}
		}
	}
	if def.StateList != nil {
		disabled := stateListNames(data, def.StateList)
		if len(disabled) > 0 {
			for i := range servers {
				if disabled[servers[i].Name] {
					servers[i].Enabled = false
				}
			}
		}
	}
	for i := range servers {
		servers[i].SourcePath = path
	}
	return servers
}

// scanClaudeMCPs handles Claude Code's three scopes:
//   - user scope: top-level mcpServers in ~/.claude.json
//   - local scope (the default): projects["<cwd>"].mcpServers in ~/.claude.json
//   - project scope: .mcp.json in the repo, disabled via
//     disabledMcpjsonServers in .claude/settings*.json
//
// Claude records the per-project toggle choice in
// projects["<cwd>"].disabledMcpServers, so that list applies to both user
// and local servers for the current project. Top-level disabledMcpServers
// is still honored for older configs.
func (s *Scanner) scanClaudeMCPs(def config.ToolDefinition, path string, data map[string]any) []config.MCPServer {
	if filepath.Base(path) != ".claude.json" {
		// Project .mcp.json (or legacy settings-like JSON with servers).
		root := findRootKey(data)
		if root == "" {
			return nil
		}
		servers := parseServerEntries(data[root], def.Name, def.DisabledKey)
		disabled := claudeProjectDisabled(filepath.Dir(path), s.home)
		for i := range servers {
			servers[i].SourcePath = path
			servers[i].Scope = "project"
			if disabled[servers[i].Name] {
				servers[i].Enabled = false
			}
		}
		return servers
	}

	var servers []config.MCPServer
	if section, ok := asObject(data["mcpServers"]); ok {
		for _, srv := range parseServerEntries(section, def.Name, def.DisabledKey) {
			srv.SourcePath = path
			srv.Scope = "global"
			servers = append(servers, srv)
		}
	}
	disabled := map[string]bool{}
	for _, n := range jsonStringList(data["disabledMcpServers"]) {
		disabled[n] = true
	}
	if cwd, err := os.Getwd(); err == nil {
		if projects, ok := asObject(data["projects"]); ok {
			if local, ok := asObject(projects[cwd]); ok {
				for _, n := range jsonStringList(local["disabledMcpServers"]) {
					disabled[n] = true
				}
				if section, ok := asObject(local["mcpServers"]); ok {
					for _, srv := range parseServerEntries(section, def.Name, def.DisabledKey) {
						srv.SourcePath = path
						srv.Scope = "local"
						servers = append(servers, srv)
					}
				}
			}
		}
	}
	for i := range servers {
		if disabled[servers[i].Name] {
			servers[i].Enabled = false
		}
	}
	return servers
}

func jsonStringList(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// claudeProjectDisabled collects disabledMcpjsonServers names from the
// project settings files and the user settings file.
func claudeProjectDisabled(projectRoot, home string) map[string]bool {
	disabled := map[string]bool{}
	paths := []string{
		filepath.Join(projectRoot, ".claude", "settings.local.json"),
		filepath.Join(projectRoot, ".claude", "settings.json"),
		filepath.Join(home, ".claude", "settings.json"),
	}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		data, _, err := decodeConfig(raw, config.FormatJSON)
		if err != nil {
			continue
		}
		for _, n := range jsonStringList(data["disabledMcpjsonServers"]) {
			disabled[n] = true
		}
	}
	return disabled
}

// stateListNames resolves the disabled-name list for list-based tools
// (Claude's disabledMcpServers, Gemini/Qwen's mcp.excluded).
func stateListNames(data map[string]any, sl *config.StateList) map[string]bool {
	parent := data
	if sl.ParentKey != "" {
		p, ok := asObject(data[sl.ParentKey])
		if !ok {
			return nil
		}
		parent = p
	}
	raw, ok := parent[sl.ListKey].([]any)
	if !ok {
		return nil
	}
	names := make(map[string]bool, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok {
			names[s] = true
		}
	}
	return names
}

func (s *Scanner) scanToolSkills(def config.ToolDefinition) []config.Skill {
	var skills []config.Skill
	seenDirs := map[string]bool{}
	for _, dir := range def.GetSkillsPaths(s.home) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if seenDirs[entry.Name()] {
				continue
			}
			isDir := entry.IsDir()
			if !isDir && entry.Type()&os.ModeSymlink != 0 {
				if info, serr := os.Stat(filepath.Join(dir, entry.Name())); serr == nil {
					isDir = info.IsDir()
				}
			}
			if !isDir {
				continue
			}
			dirPath := filepath.Join(dir, entry.Name())
			onPath := filepath.Join(dirPath, skillFileOn)
			offPath := filepath.Join(dirPath, skillFileOff)

			var skillPath string
			enabled := true
			switch {
			case fileExists(onPath):
				skillPath = onPath
			case fileExists(offPath):
				skillPath = offPath
				enabled = false
			default:
				continue
			}
			seenDirs[entry.Name()] = true

			var description string
			if content, rerr := os.ReadFile(skillPath); rerr == nil {
				description = extractSkillDescription(content)
			}
			skills = append(skills, config.Skill{
				Name:        entry.Name(),
				Path:        skillPath,
				Tool:        def.Name,
				Enabled:     enabled,
				Description: description,
			})
		}
	}
	sort.Slice(skills, func(i, j int) bool { return skills[i].Name < skills[j].Name })
	s.applySkillConfigState(def, skills)
	return skills
}

// nativeSkillOwner maps well-known skill dirs to their owning tool.
// Compat readers (e.g. Cursor reading ~/.codex/skills) must not steal
// attribution from the native owner in the global list.
func nativeSkillOwner(path string) string {
	for _, o := range []struct{ sub, tool string }{
		{"/.codex/skills", "codex"},
		{"/.claude/skills", "claude"},
		{"/.cursor/skills", "cursor"},
		{"/opencode/skills", "opencode"},
		{"/.gemini/skills", "gemini"},
		{"/.cline/skills", "cline"},
		{"/windsurf/skills", "windsurf"},
		{"/.config/goose/skills", "goose"},
		{"/.trae/skills", "trae"},
		{"/.config/crush/skills", "crush"},
		{"/.config/agents/skills", "crush"},
		{"/.kilo/skills", "kilo"},
		{"/.roo/skills", "roo"},
		{"/.copilot/skills", "copilot"},
	} {
		if strings.Contains(path, o.sub) {
			return o.tool
		}
	}
	return ""
}

// insertSkill adds a skill to the global list, deduplicating by path.
// On conflict the native owner's entry wins over compat readers'.
func insertSkill(snap *Snapshot, byPath map[string]int, sk config.Skill) {
	if i, ok := byPath[sk.Path]; ok {
		if nativeSkillOwner(sk.Path) == sk.Tool && snap.Skills[i].Tool != sk.Tool {
			snap.Skills[i] = sk
		}
		return
	}
	byPath[sk.Path] = len(snap.Skills)
	snap.Skills = append(snap.Skills, sk)
}

// scanToolAgents finds custom agent/subagent definition files for a tool:
// flat markdown files (*.md, *.agent.md) under the tool's agent dirs.
// Presence = active; *.md.disabled = toolkitbox-disabled (reversible).
func (s *Scanner) scanToolAgents(def config.ToolDefinition) []config.Agent {
	var agents []config.Agent
	seen := map[string]bool{}
	for _, dir := range def.GetAgentDirs(s.home) {
		for _, ag := range scanAgentDir(dir, def.Name) {
			if seen[ag.Path] {
				continue
			}
			seen[ag.Path] = true
			agents = append(agents, ag)
		}
	}
	sort.Slice(agents, func(i, j int) bool { return agents[i].Name < agents[j].Name })
	return agents
}

// scanProjectAgents scans repo-relative agent dirs under projectRoot.
func scanProjectAgents(def config.ToolDefinition, projectRoot string) []config.Agent {
	var agents []config.Agent
	seen := map[string]bool{}
	for _, rel := range def.ProjectAgentDirs {
		dir := filepath.Join(projectRoot, rel)
		for _, ag := range scanAgentDir(dir, def.Name) {
			if seen[ag.Path] {
				continue
			}
			seen[ag.Path] = true
			agents = append(agents, ag)
		}
	}
	sort.Slice(agents, func(i, j int) bool { return agents[i].Name < agents[j].Name })
	return agents
}

// scanProjectSkills scans repo-relative skill dirs under projectRoot.
func scanProjectSkills(def config.ToolDefinition, projectRoot string) []config.Skill {
	// Reuse the global shape by temporarily pointing at project dirs.
	var skills []config.Skill
	seenDirs := map[string]bool{}
	for _, rel := range def.ProjectSkillsDirs {
		dir := filepath.Join(projectRoot, rel)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if seenDirs[entry.Name()] {
				continue
			}
			isDir := entry.IsDir()
			if !isDir && entry.Type()&os.ModeSymlink != 0 {
				if info, serr := os.Stat(filepath.Join(dir, entry.Name())); serr == nil {
					isDir = info.IsDir()
				}
			}
			if !isDir {
				continue
			}
			dirPath := filepath.Join(dir, entry.Name())
			onPath := filepath.Join(dirPath, skillFileOn)
			offPath := filepath.Join(dirPath, skillFileOff)
			var skillPath string
			enabled := true
			switch {
			case fileExists(onPath):
				skillPath = onPath
			case fileExists(offPath):
				skillPath = offPath
				enabled = false
			default:
				continue
			}
			seenDirs[entry.Name()] = true
			var description string
			if content, rerr := os.ReadFile(skillPath); rerr == nil {
				description = extractSkillDescription(content)
			}
			skills = append(skills, config.Skill{
				Name:        entry.Name(),
				Path:        skillPath,
				Tool:        def.Name,
				Enabled:     enabled,
				Description: description,
			})
		}
	}
	sort.Slice(skills, func(i, j int) bool { return skills[i].Name < skills[j].Name })
	return skills
}

// scanAgentDir reads one agent directory. Agent dirs are flat by
// convention; WalkDir also covers Claude-style subfolders.
func scanAgentDir(dir, toolName string) []config.Agent {
	var agents []config.Agent
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		base := filepath.Base(path)
		stem, enabled := agentStem(base)
		if stem == "" {
			return nil
		}
		name := stem
		description := ""
		body, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil
		}
		if fn := extractFrontmatterField(body, "name"); fn != "" {
			name = fn
		}
		description = extractSkillDescription(body)
		if extractFrontmatterField(body, "disabled") == "true" {
			enabled = false
		}
		agents = append(agents, config.Agent{
			Name:        name,
			Path:        path,
			Tool:        toolName,
			Enabled:     enabled,
			Description: description,
		})
		return nil
	})
	return agents
}

// agentStem maps an agent filename to (agent name, enabled).
// foo.md / foo.agent.md -> (foo, true); foo.md.disabled -> (foo, false).
func agentStem(base string) (string, bool) {
	enabled := true
	if strings.HasSuffix(base, ".disabled") {
		enabled = false
		base = strings.TrimSuffix(base, ".disabled")
	}
	switch {
	case strings.HasSuffix(base, ".agent.md"):
		return strings.TrimSuffix(base, ".agent.md"), enabled
	case strings.HasSuffix(base, ".md"):
		stem := strings.TrimSuffix(base, ".md")
		if stem == "" || strings.HasPrefix(stem, ".") {
			return "", false
		}
		return stem, enabled
	default:
		return "", false
	}
}

func canonicalServerDef(m config.MCPServer) string {
	envKeys := lo.Keys(m.Env)
	sort.Strings(envKeys)
	envParts := make([]string, 0, len(envKeys))
	for _, k := range envKeys {
		envParts = append(envParts, k+"="+m.Env[k])
	}
	// Header VALUES are secrets: compare key presence only so a rotated
	// token doesn't read as definition drift (still counts if keys differ).
	headerKeys := lo.Keys(m.Headers)
	sort.Strings(headerKeys)
	tools := append([]string(nil), m.Tools...)
	sort.Strings(tools)
	excludeTools := append([]string(nil), m.ExcludeTools...)
	sort.Strings(excludeTools)
	payload := struct {
		Command      string   `json:"command,omitempty"`
		Args         []string `json:"args,omitempty"`
		Env          []string `json:"env,omitempty"`
		URL          string   `json:"url,omitempty"`
		Headers      []string `json:"headers,omitempty"`
		Tools        []string `json:"tools,omitempty"`
		ExcludeTools []string `json:"exclude_tools,omitempty"`
	}{Command: m.Command, Args: m.Args, Env: envParts, URL: m.URL, Headers: headerKeys, Tools: tools, ExcludeTools: excludeTools}
	b, err := json.Marshal(payload)
	if err != nil {
		return fmt.Sprintf("%s|%v|%s", m.Command, m.Args, m.URL)
	}
	return string(b)
}

func computeDrift(snap *Snapshot) {
	byName := map[string][]string{}
	variants := map[string]map[string]bool{}
	for _, m := range snap.MCPServers {
		def := canonicalServerDef(m)
		byName[m.Name] = append(byName[m.Name], def)
		if variants[m.Name] == nil {
			variants[m.Name] = map[string]bool{}
		}
		variants[m.Name][def] = true
	}
	driftedTools := map[string]bool{}
	for i := range snap.MCPServers {
		m := &snap.MCPServers[i]
		if len(variants[m.Name]) > 1 && len(byName[m.Name]) > 1 {
			m.Drift = true
			driftedTools[m.Tool] = true
		}
	}
	for i := range snap.Tools {
		if driftedTools[snap.Tools[i].Name] {
			snap.Tools[i].HasConfigDrift = true
		}
		// Keep per-tool copies in sync with the global drift flags so
		// detail panes and any tool-local views see the same state.
		for j := range snap.Tools[i].MCPServers {
			d := &snap.Tools[i].MCPServers[j]
			if len(variants[d.Name]) > 1 && len(byName[d.Name]) > 1 {
				d.Drift = true
			}
		}
	}
}

func (s *Scanner) findMCPServer(toolName, serverName string) (int, bool) {
	for i := range s.snap.MCPServers {
		m := &s.snap.MCPServers[i]
		if m.Tool == toolName && m.Name == serverName {
			return i, true
		}
	}
	return -1, false
}

func (s *Scanner) recountTool(toolName string) {
	for ti := range s.snap.Tools {
		t := &s.snap.Tools[ti]
		if t.Name != toolName {
			continue
		}
		t.MCPServers = lo.Filter(s.snap.MCPServers, func(m config.MCPServer, _ int) bool {
			return m.Tool == toolName
		})
		t.EnabledMCPCount = lo.CountBy(t.MCPServers, func(m config.MCPServer) bool { return m.Enabled })
		t.EnabledSkillCount = lo.CountBy(t.Skills, func(sk config.Skill) bool { return sk.Enabled })
		t.Agents = lo.Filter(s.snap.Agents, func(a config.Agent, _ int) bool {
			return a.Tool == toolName
		})
		t.EnabledAgentCount = lo.CountBy(t.Agents, func(a config.Agent) bool { return a.Enabled })
	}
}

func (s *Scanner) ApplyMCPToggle(toolName, serverName string, enabled bool) error {
	idx, ok := s.findMCPServer(toolName, serverName)
	if !ok {
		return fmt.Errorf("server %q not found for %s", serverName, toolName)
	}
	return s.ApplyServerToggle(s.snap.MCPServers[idx], enabled)
}

// ApplyServerToggle toggles one exact server definition (identity includes
// scope and source path), so a global row and a project/local row with the
// same name edit the right file and state list.
func (s *Scanner) ApplyServerToggle(server config.MCPServer, enabled bool) error {
	def := config.FindToolByName(server.Tool)
	if def == nil {
		return fmt.Errorf("unknown tool: %s", server.Tool)
	}
	key := server.Key()
	idx := -1
	for i := range s.snap.MCPServers {
		if s.snap.MCPServers[i].Key() == key {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("server %q not found for %s (%s)", server.Name, server.Tool, server.Scope)
	}
	srv := s.snap.MCPServers[idx]
	path := srv.SourcePath
	if path == "" {
		path = def.GetMCPServersPath(s.home)
	}
	if !fileExists(path) {
		return fmt.Errorf("config not found: %s", path)
	}

	modified, bk, err := toggleMCPTargets(s.home, path, def, map[string]bool{srv.Name: enabled})
	if err != nil {
		return err
	}

	s.recordOp(undoOp{
		kind:   opConfigWrite,
		desc:   fmt.Sprintf("%s %s (%s)", toggleVerb(enabled), srv.Name, def.DisplayName),
		path:   modified,
		backup: bk,
	})

	for i := range s.snap.MCPServers {
		if s.snap.MCPServers[i].Key() == key {
			s.snap.MCPServers[i].Enabled = enabled
		}
	}
	for ti := range s.snap.Tools {
		t := &s.snap.Tools[ti]
		if t.Name != srv.Tool {
			continue
		}
		for mi := range t.MCPServers {
			if t.MCPServers[mi].Key() == key {
				t.MCPServers[mi].Enabled = enabled
			}
		}
	}
	s.recountTool(srv.Tool)
	computeDrift(&s.snap)
	s.bumpRev()
	return nil
}

func (s *Scanner) ApplyToolWideToggle(toolName string, enable bool) (int, error) {
	def := config.FindToolByName(toolName)
	if def == nil {
		return 0, fmt.Errorf("unknown tool: %s", toolName)
	}

	// group targets by actual source file (global vs project)
	byPath := map[string]map[string]bool{}
	for i := range s.snap.MCPServers {
		m := &s.snap.MCPServers[i]
		if m.Tool != toolName || m.Enabled == enable {
			continue
		}
		p := m.SourcePath
		if p == "" {
			p = def.GetMCPServersPath(s.home)
		}
		if byPath[p] == nil {
			byPath[p] = map[string]bool{}
		}
		byPath[p][m.Name] = enable
	}
	if len(byPath) == 0 {
		return 0, nil
	}
	total := 0
	var firstErr error
	for path, targets := range byPath {
		if !fileExists(path) {
			if firstErr == nil {
				firstErr = fmt.Errorf("config not found: %s", path)
			}
			continue
		}
		modified, bk, err := toggleMCPTargets(s.home, path, def, targets)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		s.recordOp(undoOp{
			kind:   opConfigWrite,
			desc:   fmt.Sprintf("%s %d %s (%s) %s", toggleVerb(enable), len(targets), pluralMCP(len(targets)), def.DisplayName, filepath.Base(path)),
			path:   modified,
			backup: bk,
		})
		total += len(targets)
		for i := range s.snap.MCPServers {
			m := &s.snap.MCPServers[i]
			if m.Tool != toolName {
				continue
			}
			mp := m.SourcePath
			if mp == "" {
				mp = def.GetMCPServersPath(s.home)
			}
			if mp != path {
				continue
			}
			if _, ok := targets[m.Name]; ok {
				m.Enabled = enable
			}
		}
		for ti := range s.snap.Tools {
			t := &s.snap.Tools[ti]
			if t.Name != toolName {
				continue
			}
			for mi := range t.MCPServers {
				mp := t.MCPServers[mi].SourcePath
				if mp == "" {
					mp = def.GetMCPServersPath(s.home)
				}
				if mp != path {
					continue
				}
				if _, ok := targets[t.MCPServers[mi].Name]; ok {
					t.MCPServers[mi].Enabled = enable
				}
			}
		}
	}
	s.recountTool(toolName)
	computeDrift(&s.snap)
	if total == 0 && firstErr != nil {
		return 0, firstErr
	}
	if total > 0 {
		s.bumpRev()
	}
	return total, firstErr
}

func pluralMCP(n int) string {
	if n == 1 {
		return "server"
	}
	return "servers"
}

// ApplyBulkToggle flips an arbitrary slice of servers (e.g. filtered list
// across tools). It groups by actual source file (global vs project) and
// performs one transaction per file, pushing one undo entry per file.
func (s *Scanner) ApplyBulkToggle(servers []config.MCPServer, enable bool) (int, error) {
	if len(servers) == 0 {
		return 0, nil
	}
	type bucket struct {
		def     *config.ToolDefinition
		targets map[string]bool
		tool    string
	}
	byPath := map[string]*bucket{}
	for _, srv := range servers {
		if srv.Enabled == enable {
			continue
		}
		def := config.FindToolByName(srv.Tool)
		if def == nil {
			continue
		}
		path := srv.SourcePath
		if path == "" {
			path = def.GetMCPServersPath(s.home)
		}
		b, ok := byPath[path]
		if !ok {
			b = &bucket{def: def, targets: map[string]bool{}, tool: srv.Tool}
			byPath[path] = b
		}
		b.targets[srv.Name] = enable
	}
	changed := 0
	var firstErr error
	dirtyTools := map[string]bool{}
	for path, b := range byPath {
		if !fileExists(path) {
			if firstErr == nil {
				firstErr = fmt.Errorf("config not found: %s", path)
			}
			continue
		}
		modified, bk, err := toggleMCPTargets(s.home, path, b.def, b.targets)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		s.recordOp(undoOp{
			kind:   opConfigWrite,
			desc:   fmt.Sprintf("%s %d %s (%s) %s", toggleVerb(enable), len(b.targets), pluralMCP(len(b.targets)), b.def.DisplayName, filepath.Base(path)),
			path:   modified,
			backup: bk,
		})
		for i := range s.snap.MCPServers {
			m := &s.snap.MCPServers[i]
			if m.Tool != b.tool {
				continue
			}
			mp := m.SourcePath
			if mp == "" {
				mp = b.def.GetMCPServersPath(s.home)
			}
			if mp != path {
				continue
			}
			if _, ok := b.targets[m.Name]; ok {
				m.Enabled = enable
				changed++
			}
		}
		for ti := range s.snap.Tools {
			t := &s.snap.Tools[ti]
			if t.Name != b.tool {
				continue
			}
			for mi := range t.MCPServers {
				mp := t.MCPServers[mi].SourcePath
				if mp == "" {
					mp = b.def.GetMCPServersPath(s.home)
				}
				if mp != path {
					continue
				}
				if _, ok := b.targets[t.MCPServers[mi].Name]; ok {
					t.MCPServers[mi].Enabled = enable
				}
			}
		}
		dirtyTools[b.tool] = true
	}
	for tool := range dirtyTools {
		s.recountTool(tool)
	}
	computeDrift(&s.snap)
	if changed > 0 {
		s.bumpRev()
	}
	return changed, firstErr
}

func (s *Scanner) findSkill(toolName, skillName, skillPath string) (int, bool) {
	for i := range s.snap.Skills {
		sk := &s.snap.Skills[i]
		if sk.Tool == toolName && sk.Name == skillName && sk.Path == skillPath {
			return i, true
		}
	}
	return -1, false
}

func (s *Scanner) ApplySkillToggle(skill config.Skill, enable bool) error {
	// Official config-based switches take precedence over file rename:
	// Codex [[skills.config]] enabled=false, Crush "disabled_skills".
	switch skill.Tool {
	case "codex":
		return s.applyCodexSkillToggle(skill, enable)
	case "crush":
		return s.applyCrushSkillToggle(skill, enable)
	}
	idx, ok := s.findSkill(skill.Tool, skill.Name, skill.Path)
	if !ok {
		return fmt.Errorf("skill %q not found for %s", skill.Name, skill.Tool)
	}
	base := filepath.Base(skill.Path)
	dir := filepath.Dir(skill.Path)

	var from, to string
	if enable {
		from, to = base, skillFileOn
	} else {
		from, to = base, skillFileOff
	}
	if base != from {
		return fmt.Errorf("unexpected skill file name: %s", base)
	}
	target := filepath.Join(dir, to)
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf("target already exists: %s", target)
	}
	if err := os.Rename(skill.Path, target); err != nil {
		return err
	}

	s.recordOp(undoOp{
		kind:    opSkillRename,
		desc:    fmt.Sprintf("%s skill %s (%s)", toggleVerb(enable), skill.Name, skill.Tool),
		path:    dir,
		prevArg: from,
		curArg:  to,
	})

	s.snap.Skills[idx].Path = target
	s.snap.Skills[idx].Enabled = enable
	s.recountTool(skill.Tool)
	s.bumpRev()
	return nil
}

func (s *Scanner) findAgent(toolName, agentName, agentPath string) (int, bool) {
	for i := range s.snap.Agents {
		ag := &s.snap.Agents[i]
		if ag.Tool == toolName && ag.Name == agentName && ag.Path == agentPath {
			return i, true
		}
	}
	return -1, false
}

// ApplyAgentToggle renames the agent file *.md <-> *.md.disabled
// (toolkitbox's reversible convention; file presence is the universal
// lever —only OpenCode/Gemini document native disable switches).
func (s *Scanner) ApplyAgentToggle(agent config.Agent, enable bool) error {
	idx, ok := s.findAgent(agent.Tool, agent.Name, agent.Path)
	if !ok {
		return fmt.Errorf("agent %q not found for %s", agent.Name, agent.Tool)
	}
	dir := filepath.Dir(agent.Path)
	base := filepath.Base(agent.Path)
	var from, to string
	if enable {
		if !strings.HasSuffix(base, ".disabled") {
			return fmt.Errorf("agent is not disabled: %s", base)
		}
		from, to = base, strings.TrimSuffix(base, ".disabled")
	} else {
		if strings.HasSuffix(base, ".disabled") {
			return fmt.Errorf("agent already disabled: %s", base)
		}
		from, to = base, base+".disabled"
	}
	target := filepath.Join(dir, to)
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf("target already exists: %s", target)
	}
	if err := os.Rename(agent.Path, target); err != nil {
		return err
	}
	s.recordOp(undoOp{
		kind:    opSkillRename,
		desc:    fmt.Sprintf("%s agent %s (%s)", toggleVerb(enable), agent.Name, agent.Tool),
		path:    dir,
		prevArg: from,
		curArg:  to,
	})
	s.snap.Agents[idx].Path = target
	s.snap.Agents[idx].Enabled = enable
	s.recountTool(agent.Tool)
	s.bumpRev()
	return nil
}

// applySkillConfigState layers official config-based skill switches over
// file presence: Codex [[skills.config]] enabled=false and Crush
// "disabled_skills". A config-disabled skill reads as off even when its
// SKILL.md is present.
func (s *Scanner) applySkillConfigState(def config.ToolDefinition, skills []config.Skill) {
	switch def.Name {
	case "crush":
		for _, name := range crushDisabledSkills(s.home) {
			for i := range skills {
				if skills[i].Name == name {
					skills[i].Enabled = false
				}
			}
		}
	case "codex":
		off := codexSkillsDisabled(s.home)
		if len(off) == 0 {
			return
		}
		for i := range skills {
			dir := filepath.Dir(skills[i].Path)
			if off[skills[i].Path] || off[dir] {
				skills[i].Enabled = false
			}
		}
	}
}

// crushDisabledSkills reads the official "disabled_skills" list from crush.json.
func crushDisabledSkills(home string) []string {
	def := config.FindToolByName("crush")
	if def == nil {
		return nil
	}
	raw, err := os.ReadFile(def.GetMCPServersPath(home))
	if err != nil {
		return nil
	}
	clean, _ := stripJSONComments(string(raw))
	var data map[string]any
	if err := json.Unmarshal([]byte(clean), &data); err != nil {
		return nil
	}
	rawList, _ := data["disabled_skills"].([]any)
	var out []string
	for _, v := range rawList {
		if name, ok := v.(string); ok {
			out = append(out, name)
		}
	}
	return out
}

// codexSkillsDisabled maps skill paths disabled via [[skills.config]].
func codexSkillsDisabled(home string) map[string]bool {
	def := config.FindToolByName("codex")
	if def == nil {
		return nil
	}
	raw, err := os.ReadFile(def.GetMCPServersPath(home))
	if err != nil {
		return nil
	}
	var data map[string]any
	if err := toml.Unmarshal(raw, &data); err != nil {
		return nil
	}
	off := map[string]bool{}
	sk, _ := asObject(data["skills"])
	cfg, _ := sk["config"].([]any)
	for _, rawEntry := range cfg {
		entry, ok := asObject(rawEntry)
		if !ok {
			continue
		}
		path, _ := entry["path"].(string)
		if path == "" {
			continue
		}
		if enabled, ok := entry["enabled"].(bool); ok && !enabled {
			off[path] = true
		}
	}
	return off
}

// applyCrushSkillToggle edits the official "disabled_skills" list.
func (s *Scanner) applyCrushSkillToggle(skill config.Skill, enable bool) error {
	def := config.FindToolByName("crush")
	if def == nil {
		return fmt.Errorf("unknown tool: crush")
	}
	path := def.GetMCPServersPath(s.home)
	if err := toggleNameListInJSON(s.home, path, "disabled_skills", skill.Name, enable); err != nil {
		return err
	}
	if idx, ok := s.findSkill(skill.Tool, skill.Name, skill.Path); ok {
		s.snap.Skills[idx].Enabled = enable
	}
	s.recountTool(skill.Tool)
	s.bumpRev()
	return nil
}

// applyCodexSkillToggle edits [[skills.config]] enabled in config.toml.
func (s *Scanner) applyCodexSkillToggle(skill config.Skill, enable bool) error {
	def := config.FindToolByName("codex")
	if def == nil {
		return fmt.Errorf("unknown tool: codex")
	}
	path := def.GetMCPServersPath(s.home)
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if hasTOMLComments(raw) && os.Getenv("TOOLKITBOX_ALLOW_COMMENT_STRIP") != "1" {
		return ErrCommentedConfig
	}
	var data map[string]any
	if err := toml.Unmarshal(raw, &data); err != nil {
		return err
	}
	sk, _ := asObject(data["skills"])
	if sk == nil {
		sk = map[string]any{}
		data["skills"] = sk
	}
	cfg, _ := sk["config"].([]any)
	matched := false
	for _, rawEntry := range cfg {
		entry, ok := asObject(rawEntry)
		if !ok {
			continue
		}
		p, _ := entry["path"].(string)
		if p == skill.Path || p == filepath.Dir(skill.Path) {
			entry["enabled"] = enable
			matched = true
		}
	}
	if !matched && !enable {
		cfg = append(cfg, map[string]any{"path": filepath.Dir(skill.Path), "enabled": false})
		sk["config"] = cfg
	}
	out, err := toml.Marshal(data)
	if err != nil {
		return err
	}
	mode := currentMode(path)
	bk, err := backupFile(s.home, path)
	if err != nil {
		return err
	}
	if err := atomicWrite(path, out, mode); err != nil {
		return err
	}
	s.recordOp(undoOp{
		kind:   opConfigWrite,
		desc:   fmt.Sprintf("%s skill %s (%s)", toggleVerb(enable), skill.Name, skill.Tool),
		path:   path,
		backup: bk,
	})
	if idx, ok := s.findSkill(skill.Tool, skill.Name, skill.Path); ok {
		s.snap.Skills[idx].Enabled = enable
	}
	s.recountTool(skill.Tool)
	s.bumpRev()
	return nil
}

// toggleNameListInJSON adds/removes a name from a top-level JSON string
// list (enable=true removes, false adds). One backup + atomic write.
func toggleNameListInJSON(home, path, listKey, name string, enable bool) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	clean, hadComments := stripJSONComments(string(raw))
	if hadComments && os.Getenv("TOOLKITBOX_ALLOW_COMMENT_STRIP") != "1" {
		return ErrCommentedConfig
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(clean), &data); err != nil {
		return err
	}
	if err := applyStateList(data, &config.StateList{ListKey: listKey}, name, enable); err != nil {
		return err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(data); err != nil {
		return err
	}
	mode := currentMode(path)
	if _, err := backupFile(home, path); err != nil {
		return err
	}
	return atomicWrite(path, buf.Bytes(), mode)
}

func (s *Scanner) UndoLast() (string, error) {
	defer s.refreshBackupHolds()
	if len(s.history) == 0 {
		return "", errors.New("nothing to undo")
	}
	op := s.history[len(s.history)-1]
	s.history = s.history[:len(s.history)-1]

	switch op.kind {
	case opConfigWrite:
		redoOp, err := s.undoConfigWrite(op)
		if err != nil {
			return op.desc, err
		}
		s.redo = append(s.redo, redoOp)
	case opSkillRename:
		from := filepath.Join(op.path, op.curArg)
		to := filepath.Join(op.path, op.prevArg)
		if err := os.Rename(from, to); err != nil {
			return op.desc, err
		}
		s.redo = append(s.redo, op)
	case opSyncBatch:
		redoOps := make([]undoOp, 0, len(op.batch))
		for _, sub := range op.batch {
			redoOp, err := s.undoConfigWrite(sub)
			if err != nil {
				return op.desc, err
			}
			redoOps = append(redoOps, redoOp)
		}
		s.redo = append(s.redo, undoOp{kind: opSyncBatch, desc: op.desc, batch: redoOps})
	case opSkillSnapshot:
		redoOp, err := s.undoSkillSnapshotOp(op)
		if err != nil {
			return op.desc, err
		}
		s.redo = append(s.redo, redoOp)
	}
	s.appendLog("undo", op.desc)
	s.bumpRev()
	return op.desc, nil
}

// undoConfigWrite captures the post-write state for redo, then restores
// the pre-write backup (or removes a file the write created).
func (s *Scanner) undoConfigWrite(op undoOp) (undoOp, error) {
	postBK := ""
	if fileExists(op.path) {
		if bk, err := backupFile(s.home, op.path); err == nil {
			postBK = bk
		}
	}
	redoOp := op
	redoOp.redoBackup = postBK
	if op.backup == "" {
		if err := os.Remove(op.path); err != nil && !os.IsNotExist(err) {
			return undoOp{}, err
		}
	} else if err := RestoreBackup(op.path, op.backup); err != nil {
		return undoOp{}, err
	}
	return redoOp, nil
}

func (s *Scanner) redoConfigWrite(op undoOp) error {
	if op.redoBackup == "" {
		if err := os.Remove(op.path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return RestoreBackup(op.path, op.redoBackup)
}

// RedoLast re-applies the most recently undone change and pushes it back
// onto the undo stack so undo/redo can alternate.
func (s *Scanner) RedoLast() (string, error) {
	defer s.refreshBackupHolds()
	if len(s.redo) == 0 {
		return "", errors.New("nothing to redo")
	}
	op := s.redo[len(s.redo)-1]
	s.redo = s.redo[:len(s.redo)-1]

	switch op.kind {
	case opConfigWrite:
		if err := s.redoConfigWrite(op); err != nil {
			return op.desc, err
		}
		s.history = append(s.history, op)
	case opSkillRename:
		from := filepath.Join(op.path, op.prevArg)
		to := filepath.Join(op.path, op.curArg)
		if err := os.Rename(from, to); err != nil {
			return op.desc, err
		}
		s.history = append(s.history, op)
	case opSyncBatch:
		for _, sub := range op.batch {
			if err := s.redoConfigWrite(sub); err != nil {
				return op.desc, err
			}
		}
		s.history = append(s.history, op)
	case opSkillSnapshot:
		roots := op.snapRoots
		if len(roots) == 0 {
			roots = mustManifestRoots(op.snapDir)
		}
		preDir, err := s.snapshotSkillRoots(roots)
		if err != nil {
			return op.desc, err
		}
		if err := s.restoreSkillSnapshot(op.snapDir); err != nil {
			_ = os.RemoveAll(preDir)
			return op.desc, err
		}
		s.history = append(s.history, undoOp{kind: opSkillSnapshot, desc: op.desc, snapDir: preDir, snapRoots: roots})
	}
	s.appendLog("redo", op.desc)
	s.bumpRev()
	return op.desc, nil
}

func toggleVerb(enabled bool) string {
	if enabled {
		return "Enable"
	}
	return "Disable"
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
