package app

import "strings"

func (m Model) matchQuery(candidates ...string) bool {
	q := strings.ToLower(strings.TrimSpace(m.searchQuery))
	if q == "" {
		return true
	}
	// prefix filters: tool:foo  drift  enabled  disabled  error:
	if strings.HasPrefix(q, "tool:") {
		want := strings.TrimPrefix(q, "tool:")
		for _, c := range candidates {
			if strings.Contains(strings.ToLower(c), want) {
				return true
			}
		}
		return false
	}
	if q == "drift" || q == "drift:true" {
		// caller must pass drift token as candidate; fallback to substring
	}
	for _, candidate := range candidates {
		if strings.Contains(strings.ToLower(candidate), q) {
			return true
		}
	}
	// fuzzy fallback: all chars of q appear in order in any candidate
	for _, candidate := range candidates {
		if fuzzyContains(strings.ToLower(candidate), q) {
			return true
		}
	}
	return false
}

func fuzzyContains(s, q string) bool {
	si, qi := 0, 0
	for si < len(s) && qi < len(q) {
		if s[si] == q[qi] {
			qi++
		}
		si++
	}
	return qi == len(q)
}

func (m Model) filteredToolRefs() []ref {
	tools := m.sc.Tools()
	refs := make([]ref, 0, len(tools))
	for i := range tools {
		t := tools[i]
		if m.matchQuery(t.Name, t.DisplayName, t.ConfigPath) {
			refs = append(refs, ref{idx: i})
		}
	}
	return refs
}

func (m Model) filteredMCPRefs() []ref {
	servers := m.sc.MCPServers()
	refs := make([]ref, 0, len(servers))
	for i := range servers {
		s := servers[i]
		driftTok := ""
		if s.Drift {
			driftTok = "drift"
		}
		enabledTok := "disabled"
		if s.Enabled {
			enabledTok = "enabled"
		}
		if m.matchQuery(s.Name, s.Tool, s.Command, s.URL, driftTok, enabledTok, strings.Join(s.Args, " ")) {
			refs = append(refs, ref{idx: i})
		}
	}
	return refs
}

func (m Model) filteredSkillRefs() []ref {
	skills := m.sc.Skills()
	refs := make([]ref, 0, len(skills))
	for i := range skills {
		s := skills[i]
		if m.matchQuery(s.Name, s.Tool, s.Description, s.Path) {
			refs = append(refs, ref{idx: i})
		}
	}
	return refs
}

func (m Model) filteredErrorRefs() []ref {
	errs := m.sc.Errors()
	refs := make([]ref, 0, len(errs))
	for i := range errs {
		e := errs[i]
		if m.matchQuery(e.Tool, e.Path, e.Err.Error()) {
			refs = append(refs, ref{idx: i})
		}
	}
	return refs
}

func (m Model) filteredAgentRefs() []ref {
	agents := m.sc.Agents()
	refs := make([]ref, 0, len(agents))
	for i := range agents {
		a := agents[i]
		if m.matchQuery(a.Name, a.Tool, a.Description, a.Path) {
			refs = append(refs, ref{idx: i})
		}
	}
	return refs
}

func (m Model) currentRefs() []ref {
	switch m.activeTab {
	case TabTools:
		return m.filteredToolRefs()
	case TabMCPs:
		return m.filteredMCPRefs()
	case TabSkills:
		return m.filteredSkillRefs()
	case TabAgents:
		return m.filteredAgentRefs()
	case TabErrors:
		return m.filteredErrorRefs()
	case TabAudit:
		return m.filteredAuditRefs()
	default:
		return m.filteredSkillRefs()
	}
}

func (m Model) listLen() int {
	return len(m.currentRefs())
}

func (m *Model) setSelection(pos int) {
	n := m.listLen()
	switch {
	case n == 0:
		pos = 0
	case pos >= n:
		pos = n - 1
	case pos < 0:
		pos = 0
	}
	m.sel[m.activeTab] = pos
	m.clampScroll()
}

func (m *Model) move(delta int) {
	m.setSelection(m.sel[m.activeTab] + delta)
}

func (m *Model) clampSelections() {
	for tab := TabTools; tab < TabCount; tab++ {
		var refs []ref
		switch tab {
		case TabTools:
			refs = m.filteredToolRefs()
		case TabMCPs:
			refs = m.filteredMCPRefs()
		case TabSkills:
			refs = m.filteredSkillRefs()
		case TabAgents:
			refs = m.filteredAgentRefs()
		case TabErrors:
			refs = m.filteredErrorRefs()
		case TabAudit:
			refs = m.filteredAuditRefs()
		default:
			refs = m.filteredSkillRefs()
		}
		n := len(refs)
		switch {
		case n == 0:
			m.sel[tab] = 0
			m.scroll[tab] = 0
		case m.sel[tab] >= n:
			m.sel[tab] = n - 1
		case m.sel[tab] < 0:
			m.sel[tab] = 0
		}
	}
	m.clampScroll()
}

func (m Model) visibleItems() int {
	// Title line + table header consume 2 rows of the panel; the
	// rest is data. Sidebar mode shares the same panel height.
	n := m.panelRows() - 2
	if n < 1 {
		n = 1
	}
	if total := m.listLen(); n > total {
		n = total
	}
	return n
}

func (m *Model) clampScroll() {
	visible := m.visibleItems()
	tab := m.activeTab
	start := &m.scroll[tab]
	sel := m.sel[tab]
	if sel < *start {
		*start = sel
	}
	if sel >= *start+visible {
		*start = sel - visible + 1
	}
	if *start < 0 {
		*start = 0
	}
	n := m.listLen()
	if n <= visible {
		*start = 0
	} else if *start+visible > n {
		*start = n - visible
	}
}
