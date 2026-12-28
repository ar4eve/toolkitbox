package app

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/table"
	"github.com/ar4eve/toolkitbox/internal/audit"
	"github.com/ar4eve/toolkitbox/internal/capabilities"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
	"github.com/ar4eve/toolkitbox/internal/secrets"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

// auditMemo caches derived per-snapshot render data; keyed by scanner
// revision so toggles/syncs/health probes invalidate automatically.
type auditMemo struct {
	sc        *scanner.Scanner
	rev       int
	valid     bool
	report    audit.Report
	secretRev int
	secret    map[string]bool
}

// auditReport builds the read-only hygiene report shown on the Audit tab.
// Health probing stays opt-in via the CLI (`audit --health`) and the TUI
// uses cached H / ctrl+h results; renders never execute commands.
func (m Model) auditReport() audit.Report {
	if m.sc == nil {
		return audit.Report{}
	}
	rev := m.sc.Revision()
	var rep audit.Report
	if m.auditMemo != nil && m.auditMemo.valid && m.auditMemo.sc == m.sc && m.auditMemo.rev == rev {
		rep = m.auditMemo.report
	} else {
		// CachedProbe returns status "" for unchecked servers, which Build
		// skips, so health and tool-budget findings appear only after H /
		// ctrl+h without re-running commands on every render. Canonical
		// servers are included so literal secrets in canonical.json are
		// caught before they sync to every client.
		rep = audit.Build(m.sc.Snapshot(), audit.Options{
			Home:          m.sc.Home(),
			ProjectRoot:   m.sc.ProjectRoot(),
			Health:        true,
			Probe:         m.sc.CachedProbe,
			Canonical:     m.sc.CanonicalServers(),
			CanonicalPath: m.sc.CanonicalPath(),
		})
		if m.auditMemo != nil {
			m.auditMemo.sc = m.sc
			m.auditMemo.rev = rev
			m.auditMemo.report = rep
			m.auditMemo.valid = true
		}
	}
	if len(m.regressions) > 0 {
		findings := append([]audit.Finding(nil), rep.Findings...)
		findings = append(findings, m.regressions...)
		rep.Findings = findings
		rep.Summary.Regressions = len(m.regressions)
	}
	return rep
}

func (m Model) auditFindings() []audit.Finding {
	return m.auditReport().Findings
}

func (m Model) filteredAuditRefs() []ref {
	findings := m.auditFindings()
	refs := make([]ref, 0, len(findings))
	for i, f := range findings {
		if m.matchQuery(f.Severity, f.Kind, f.Tool, f.Name, f.Key, f.Message, f.Path, auditTarget(f)) {
			refs = append(refs, ref{idx: i})
		}
	}
	return refs
}

func (m Model) auditSecretCount() int {
	n := 0
	for _, f := range m.auditFindings() {
		if f.Kind == "secret" {
			n++
		}
	}
	return n
}

func (m Model) auditCounts() (errors, warnings, infos int) {
	for _, f := range m.auditFindings() {
		switch f.Severity {
		case "error":
			errors++
		case "warning":
			warnings++
		default:
			infos++
		}
	}
	return
}

func (m Model) auditSummary() string {
	errs, warns, infos := m.auditCounts()
	total := errs + warns + infos
	if total == 0 {
		return "no findings"
	}
	parts := []string{fmt.Sprintf("%d finding%s", total, plural(total))}
	if errs > 0 {
		parts = append(parts, fmt.Sprintf("%d error%s", errs, plural(errs)))
	}
	if warns > 0 {
		parts = append(parts, fmt.Sprintf("%d warning%s", warns, plural(warns)))
	}
	if infos > 0 {
		parts = append(parts, fmt.Sprintf("%d info", infos))
	}
	return strings.Join(parts, " · ")
}

func auditTarget(f audit.Finding) string {
	target := f.Tool
	if f.Name != "" {
		if target != "" {
			target += "/"
		}
		target += f.Name
	}
	if f.Key != "" {
		if target != "" {
			target += " "
		}
		target += "(" + f.Key + ")"
	}
	if target == "" {
		target = "-"
	}
	return target
}

// serverHasSecret reports whether any credential field on a server looks
// like a plaintext secret (values stay masked; only the flag is shown).
func serverHasSecret(s config.MCPServer) bool {
	for k, v := range s.Env {
		if secrets.LooksLikeSecret(k, v) {
			return true
		}
	}
	for k, v := range s.Headers {
		if secrets.LooksLikeSecret(k, v) {
			return true
		}
	}
	return len(secrets.ScanArgs(s.Args)) > 0 || len(secrets.ScanURL(s.URL)) > 0
}

// serverHasSecret is the memoized per-render variant used by tables and
// detail panes so large snapshots do not rescan secrets every frame.
func (m Model) serverHasSecret(s config.MCPServer) bool {
	if m.auditMemo == nil || m.sc == nil {
		return serverHasSecret(s)
	}
	rev := m.sc.Revision()
	if m.auditMemo.secretRev != rev || m.auditMemo.sc != m.sc || m.auditMemo.secret == nil {
		m.auditMemo.secret = map[string]bool{}
		m.auditMemo.secretRev = rev
		m.auditMemo.sc = m.sc
	}
	key := s.Key()
	if v, ok := m.auditMemo.secret[key]; ok {
		return v
	}
	v := serverHasSecret(s)
	m.auditMemo.secret[key] = v
	return v
}

func auditRemediation(f audit.Finding) string {
	switch f.Kind {
	case "scan_error":
		return "Fix the config file (Errors tab, e opens $EDITOR), then press r to rescan."
	case "drift":
		return "Press enter to inspect copies, c adopts the selected definition into canonical.json, then S previews sync."
	case "secret":
		return "Press v to replace the literal with ${VAR} (canonical or this client config, always previewed and undoable); export the variable and rotate the credential."
	case "health":
		return "Press H on the MCPs tab to re-probe; check the command, URL, network, and server logs."
	case "health_regression":
		return "Run toolkitbox audit --health or press H to confirm; check recent server or config changes."
	case "auth_required":
		return "Complete the OAuth browser sign-in in the client itself; toolkitbox cannot finish that flow."
	case "tool_budget":
		return "Disable unneeded servers (MCPs tab, space/x/a) or trim tools with f (allow/deny filter), then re-run ctrl+h."
	case "skill_duplicate", "agent_duplicate":
		return "Keep one canonical copy, remove stale duplicates, then press r to rescan."
	case "skill_invalid", "agent_invalid":
		return "Open the file in $EDITOR and add valid YAML frontmatter (--- name/description ---), then press r."
	default:
		return "Review the finding in toolkitbox audit --json for details."
	}
}

func (m Model) auditCells(r ref, selected bool) table.Row {
	findings := m.auditFindings()
	if r.idx < 0 || r.idx >= len(findings) {
		return table.Row{"", "", "", ""}
	}
	f := findings[r.idx]
	sev := strings.ToUpper(f.Severity)
	if !selected {
		switch f.Severity {
		case "error":
			sev = styles.StatusErr.Render(sev)
		case "warning":
			sev = styles.StatusWarn.Render(sev)
		default:
			sev = styles.PanelMeta.Render(sev)
		}
	}
	kind := f.Kind
	target := auditTarget(f)
	detail := f.Message
	if !selected {
		kind = styles.RowDetail.Render(kind)
		target = styles.DialogContent.Render(target)
		detail = styles.RowDetail.Render(detail)
	}
	if m.innerWidth() < 100 {
		// Narrow list: fold the target into the detail column so drift and
		// secret rows are identifiable without opening the details pane.
		combined := target + " · " + f.Message
		if selected {
			return table.Row{sev, kind, combined}
		}
		return table.Row{sev, styles.RowDetail.Render(kind), styles.RowDetail.Render(combined)}
	}
	return table.Row{sev, kind, target, detail}
}

func detailAudit(m Model, idx, w int) []string {
	findings := m.auditFindings()
	if idx < 0 || idx >= len(findings) {
		return []string{"Nothing selected"}
	}
	f := findings[idx]
	title := strings.ToUpper(f.Severity[:1]) + f.Severity[1:] + " · " + f.Kind
	lines := []string{titleLine(title, auditTarget(f), w)}
	lines = append(lines, kv("Severity", f.Severity, w)...)
	lines = append(lines, kv("Kind", f.Kind, w)...)
	if f.Tool != "" || f.Name != "" {
		lines = append(lines, kv("Target", auditTarget(f), w)...)
	}
	if f.Key != "" {
		lines = append(lines, kv("Key", f.Key, w)...)
	}
	if f.Path != "" {
		lines = append(lines, kv("Path", displayPath(m.sc.Home(), f.Path), w)...)
	}
	lines = append(lines, kv("Finding", f.Message, w)...)
	lines = append(lines, kv("Fix", auditRemediation(f), w)...)
	if f.Tool != "" && f.Name != "" {
		for _, srv := range m.sc.MCPServers() {
			if srv.Tool != f.Tool || srv.Name != f.Name {
				continue
			}
			cap := capabilities.Analyze(srv)
			if len(cap.Capabilities) > 0 {
				lines = append(lines, kv("Capabilities", strings.Join(cap.Capabilities, " · "), w)...)
			}
			if len(cap.PathRefs) > 0 {
				lines = append(lines, kv("Paths referenced", strings.Join(cap.PathRefs, ", "), w)...)
			}
			for _, warning := range cap.Warnings {
				lines = append(lines, kv("Capability note", warning, w)...)
			}
			break
		}
	}
	if f.Kind == "secret" {
		lines = append(lines, kv("Action", "v replaces a literal env/header in "+m.secretFixScope(f)+" with ${VAR}", w)...)
	}
	if f.Kind == "drift" {
		lines = append(lines, kv("Action", "enter shows copies; c on MCPs adopts one into canonical.json", w)...)
	}
	lines = append(lines, kv("Open", "enter jumps to the matching tab (esc clears the filter)", w)...)
	return lines
}
