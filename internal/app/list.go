package app

import "strings"

func (m Model) matchQuery(candidates ...string) bool {
	q := strings.ToLower(m.searchQuery)
	if q == "" {
		return true
	}
	for _, candidate := range candidates {
		if strings.Contains(strings.ToLower(candidate), q) {
			return true
		}
	}
	return false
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
		if m.matchQuery(s.Name, s.Tool, s.Command) {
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
		if m.matchQuery(s.Name, s.Tool, s.Description) {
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
	for tab := TabTools; tab <= TabSkills; tab++ {
		var refs []ref
		switch tab {
		case TabTools:
			refs = m.filteredToolRefs()
		case TabMCPs:
			refs = m.filteredMCPRefs()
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

func (m Model) itemHeight() int {
	switch m.activeTab {
	case TabMCPs:
		return 1
	default:
		return 2
	}
}

func (m Model) visibleItems() int {
	budget := m.contentBudget()
	if budget < 1 {
		budget = 1
	}
	maxItems := budget / m.itemHeight()
	if maxItems < 1 {
		maxItems = 1
	}
	n := m.listLen()
	if maxItems > n {
		maxItems = n
	}
	return maxItems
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
