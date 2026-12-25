package app

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/ar4eve/toolkitbox/internal/config"
)

func auditFixtureModel(t *testing.T) Model {
	t.Helper()
	m := graftFull(newScannedModel(t, func(home string) {
		cursor := config.FindToolByName("cursor")
		writeFile(t, cursor.GetMCPServersPath(home),
			`{"mcpServers":{"gh":{"command":"bunx","args":["gh-mcp"],"env":{"TOKEN":"literal-token-value-123456"}}}}`)
		windsurf := config.FindToolByName("windsurf")
		writeFile(t, windsurf.GetMCPServersPath(home), `{"mcpServers": { broken json`)
	}))
	m.loading = false
	m.width, m.height = 140, 40
	return m
}

func TestAuditTabListsAndFiltersFindings(t *testing.T) {
	m := auditFixtureModel(t)
	kinds := map[string]bool{}
	for _, f := range m.auditFindings() {
		kinds[f.Kind] = true
	}
	for _, want := range []string{"scan_error", "drift", "secret"} {
		if !kinds[want] {
			t.Errorf("audit fixture missing %s finding: %+v", want, m.auditFindings())
		}
	}
	um, _ := m.Update(keyMsg("6"))
	m = um.(Model)
	if m.activeTab != TabAudit {
		t.Fatalf("6 should switch to Audit tab, got %d", m.activeTab)
	}
	out := m.View().Content
	for _, want := range []string{"Audit Findings", "secret", "drift"} {
		if !strings.Contains(out, want) {
			t.Errorf("Audit tab view missing %q:\n%s", want, out)
		}
	}
	// Detail pane carries remediation guidance.
	for i, f := range m.auditFindings() {
		if f.Kind != "secret" {
			continue
		}
		m.sel[TabAudit] = i
		detail := m.detailView()
		if !strings.Contains(detail, "${VAR}") {
			t.Errorf("secret detail should explain env refs:\n%s", detail)
		}
		break
	}
	// Filter narrows findings.
	m.searchQuery = "secret"
	refs := m.filteredAuditRefs()
	if len(refs) == 0 {
		t.Error("searching audit for 'secret' returned nothing")
	}
	if got := m.tabStateMeta(TabAudit, refs); strings.Contains(got, "drift") {
		t.Errorf("filtered audit meta should only count errors/warnings: %q", got)
	}
}

func TestAuditNarrowRowIncludesTarget(t *testing.T) {
	m := auditFixtureModel(t)
	m.width = 80
	var secretIdx int = -1
	for i, f := range m.auditFindings() {
		if f.Kind == "secret" {
			secretIdx = i
			break
		}
	}
	if secretIdx < 0 {
		t.Fatal("no secret finding in fixture")
	}
	row := m.auditCells(ref{idx: secretIdx}, false)
	if len(row) != 3 {
		t.Fatalf("narrow audit row should have 3 cells, got %d", len(row))
	}
	plain := lipgloss.Width(row[2])
	if plain == 0 || !strings.Contains(row[2], "cursor/gh") {
		t.Errorf("narrow row should include the target: %q", row[2])
	}
}

func TestHelpContentNeverExceedsViewport(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.loading = false
	for _, w := range []int{80, 100, 120, 140, 160} {
		m.width, m.height = w, 40
		text := m.helpText()
		limit := m.helpContentWidth()
		for i, ln := range strings.Split(text, "\n") {
			if got := lipgloss.Width(ln); got > limit {
				t.Errorf("help at width %d line %d is %d cells (limit %d): %q", w, i, got, limit, ln)
			}
		}
	}
}

func TestConfirmDialogFitsNarrowTerminal(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.loading = false
	m.width, m.height = 80, 24
	m.activeTab = TabMCPs
	m.setSelection(0)
	m.buildPending()
	if m.pending.kind == confirmNone {
		t.Fatal("expected pending toggle")
	}
	m.openConfirm()
	out := m.confirmView()
	for i, ln := range strings.Split(out, "\n") {
		if got := lipgloss.Width(ln); got > 80 {
			t.Errorf("confirm line %d is %d cells at 80-wide: %q", i, got, ln)
		}
	}
	if !strings.Contains(out, "Disable MCP server") {
		t.Errorf("confirm should carry the pending label:\n%s", out)
	}
}

func TestToolDetailReportsDriftCount(t *testing.T) {
	m := auditFixtureModel(t)
	var claudeIdx int = -1
	for i, tool := range m.sc.Tools() {
		if tool.Name == "claude" {
			claudeIdx = i
			break
		}
	}
	if claudeIdx < 0 {
		t.Fatal("claude tool missing")
	}
	lines := strings.Join(detailTool(m, claudeIdx, 80), "\n")
	if !strings.Contains(lines, "1 drift") {
		t.Errorf("tool detail should count per-tool drift copies:\n%s", lines)
	}
}

func TestErrorRowShowsMessageBeforePath(t *testing.T) {
	m := auditFixtureModel(t)
	refs := m.filteredErrorRefs()
	if len(refs) == 0 {
		t.Fatal("expected scan error in fixture")
	}
	row := m.errorCells(refs[0], false)
	if !strings.Contains(row[1], "invalid character") {
		t.Errorf("error row should lead with the error message: %q", row[1])
	}
}
