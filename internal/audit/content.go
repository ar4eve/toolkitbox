package audit

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

// contentIssue checks that a SKILL.md / agent markdown file has a usable
// YAML frontmatter block (opening and closing --- delimiters).
func contentIssue(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "cannot read file: " + err.Error()
	}
	text := strings.TrimLeft(strings.TrimPrefix(string(raw), "\ufeff"), " \t\r\n")
	if !strings.HasPrefix(text, "---") {
		return "missing frontmatter (name/description)"
	}
	rest := text[3:]
	if i := strings.IndexByte(rest, '\n'); i >= 0 {
		rest = rest[i+1:]
	} else {
		return "malformed frontmatter: missing closing ---"
	}
	for _, line := range strings.Split(rest, "\n") {
		if strings.TrimSpace(line) == "---" {
			return ""
		}
	}
	return "malformed frontmatter: missing closing ---"
}

func auditSkills(skills []config.Skill) []Finding {
	if len(skills) == 0 {
		return nil
	}
	var findings []Finding
	byName := map[string][]config.Skill{}
	scannedTrust := map[string]bool{}
	for _, s := range skills {
		byName[s.Name] = append(byName[s.Name], s)
		if issue := contentIssue(s.Path); issue != "" {
			findings = append(findings, Finding{
				Severity: "warning",
				Kind:     "skill_invalid",
				Tool:     s.Tool,
				Name:     s.Name,
				Path:     s.Path,
				Message:  issue,
			})
		}
		key := s.Path
		if resolved, err := filepath.EvalSymlinks(s.Path); err == nil {
			key = resolved
		}
		if scannedTrust[key] {
			continue
		}
		scannedTrust[key] = true
		if raw, err := os.ReadFile(s.Path); err == nil {
			report := scanner.AnalyzeSkillTrust(string(raw))
			// Report only high-signal trust findings in audit, deduped by
			// content digest; review-level mentions stay visible in Skills
			// inspect so audit does not flood with routine network/script
			// references from every installed skill.
			if report.Level == "high" && !scannedTrust["digest:"+report.Digest] &&
				!isBundledToolkitSkill(s) {
				scannedTrust["digest:"+report.Digest] = true
				findings = append(findings, Finding{
					Severity: "warning",
					Kind:     "skill_trust",
					Tool:     s.Tool,
					Name:     s.Name,
					Path:     s.Path,
					Message:  "skill content trust review: " + report.Summary() + " (open Skills inspect before trusting)",
				})
			}
		}
	}
	names := make([]string, 0, len(byName))
	for n := range byName {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		group := byName[n]
		seen := map[string]bool{}
		var paths []string
		for _, s := range group {
			key := s.Path
			if resolved, err := filepath.EvalSymlinks(s.Path); err == nil {
				key = resolved
			}
			if !seen[key] {
				seen[key] = true
				paths = append(paths, s.Path)
			}
		}
		if len(paths) < 2 {
			continue
		}
		sort.Strings(paths)
		shown := paths
		extra := ""
		if len(shown) > 3 {
			shown = shown[:3]
			extra = fmt.Sprintf(" (+%d more)", len(paths)-3)
		}
		findings = append(findings, Finding{
			Severity: "warning",
			Kind:     "skill_duplicate",
			Name:     n,
			Path:     paths[0],
			Message:  fmt.Sprintf("skill name %q exists at %d paths: %s%s", n, len(paths), strings.Join(shown, ", "), extra),
		})
	}
	return findings
}

func auditAgents(agents []config.Agent) []Finding {
	if len(agents) == 0 {
		return nil
	}
	var findings []Finding
	byName := map[string][]config.Agent{}
	for _, a := range agents {
		byName[a.Name] = append(byName[a.Name], a)
		if issue := contentIssue(a.Path); issue != "" {
			findings = append(findings, Finding{
				Severity: "warning",
				Kind:     "agent_invalid",
				Tool:     a.Tool,
				Name:     a.Name,
				Path:     a.Path,
				Message:  issue,
			})
		}
	}
	names := make([]string, 0, len(byName))
	for n := range byName {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		group := byName[n]
		seen := map[string]bool{}
		var paths []string
		for _, a := range group {
			if !seen[a.Path] {
				seen[a.Path] = true
				paths = append(paths, a.Path)
			}
		}
		if len(paths) < 2 {
			continue
		}
		sort.Strings(paths)
		shown := paths
		extra := ""
		if len(shown) > 3 {
			shown = shown[:3]
			extra = fmt.Sprintf(" (+%d more)", len(paths)-3)
		}
		findings = append(findings, Finding{
			Severity: "warning",
			Kind:     "agent_duplicate",
			Name:     n,
			Path:     paths[0],
			Message:  fmt.Sprintf("agent name %q exists at %d paths: %s%s", n, len(paths), strings.Join(shown, ", "), extra),
		})
	}
	return findings
}

func isBundledToolkitSkill(s config.Skill) bool {
	if s.Name != "toolkitbox" {
		return false
	}
	p := filepath.ToSlash(s.Path)
	return strings.Contains(p, "/.toolkitbox/skills/toolkitbox/")
}
