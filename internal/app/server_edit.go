package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

var serverFieldNames = []string{
	"Name",
	"Command (stdio)",
	"Args (space separated, or JSON array)",
	"URL (remote)",
	"Env (KEY=VALUE, ... or JSON object)",
	"Headers (Key: Value, ... or JSON object)",
	"Allow tools (comma separated)",
	"Deny tools (comma separated)",
}

func (m *Model) addServerField(value, placeholder string) {
	in := textinput.New()
	in.Prompt = "› "
	in.Placeholder = placeholder
	in.SetStyles(searchFieldStyles())
	in.SetValue(value)
	in.SetWidth(overlayBodyWidth(*m) - 4)
	m.serverFields = append(m.serverFields, in)
}

func formatStringMap(vals map[string]string, sep string) string {
	if len(vals) == 0 {
		return ""
	}
	keys := make([]string, 0, len(vals))
	for k := range vals {
		keys = append(keys, k)
	}
	// stable order
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[j] < keys[i] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+sep+vals[k])
	}
	return strings.Join(parts, ", ")
}

func (m *Model) openServerEditor(original string, srv config.MCPServer) {
	m.serverFields = nil
	m.serverFieldLabels = serverFieldNames
	m.serverEditFocus = 0
	m.serverEditOriginal = original
	m.serverEditErr = ""
	m.addServerField(srv.Name, "github")
	m.addServerField(srv.Command, "npx")
	m.addServerField(strings.Join(srv.Args, " "), "-y @modelcontextprotocol/server-github")
	m.addServerField(srv.URL, "https://example.com/mcp")
	m.addServerField(formatStringMap(srv.Env, "="), "GITHUB_TOKEN=${GITHUB_TOKEN}")
	m.addServerField(formatStringMap(srv.Headers, ": "), "Authorization: Bearer ${TOKEN}")
	m.addServerField(strings.Join(srv.Tools, ", "), "get_issue, search_repos")
	m.addServerField(strings.Join(srv.ExcludeTools, ", "), "delete_repo")
	m.serverFields[0].Focus()
	m.openOverlay(overlayServerEdit)
}

func (m *Model) openNewServer() {
	if m.sc == nil {
		return
	}
	m.openServerEditor("", config.MCPServer{})
}

func (m *Model) openEditServer() {
	if m.sc == nil {
		return
	}
	if m.activeTab != TabMCPs {
		m.statusMsg = "Edit server: switch to MCPs (m) first"
		return
	}
	refs := m.filteredMCPRefs()
	if len(refs) == 0 || m.sel[TabMCPs] >= len(refs) {
		m.statusMsg = "No MCP server selected"
		return
	}
	srv := m.sc.MCPServers()[refs[m.sel[TabMCPs]].idx]
	base := srv
	if cs, err := m.sc.CanonicalServer(srv.Name); err == nil && cs != nil {
		base = *cs
		if base.Tool == "" {
			base.Tool = srv.Tool
		}
	}
	m.openServerEditor(srv.Name, base)
}

func shellSplit(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if strings.HasPrefix(raw, "[") {
		var arr []string
		if err := json.Unmarshal([]byte(raw), &arr); err == nil {
			return arr
		}
	}
	var out []string
	var cur strings.Builder
	var quote rune
	escaped := false
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for _, r := range raw {
		if escaped {
			cur.WriteRune(r)
			escaped = false
			continue
		}
		switch {
		case r == '\\' && quote != '\'':
			escaped = true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
		case unicode.IsSpace(r):
			flush()
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return out
}

func parseStringMapField(raw, kvSep string) map[string]string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if strings.HasPrefix(raw, "{") {
		var obj map[string]string
		if err := json.Unmarshal([]byte(raw), &obj); err == nil {
			if len(obj) == 0 {
				return nil
			}
			return obj
		}
	}
	out := map[string]string{}
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' || r == '\n' })
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		idx := strings.Index(p, kvSep)
		if idx <= 0 {
			continue
		}
		k := strings.TrimSpace(p[:idx])
		v := strings.TrimSpace(p[idx+len(kvSep):])
		if k != "" {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (m *Model) saveServerEditor() {
	if len(m.serverFields) < len(serverFieldNames) {
		return
	}
	vals := make([]string, len(m.serverFields))
	for i, f := range m.serverFields {
		vals[i] = strings.TrimSpace(f.Value())
	}
	name := vals[0]
	srv := config.MCPServer{
		Name:         name,
		Command:      vals[1],
		Args:         shellSplit(vals[2]),
		URL:          vals[3],
		Env:          parseStringMapField(vals[4], "="),
		Headers:      parseStringMapField(vals[5], ":"),
		Tools:        splitToolList(vals[6]),
		ExcludeTools: splitToolList(vals[7]),
		Enabled:      true,
	}
	if err := m.sc.SaveCanonicalServer(name, srv); err != nil {
		m.serverEditErr = err.Error()
		return
	}
	if m.serverEditOriginal != "" && m.serverEditOriginal != name {
		_ = m.sc.DeleteCanonicalServer(m.serverEditOriginal)
	}
	scope := m.sc.CanonicalScope()
	m.closeTopOverlay()
	m.statusMsg = fmt.Sprintf("Saved %s in %s canonical.json · S previews sync", name, scope)
}

func (m Model) serverEditKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	n := len(m.serverFields)
	if n == 0 {
		return m, nil
	}
	switch key {
	case "tab", "down":
		m.serverFields[m.serverEditFocus].Blur()
		m.serverEditFocus = (m.serverEditFocus + 1) % n
		m.serverFields[m.serverEditFocus].Focus()
		return m, nil
	case "shift+tab", "up":
		m.serverFields[m.serverEditFocus].Blur()
		m.serverEditFocus = (m.serverEditFocus - 1 + n) % n
		m.serverFields[m.serverEditFocus].Focus()
		return m, nil
	case "enter":
		m.saveServerEditor()
		return m, nil
	}
	var cmd tea.Cmd
	m.serverFields[m.serverEditFocus], cmd = m.serverFields[m.serverEditFocus].Update(msg)
	return m, cmd
}

func (m Model) serverEditView() string {
	bodyW := overlayBodyWidth(m)
	title := "New canonical server"
	if m.serverEditOriginal != "" {
		title = "Edit canonical server — " + m.serverEditOriginal
	}
	lines := []string{
		styles.DialogTitle.Render(truncatePlain(title, bodyW)),
		styles.PanelMeta.Render(truncatePlain("writes "+m.sc.CanonicalScope()+" canonical.json · client configs change on S sync", bodyW)),
		"",
	}
	for i, f := range m.serverFields {
		label := ""
		if i < len(m.serverFieldLabels) {
			label = m.serverFieldLabels[i]
		}
		marker := "  "
		if i == m.serverEditFocus {
			marker = "› "
		}
		lines = append(lines, styles.PanelMeta.Render(truncatePlain(marker+label, bodyW)))
		view := f.View()
		if i == m.serverEditFocus {
			view = styles.DialogContent.Render(view)
		}
		lines = append(lines, truncatePlain(view, bodyW))
	}
	if m.serverEditErr != "" {
		lines = append(lines, "", styles.StatusErr.Render(truncatePlain("✘ "+m.serverEditErr, bodyW)))
	}
	lines = append(lines, "",
		styles.PanelMeta.Render(truncatePlain("Use ${VAR} for credentials; literal secrets are flagged by Audit.", bodyW)),
		styles.EmptyHint.Render(truncatePlain("tab/↑↓ switch field · enter saves to canonical.json · esc cancels", bodyW)))
	return styles.DialogBox.Render(strings.Join(lines, "\n"))
}

// requestServerDelete removes the selected server from canonical.json only.
func (m *Model) requestServerDelete() {
	if m.sc == nil {
		return
	}
	if m.activeTab != TabMCPs {
		m.statusMsg = "Remove server: switch to MCPs (m) first"
		return
	}
	refs := m.filteredMCPRefs()
	if len(refs) == 0 || m.sel[TabMCPs] >= len(refs) {
		m.statusMsg = "No MCP server selected"
		return
	}
	srv := m.sc.MCPServers()[refs[m.sel[TabMCPs]].idx]
	if _, err := m.sc.CanonicalServer(srv.Name); err != nil {
		m.statusMsg = srv.Name + " is not in canonical.json"
		return
	}
	m.pending = pendingAction{
		kind:       confirmServerDelete,
		serverName: srv.Name,
		label:      "Remove " + srv.Name + " from canonical.json?",
		desc:       "canonical only; client configs are unchanged · y yes · n no · esc cancel",
	}
	m.openOverlay(overlayConfirm)
}

// requestAdoptCanonical copies the selected client definition into
// canonical.json (backed up and undoable).
func (m *Model) requestAdoptCanonical() {
	if m.sc == nil {
		return
	}
	if m.activeTab != TabMCPs {
		m.statusMsg = "Adopt definition: switch to MCPs (m) first"
		return
	}
	refs := m.filteredMCPRefs()
	if len(refs) == 0 || m.sel[TabMCPs] >= len(refs) {
		m.statusMsg = "No MCP server selected"
		return
	}
	srv := m.sc.MCPServers()[refs[m.sel[TabMCPs]].idx]
	if err := m.sc.AdoptServerDefinition(srv); err != nil {
		m.errorMsg = "Adopt failed: " + err.Error()
		return
	}
	m.statusMsg = fmt.Sprintf("Adopted %s from %s into %s canonical.json · S previews sync", srv.Name, srv.Tool, m.sc.CanonicalScope())
}

// requestSecretFix opens the secret sanitize flow for the selected Audit
// secret finding (env/headers in canonical.json only, always previewed).
func (m *Model) requestSecretFix() {
	if m.sc == nil {
		return
	}
	if m.activeTab != TabAudit {
		m.statusMsg = "Fix secret: open the Audit tab (6) and select a secret finding"
		return
	}
	refs := m.filteredAuditRefs()
	if len(refs) == 0 || m.sel[TabAudit] >= len(refs) {
		m.statusMsg = "No audit finding selected"
		return
	}
	findings := m.auditFindings()
	r := refs[m.sel[TabAudit]]
	if r.idx < 0 || r.idx >= len(findings) {
		return
	}
	f := findings[r.idx]
	if f.Kind != "secret" {
		m.statusMsg = "Select a secret finding to replace its literal"
		return
	}
	source := ""
	switch {
	case strings.Contains(f.Message, "credential in env "):
		source = "env"
	case strings.Contains(f.Message, "credential in headers "):
		source = "headers"
	default:
		m.statusMsg = "Only env/header literals can be replaced automatically; edit args/url in $EDITOR"
		return
	}
	envVar := deriveEnvName(f.Key)
	if f.Tool == "canonical" {
		// No change of server name.
	} else if _, err := m.sc.CanonicalServer(f.Name); err != nil {
		m.statusMsg = "Server " + f.Name + " is not in canonical.json; adopt or edit it first"
		return
	}
	m.pending = pendingAction{
		kind:         confirmSecretFix,
		serverName:   f.Name,
		secretSource: source,
		secretKey:    f.Key,
		envVar:       envVar,
		label:        fmt.Sprintf("Replace literal %s in canonical.json server %s with ${%s}?", f.Key, f.Name, envVar),
		desc:         "writes canonical.json only (backed up, undoable) · export " + envVar + ", then S syncs · y yes · n no · esc cancel",
	}
	m.openOverlay(overlayConfirm)
}

func deriveEnvName(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return "SECRET"
	}
	var b strings.Builder
	for _, r := range strings.ToUpper(key) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	name := strings.Trim(b.String(), "_")
	if name == "" {
		name = "SECRET"
	}
	if name[0] >= '0' && name[0] <= '9' {
		name = "SECRET_" + name
	}
	return name
}
