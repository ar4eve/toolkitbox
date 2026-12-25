package scanner

import (
	"fmt"
	"sort"
)

// StackApplyResult summarizes one profile/stack application.
type StackApplyResult struct {
	Profile       string            `json:"profile"`
	DryRun        bool              `json:"dry_run"`
	MCP           map[string]int    `json:"mcp"`
	Skills        []SkillLinkChange `json:"skills,omitempty"`
	AgentsEnabled []string          `json:"agents_enabled,omitempty"`
	Notes         []string          `json:"notes,omitempty"`
}

// ApplyStack applies a canonical profile as a unified stack: canonical MCP
// sync with the profile, optional canonical skill links for profile.Skills,
// and enabling listed custom agents. Disabled agents outside the list are
// left untouched. DryRun previews every layer without writing.
func (s *Scanner) ApplyStack(name string, dryRun bool) (StackApplyResult, error) {
	res := StackApplyResult{Profile: name, DryRun: dryRun, MCP: map[string]int{}}
	profiles, _, err := s.CanonicalProfiles()
	if err != nil {
		return res, err
	}
	var found *ProfileInfo
	for i := range profiles {
		if profiles[i].Name == name {
			found = &profiles[i]
			break
		}
	}
	if found == nil {
		return res, fmt.Errorf("profile %q not found", name)
	}
	counts, err := s.SyncCanonicalOptions(SyncOptions{Profile: name, DryRun: dryRun})
	if err != nil {
		return res, err
	}
	res.MCP = counts
	res.Notes = append(res.Notes, s.LastSyncNotes()...)
	if len(found.Skills) > 0 {
		changes, serr := s.SyncCanonicalSkills(SyncSkillsOptions{
			DryRun: dryRun, Tools: found.Tools, OnlySkills: found.Skills,
		})
		if serr != nil {
			return res, serr
		}
		res.Skills = changes
	}
	if len(found.Agents) > 0 {
		want := map[string]bool{}
		for _, a := range found.Agents {
			want[a] = true
		}
		allowedTools := map[string]bool{}
		for _, t := range found.Tools {
			allowedTools[t] = true
		}
		for _, ag := range s.snap.Agents {
			if len(allowedTools) > 0 && !allowedTools[ag.Tool] {
				continue
			}
			if !want[ag.Name] || ag.Enabled {
				continue
			}
			if dryRun {
				res.AgentsEnabled = append(res.AgentsEnabled, ag.Name)
				continue
			}
			if err := s.ApplyAgentToggle(ag, true); err != nil {
				return res, fmt.Errorf("enable agent %s/%s: %w", ag.Tool, ag.Name, err)
			}
			res.AgentsEnabled = append(res.AgentsEnabled, ag.Name)
		}
		sort.Strings(res.AgentsEnabled)
	}
	return res, nil
}
