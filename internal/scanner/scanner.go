package scanner

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/samber/lo"
	"github.com/toolkitbox/toolkitbox/internal/config"
)

type ScanError struct {
	Tool string
	Path string
	Err  error
}

type Snapshot struct {
	Tools      []config.Tool
	MCPServers []config.MCPServer
	Skills     []config.Skill
	Errors     []ScanError
}

type opKind int

const (
	opConfigWrite opKind = iota
	opSkillRename
)

type undoOp struct {
	kind    opKind
	desc    string
	path    string
	backup  string
	prevArg string
	curArg  string
}

type Scanner struct {
	home    string
	snap    Snapshot
	history []undoOp
}

func New() *Scanner {
	return NewWithHome(config.UserHome())
}

func NewWithHome(home string) *Scanner {
	return &Scanner{home: home}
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

func (s *Scanner) Errors() []ScanError {
	return s.snap.Errors
}

func (s *Scanner) HistoryTopDesc() (string, bool) {
	if len(s.history) == 0 {
		return "", false
	}
	return s.history[len(s.history)-1].desc, true
}

func (s *Scanner) ScanAll() error {
	snap := Snapshot{Tools: []config.Tool{}, MCPServers: []config.MCPServer{}, Skills: []config.Skill{}, Errors: []ScanError{}}
	// Shared skill dirs (e.g. ~/.agents/skills) are read by many tools;
	// the global skill list dedupes by path so one file appears once.
	seenSkillPaths := map[string]bool{}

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

		tool.EnabledMCPCount = lo.CountBy(tool.MCPServers, func(m config.MCPServer) bool { return m.Enabled })
		tool.EnabledSkillCount = lo.CountBy(tool.Skills, func(sk config.Skill) bool { return sk.Enabled })

		snap.Tools = append(snap.Tools, tool)
		snap.MCPServers = append(snap.MCPServers, tool.MCPServers...)
		for _, sk := range tool.Skills {
			if seenSkillPaths[sk.Path] {
				continue
			}
			seenSkillPaths[sk.Path] = true
			snap.Skills = append(snap.Skills, sk)
		}
	}
	// Project-scope configs: walk from cwd or git root, merge into same
	// tools (Scope=project) plus into global MCP list. Visible as extra
	// servers whose right-detail shows "· project" and toggle edits the
	// project file (SourcePath) transactionally per file.
	if projectRoot := config.FindProjectRoot(""); projectRoot != "" {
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
	}
	sort.SliceStable(snap.Skills, func(i, j int) bool {
		if snap.Skills[i].Tool != snap.Skills[j].Tool {
			return snap.Skills[i].Tool < snap.Skills[j].Tool
		}
		return snap.Skills[i].Name < snap.Skills[j].Name
	})

	computeDrift(&snap)
	s.snap = snap
	return nil
}

func (s *Scanner) scanToolMCPs(def config.ToolDefinition, snap *Snapshot) []config.MCPServer {
	path := def.GetMCPServersPath(s.home)
	return s.scanToolMCPsAtPath(def, path, snap)
}

func (s *Scanner) scanToolMCPsAtPath(def config.ToolDefinition, path string, snap *Snapshot) []config.MCPServer {
	raw, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			snap.Errors = append(snap.Errors, ScanError{Tool: def.Name, Path: path, Err: err})
		}
		return nil
	}
	data, _, err := decodeConfig(raw, def.Format)
	if err != nil {
		snap.Errors = append(snap.Errors, ScanError{Tool: def.Name, Path: path, Err: err})
		return nil
	}
	root := findRootKey(data)
	if root == "" {
		return nil
	}
	servers := parseServerEntries(data[root], def.Name, def.DisabledKey)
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
	return skills
}

func canonicalServerDef(m config.MCPServer) string {
	envKeys := lo.Keys(m.Env)
	sort.Strings(envKeys)
	envParts := make([]string, 0, len(envKeys))
	for _, k := range envKeys {
		envParts = append(envParts, k+"="+m.Env[k])
	}
	payload := struct {
		Command string   `json:"command,omitempty"`
		Args    []string `json:"args,omitempty"`
		Env     []string `json:"env,omitempty"`
		URL     string   `json:"url,omitempty"`
	}{Command: m.Command, Args: m.Args, Env: envParts, URL: m.URL}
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
	}
}

func (s *Scanner) ApplyMCPToggle(toolName, serverName string, enabled bool) error {
	def := config.FindToolByName(toolName)
	if def == nil {
		return fmt.Errorf("unknown tool: %s", toolName)
	}
	idx, ok := s.findMCPServer(toolName, serverName)
	if !ok {
		return fmt.Errorf("server %q not found for %s", serverName, toolName)
	}
	srv := s.snap.MCPServers[idx]
	path := srv.SourcePath
	if path == "" {
		path = def.GetMCPServersPath(s.home)
	}
	if !fileExists(path) {
		return fmt.Errorf("config not found: %s", path)
	}

	bk, err := ToggleMCPServerInFile(s.home, path, def.Format, serverName, enabled, def.DisabledKey, def.StateList)
	if err != nil {
		return err
	}

	s.history = append(s.history, undoOp{
		kind:   opConfigWrite,
		desc:   fmt.Sprintf("%s %s (%s)", toggleVerb(enabled), serverName, def.DisplayName),
		path:   path,
		backup: bk,
	})

	s.snap.MCPServers[idx].Enabled = enabled
	for ti := range s.snap.Tools {
		t := &s.snap.Tools[ti]
		if t.Name != toolName {
			continue
		}
		for mi := range t.MCPServers {
			if t.MCPServers[mi].Name == serverName {
				t.MCPServers[mi].Enabled = enabled
			}
		}
	}
	s.recountTool(toolName)
	computeDrift(&s.snap)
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
		bk, err := ToggleMCPsInFile(s.home, path, def.Format, targets, def.DisabledKey, def.StateList)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		s.history = append(s.history, undoOp{
			kind:   opConfigWrite,
			desc:   fmt.Sprintf("%s %d %s (%s) %s", toggleVerb(enable), len(targets), pluralMCP(len(targets)), def.DisplayName, filepath.Base(path)),
			path:   path,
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
	return total, firstErr
}

func sortedKeysFromMap(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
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
		bk, err := ToggleMCPsInFile(s.home, path, b.def.Format, b.targets, b.def.DisabledKey, b.def.StateList)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		s.history = append(s.history, undoOp{
			kind:   opConfigWrite,
			desc:   fmt.Sprintf("%s %d %s (%s) %s", toggleVerb(enable), len(b.targets), pluralMCP(len(b.targets)), b.def.DisplayName, filepath.Base(path)),
			path:   path,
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

	s.history = append(s.history, undoOp{
		kind:    opSkillRename,
		desc:    fmt.Sprintf("%s skill %s (%s)", toggleVerb(enable), skill.Name, skill.Tool),
		path:    dir,
		prevArg: from,
		curArg:  to,
	})

	s.snap.Skills[idx].Path = target
	s.snap.Skills[idx].Enabled = enable
	s.recountTool(skill.Tool)
	return nil
}

func (s *Scanner) UndoLast() (string, error) {
	if len(s.history) == 0 {
		return "", errors.New("nothing to undo")
	}
	op := s.history[len(s.history)-1]
	s.history = s.history[:len(s.history)-1]

	switch op.kind {
	case opConfigWrite:
		if err := RestoreBackup(op.path, op.backup); err != nil {
			return op.desc, err
		}
	case opSkillRename:
		from := filepath.Join(op.path, op.curArg)
		to := filepath.Join(op.path, op.prevArg)
		if err := os.Rename(from, to); err != nil {
			return op.desc, err
		}
	}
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
