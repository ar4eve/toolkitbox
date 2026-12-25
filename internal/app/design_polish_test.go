package app

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

// overlayBuilders returns every modal state at the requested size. The
// contract: a modal never exceeds the terminal height or width; on short
// terminals its content scrolls/windows instead of clipping the frame.
func overlayBuilders() map[string]func(t *testing.T, w, h int) Model {
	makeBase := func(t *testing.T, w, h int) Model {
		m := graftFull(newScannedModel(t, nil))
		m.loading = false
		m.width, m.height = w, h
		return m
	}
	return map[string]func(t *testing.T, w, h int) Model{
		"server_editor": func(t *testing.T, w, h int) Model {
			m := makeBase(t, w, h)
			m.activeTab = TabMCPs
			m.openNewServer()
			for i, s := range []string{"github", "npx", "-y @modelcontextprotocol/server-github", "", "TOKEN=${TOKEN}", "", "read", "write"} {
				m.serverFields[i].SetValue(s)
			}
			return m
		},
		"install_picker": func(t *testing.T, w, h int) Model {
			m := makeBase(t, w, h)
			m.installItem = scanner.MarketplaceItem{Name: "git-commit", Source: "owner/repo", SkillID: "git-commit"}
			m.installAgents = map[string]bool{"claude-code": true, "cursor": true}
			m.installSel = 15
			m.showInstall = true
			return m
		},
		"presets": func(t *testing.T, w, h int) Model {
			m := makeBase(t, w, h)
			m.activeTab = TabMCPs
			m.openPresets()
			return m
		},
		"sync_preview": func(t *testing.T, w, h int) Model {
			m := canonicalFixtureModel(t)
			m.loading = false
			m.width, m.height = w, h
			m.activeTab = TabMCPs
			m.syncDryRun()
			return m
		},
		"profiles": func(t *testing.T, w, h int) Model {
			m := makeBase(t, w, h)
			m.showProfiles = true
			return m
		},
		"help": func(t *testing.T, w, h int) Model {
			m := makeBase(t, w, h)
			m.openHelp()
			return m
		},
		"log": func(t *testing.T, w, h int) Model {
			m := makeBase(t, w, h)
			m.showLog = true
			return m
		},
	}
}

func TestOverlaysFitTerminal(t *testing.T) {
	sizes := [][2]int{{80, 24}, {100, 30}, {130, 34}, {160, 45}}
	for name, build := range overlayBuilders() {
		for _, size := range sizes {
			w, h := size[0], size[1]
			m := build(t, w, h)
			out := m.View().Content
			lines := strings.Split(out, "\n")
			if len(lines) > h {
				t.Errorf("%s at %dx%d: %d lines exceeds height", name, w, h, len(lines))
			}
			for i, ln := range lines {
				if got := lipgloss.Width(ln); got > w {
					t.Errorf("%s at %dx%d line %d: width %d exceeds %d: %q", name, w, h, i, got, w, ln)
				}
			}
		}
	}
}

func TestSidebarChromeAndContextualHints(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.loading = false
	m.width, m.height = 140, 40
	m.activeTab = TabMCPs
	out := m.View().Content
	// The sidebar replaces the old context line; no duplicate section header.
	if strings.Contains(out, "MCPs  ·  2 on") {
		t.Errorf("sidebar layout should not repeat a context line:\n%s", out)
	}
	if !strings.Contains(out, "x mark · a apply") {
		t.Errorf("MCP sidebar hint missing:\n%s", out)
	}
	m.activeTab = TabSkills
	out = m.View().Content
	if !strings.Contains(out, "B browse · S sync") || strings.Contains(out, "x mark · a apply") {
		t.Errorf("skills sidebar hints should be contextual:\n%s", out)
	}
}
