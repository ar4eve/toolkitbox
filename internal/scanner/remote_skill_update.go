package scanner

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/system"
)

// ImportedRemoteSkill is a canonical skill accompanied by a provenance
// sidecar written during remote import.
type ImportedRemoteSkill struct {
	Name      string
	Dir       string
	SkillPath string
	Origin    RemoteSkillOrigin
	Content   string
}

// RemoteSkillStatusEntry describes the relationship between an imported skill
// and its upstream source at the time of the check.
type RemoteSkillStatusEntry struct {
	Skill         string            `json:"skill"`
	Path          string            `json:"path"`
	Server        string            `json:"server"`
	Tool          string            `json:"tool,omitempty"`
	URI           string            `json:"uri,omitempty"`
	Status        string            `json:"status"` // up_to_date | update_available | local_modified | origin_changed | server_missing | fetch_error
	Message       string            `json:"message,omitempty"`
	OriginDigest  string            `json:"origin_sha256,omitempty"`
	LocalDigest   string            `json:"local_sha256,omitempty"`
	RemoteDigest  string            `json:"remote_sha256,omitempty"`
	Trust         *SkillTrustReport `json:"trust,omitempty"`
	Diff          string            `json:"diff,omitempty"`
	OriginChanged bool              `json:"origin_changed,omitempty"`
	LocalEdited   bool              `json:"local_modified,omitempty"`
}

// RemoteSkillCheckResult is the JSON-friendly result of a check pass.
type RemoteSkillCheckResult struct {
	CheckedAt string                   `json:"checked_at"`
	Entries   []RemoteSkillStatusEntry `json:"entries"`
}

// RemoteSkillUpdatePlan carries the fetched upstream state needed to apply an
// update after the user explicitly trusts the new content.
type RemoteSkillUpdatePlan struct {
	Entry     RemoteSkillStatusEntry `json:"entry"`
	Content   string                 `json:"-"`
	Origin    RemoteSkillOrigin      `json:"-"`
	Dir       string                 `json:"-"`
	SkillPath string                 `json:"-"`
}

// DiscoverImportedRemoteSkills lists canonical skills carrying an origin
// sidecar. scopeProject selects the repository canonical root; otherwise the
// global ~/.toolkitbox/skills root is used.
func DiscoverImportedRemoteSkills(home, projectRoot string) ([]ImportedRemoteSkill, error) {
	root := filepath.Join(config.ToolkitDir(home), "skills")
	if projectRoot != "" {
		root = filepath.Join(projectRoot, ".toolkitbox", "skills")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []ImportedRemoteSkill
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		dir := filepath.Join(root, ent.Name())
		raw, err := os.ReadFile(filepath.Join(dir, ".toolkitbox-origin.json"))
		if err != nil {
			continue
		}
		var origin RemoteSkillOrigin
		if err := json.Unmarshal(raw, &origin); err != nil || origin.Server == "" {
			continue
		}
		skillPath := filepath.Join(dir, skillFileOn)
		contentBytes, err := os.ReadFile(skillPath)
		if err != nil {
			continue
		}
		out = append(out, ImportedRemoteSkill{
			Name: ent.Name(), Dir: dir, SkillPath: skillPath, Origin: origin, Content: string(contentBytes),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// CheckRemoteSkillUpdates checks imported canonical skills against the
// configured MCP servers. It executes configured server commands to fetch the
// upstream skill exactly like `skills import-remote`; callers must invoke it
// explicitly.
func CheckRemoteSkillUpdates(home, projectRoot, name, toolFilter string, project bool) (RemoteSkillCheckResult, error) {
	res := RemoteSkillCheckResult{CheckedAt: time.Now().UTC().Format(time.RFC3339), Entries: []RemoteSkillStatusEntry{}}
	imported, err := DiscoverImportedRemoteSkills(home, rootIf(project, projectRoot))
	if err != nil {
		return res, err
	}
	sc := NewWithSystem(home, system.Real())
	if project && projectRoot != "" {
		sc.SetProjectRoot(projectRoot)
	}
	if err := sc.ScanAll(); err != nil {
		return res, err
	}
	servers := sc.MCPServers()
	for _, imp := range imported {
		if name != "" && imp.Name != name {
			continue
		}
		if toolFilter != "" && imp.Origin.Tool != toolFilter {
			continue
		}
		plan, err := planRemoteSkillUpdateFor(imp, servers)
		if err != nil {
			res.Entries = append(res.Entries, RemoteSkillStatusEntry{
				Skill: imp.Name, Path: imp.SkillPath, Server: imp.Origin.Server, Tool: imp.Origin.Tool,
				URI: imp.Origin.URI, Status: "fetch_error", Message: err.Error(),
			})
			continue
		}
		res.Entries = append(res.Entries, plan.Entry)
	}
	return res, nil
}

func rootIf(project bool, projectRoot string) string {
	if project {
		return projectRoot
	}
	return ""
}

// PlanRemoteSkillUpdate checks one imported skill and returns the upstream
// content plus a diff and trust report. It writes nothing.
func PlanRemoteSkillUpdate(home, projectRoot, name, toolFilter string, project bool) (*RemoteSkillUpdatePlan, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("skill name is required")
	}
	imported, err := DiscoverImportedRemoteSkills(home, rootIf(project, projectRoot))
	if err != nil {
		return nil, err
	}
	var match *ImportedRemoteSkill
	for i := range imported {
		if imported[i].Name == name {
			if toolFilter != "" && imported[i].Origin.Tool != toolFilter {
				continue
			}
			match = &imported[i]
			break
		}
	}
	if match == nil {
		return nil, fmt.Errorf("no imported remote skill %q found in canonical skills", name)
	}
	sc := NewWithSystem(home, system.Real())
	if project && projectRoot != "" {
		sc.SetProjectRoot(projectRoot)
	}
	if err := sc.ScanAll(); err != nil {
		return nil, err
	}
	return planRemoteSkillUpdateFor(*match, sc.MCPServers())
}

func planRemoteSkillUpdateFor(imp ImportedRemoteSkill, servers []config.MCPServer) (*RemoteSkillUpdatePlan, error) {
	baseEntry := RemoteSkillStatusEntry{
		Skill: imp.Name, Path: imp.SkillPath, Server: imp.Origin.Server, Tool: imp.Origin.Tool,
		URI: imp.Origin.URI, OriginDigest: imp.Origin.Digest,
	}
	localDigest := AnalyzeSkillTrust(imp.Content).Digest
	baseEntry.LocalDigest = localDigest
	baseEntry.LocalEdited = imp.Origin.Digest != "" && localDigest != imp.Origin.Digest

	var server *config.MCPServer
	for i := range servers {
		m := servers[i]
		if m.Name != imp.Origin.Server {
			continue
		}
		if imp.Origin.Tool != "" && m.Tool != imp.Origin.Tool {
			continue
		}
		cp := m
		server = &cp
		break
	}
	if server == nil {
		baseEntry.Status = "server_missing"
		baseEntry.Message = "source MCP server is no longer configured"
		return &RemoteSkillUpdatePlan{Entry: baseEntry, Origin: imp.Origin, Dir: imp.Dir, SkillPath: imp.SkillPath}, nil
	}
	if imp.Origin.SourcePath != "" && server.SourcePath != imp.Origin.SourcePath {
		baseEntry.OriginChanged = true
	}
	content, uri, err := FetchRemoteSkill(*server, imp.Name)
	if err != nil {
		baseEntry.Status = "fetch_error"
		baseEntry.Message = err.Error()
		return &RemoteSkillUpdatePlan{Entry: baseEntry, Origin: imp.Origin, Dir: imp.Dir, SkillPath: imp.SkillPath}, nil
	}
	if imp.Origin.URI != "" && uri != "" && uri != imp.Origin.URI {
		baseEntry.OriginChanged = true
	}
	trust := AnalyzeSkillTrust(content)
	baseEntry.RemoteDigest = trust.Digest
	baseEntry.Trust = &trust
	baseEntry.URI = firstNonEmpty(uri, imp.Origin.URI)
	upstreamChanged := imp.Origin.Digest == "" || trust.Digest != imp.Origin.Digest
	switch {
	case baseEntry.OriginChanged:
		baseEntry.Status = "origin_changed"
		baseEntry.Message = "the source server definition or skill URI changed since import"
	case baseEntry.LocalEdited:
		baseEntry.Status = "local_modified"
		baseEntry.Message = "local SKILL.md was edited after import"
	case upstreamChanged:
		baseEntry.Status = "update_available"
		baseEntry.Message = "upstream SKILL.md changed since import"
	default:
		baseEntry.Status = "up_to_date"
		baseEntry.Message = "local skill matches upstream"
	}
	if baseEntry.Status == "local_modified" && upstreamChanged {
		baseEntry.Message = "local SKILL.md was edited after import; upstream also changed"
	}
	if baseEntry.Status == "origin_changed" && upstreamChanged {
		baseEntry.Message += "; upstream content also changed"
	}
	if trust.Digest != localDigest {
		baseEntry.Diff = UnifiedDiff(imp.Content, content, "local/"+imp.Name+"/SKILL.md", "remote/"+imp.Name+"/SKILL.md")
	}
	return &RemoteSkillUpdatePlan{
		Entry: baseEntry, Content: content, Origin: imp.Origin, Dir: imp.Dir, SkillPath: imp.SkillPath,
	}, nil
}

// ApplyRemoteSkillUpdate writes the planned upstream content through a skill
// snapshot so the update is undoable. Callers must have already shown the
// trust report and obtained explicit confirmation.
func (s *Scanner) ApplyRemoteSkillUpdate(plan *RemoteSkillUpdatePlan) (string, error) {
	if plan == nil {
		return "", errors.New("missing update plan")
	}
	if strings.TrimSpace(plan.Content) == "" {
		return "", errors.New("refusing to write empty skill content")
	}
	snapDir, err := s.BeginSkillSnapshot()
	if err != nil {
		return "", fmt.Errorf("snapshot skills: %w", err)
	}
	fail := func(err error) (string, error) {
		_ = s.AbortSkillSnapshot(snapDir)
		return "", err
	}
	content := plan.Content
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	tmp := plan.SkillPath + ".tk-update"
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		return fail(err)
	}
	if err := os.Rename(tmp, plan.SkillPath); err != nil {
		_ = os.Remove(tmp)
		return fail(err)
	}
	trust := AnalyzeSkillTrust(content)
	var signals []string
	for _, f := range trust.Findings {
		signals = append(signals, f.Severity+":"+f.Category+":"+f.Message)
	}
	origin := plan.Origin
	origin.URI = plan.Entry.URI
	origin.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	origin.Digest = trust.Digest
	origin.TrustLevel = trust.Level
	origin.TrustSignals = signals
	raw, _ := json.MarshalIndent(origin, "", "  ")
	if err := os.WriteFile(filepath.Join(plan.Dir, ".toolkitbox-origin.json"), append(raw, '\n'), 0o644); err != nil {
		return fail(err)
	}
	s.CommitSkillSnapshot(snapDir, "Update remote skill "+plan.Entry.Skill+" from "+origin.Server)
	ClearRemoteSkillCheckResult(s.home)
	return plan.SkillPath, nil
}

// CheckRemoteSkillOriginsLocal returns local-only origin problems without
// contacting any server; used by audit for skill_origin_changed findings.
func CheckRemoteSkillOriginsLocal(home, projectRoot string, servers []config.MCPServer) []RemoteSkillStatusEntry {
	imported, err := DiscoverImportedRemoteSkills(home, projectRoot)
	if err != nil {
		return nil
	}
	var out []RemoteSkillStatusEntry
	for _, imp := range imported {
		found := false
		changed := false
		for _, m := range servers {
			if m.Name != imp.Origin.Server {
				continue
			}
			if imp.Origin.Tool != "" && m.Tool != imp.Origin.Tool {
				continue
			}
			found = true
			if imp.Origin.SourcePath != "" && m.SourcePath != imp.Origin.SourcePath {
				changed = true
			}
		}
		switch {
		case !found:
			out = append(out, RemoteSkillStatusEntry{
				Skill: imp.Name, Path: imp.SkillPath, Server: imp.Origin.Server, Tool: imp.Origin.Tool,
				URI: imp.Origin.URI, Status: "server_missing",
				Message: "source MCP server is no longer configured",
			})
		case changed:
			out = append(out, RemoteSkillStatusEntry{
				Skill: imp.Name, Path: imp.SkillPath, Server: imp.Origin.Server, Tool: imp.Origin.Tool,
				URI: imp.Origin.URI, Status: "origin_changed", OriginChanged: true,
				Message: "the source server config path changed since import",
			})
		}
	}
	return out
}

// LoadRemoteSkillOrigin reads the provenance sidecar beside a SKILL.md path.
func LoadRemoteSkillOrigin(skillPath string) (*RemoteSkillOrigin, error) {
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(skillPath), ".toolkitbox-origin.json"))
	if err != nil {
		return nil, err
	}
	var origin RemoteSkillOrigin
	if err := json.Unmarshal(raw, &origin); err != nil {
		return nil, err
	}
	return &origin, nil
}

func remoteSkillStatusPath(home string) string {
	if strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(config.ToolkitDir(home), "remote-skill-check.json")
}

// SaveRemoteSkillCheckResult records the latest explicit check-remote result
// so audit can surface cached update availability without contacting servers.
func SaveRemoteSkillCheckResult(home string, res RemoteSkillCheckResult) error {
	path := remoteSkillStatusPath(home)
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// LoadRemoteSkillCheckResult reads the cached explicit check-remote result.
func LoadRemoteSkillCheckResult(home string) (RemoteSkillCheckResult, bool) {
	var res RemoteSkillCheckResult
	path := remoteSkillStatusPath(home)
	if path == "" {
		return res, false
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return res, false
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return res, false
	}
	return res, true
}

// ClearRemoteSkillCheckResult drops cached remote check results after a
// skill update or re-import so audit never warns on stale state.
func ClearRemoteSkillCheckResult(home string) {
	if path := remoteSkillStatusPath(home); path != "" {
		_ = os.Remove(path)
	}
}
