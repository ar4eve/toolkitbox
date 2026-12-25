package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/ar4eve/toolkitbox/internal/audit"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
	"github.com/ar4eve/toolkitbox/internal/ui/styles"
)

var serverFieldNames = []string{
	"Name",
	"Command",
	"Args",
	"URL",
	"Env",
	"Headers",
	"Allow tools",
	"Deny tools",
}

func (m *Model) addServerField(value, placeholder string) {
	in := textinput.New()
	in.Prompt = "  "
	in.Placeholder = placeholder
	in.SetStyles(searchFieldStyles())
	in.SetValue(value)
	in.SetWidth(serverFieldInputWidth(*m))
	m.serverFields = append(m.serverFields, in)
}

func serverFieldInputWidth(m Model) int {
	// marker(2) + label(11) + gap(2) + textinput prompt(2) = 17 cells
	w := overlayBodyWidth(m) - 19
	if w < 14 {
		w = 14
	}
	return w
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
	m.serverTestResult = ""
	m.serverTestPending = false
	m.addServerField(srv.Name, "github")
	m.addServerField(srv.Command, "npx")
	m.addServerField(strings.Join(srv.Args, " "), "space-separated or JSON array")
	m.addServerField(srv.URL, "https://example.com/mcp")
	m.addServerField(formatStringMap(srv.Env, "="), "KEY=VALUE or JSON")
	m.addServerField(formatStringMap(srv.Headers, ": "), "Key: Value or JSON")
	m.addServerField(strings.Join(srv.Tools, ", "), "comma separated, blank = all")
	m.addServerField(strings.Join(srv.ExcludeTools, ", "), "comma separated")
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

func (m *Model) buildServerFromFields() (config.MCPServer, error) {
	if len(m.serverFields) < len(serverFieldNames) {
		return config.MCPServer{}, fmt.Errorf("editor fields unavailable")
	}
	vals := make([]string, len(m.serverFields))
	for i, f := range m.serverFields {
		vals[i] = strings.TrimSpace(f.Value())
	}
	srv := config.MCPServer{
		Name:         vals[0],
		Command:      vals[1],
		Args:         shellSplit(vals[2]),
		URL:          vals[3],
		Env:          parseStringMapField(vals[4], "="),
		Headers:      parseStringMapField(vals[5], ":"),
		Tools:        splitToolList(vals[6]),
		ExcludeTools: splitToolList(vals[7]),
		Enabled:      true,
	}
	if !validEditorName(srv.Name) {
		return srv, fmt.Errorf("server name is required (no spaces or slashes)")
	}
	if srv.Command == "" && srv.URL == "" {
		return srv, fmt.Errorf("server needs a command or URL")
	}
	return srv, nil
}

func validEditorName(name string) bool {
	if name == "" || len(name) > 80 {
		return false
	}
	for _, r := range name {
		if r <= ' ' || r == '/' || r == '\\' {
			return false
		}
	}
	return true
}

func (m *Model) saveServerEditor() {
	srv, err := m.buildServerFromFields()
	if err != nil {
		m.serverEditErr = err.Error()
		return
	}
	name := srv.Name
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
	case "ctrl+t":
		srv, err := m.buildServerFromFields()
		if err != nil {
			m.serverEditErr = err.Error()
			return m, nil
		}
		m.serverTestPending = true
		m.serverTestResult = ""
		m.serverEditErr = ""
		srv.Tool = "editor"
		return m, func() tea.Msg {
			return serverEditTestMsg{tool: srv.Tool, res: scanner.ProbeServerDetailed(srv)}
		}
	}
	var cmd tea.Cmd
	m.serverFields[m.serverEditFocus], cmd = m.serverFields[m.serverEditFocus].Update(msg)
	return m, cmd
}

func (m Model) serverEditView() string {
	bodyW := overlayBodyWidth(m)
	title := "New canonical server"
	if m.serverEditOriginal != "" {
		title = "Edit server · " + m.serverEditOriginal
	}
	lines := []string{
		styles.DialogTitle.Render(truncatePlain(title, bodyW)),
		styles.PanelMeta.Render(truncatePlain("saves to "+m.sc.CanonicalScope()+" canonical.json · clients update on S sync", bodyW)),
		"",
	}
	for i, f := range m.serverFields {
		label := ""
		if i < len(m.serverFieldLabels) {
			label = m.serverFieldLabels[i]
		}
		field := f
		field.SetWidth(serverFieldInputWidth(m))
		marker := "  "
		labelStyled := styles.PanelMeta.Render(padRight(label, 11))
		if i == m.serverEditFocus {
			marker = styles.FooterKey.Render("› ")
			labelStyled = styles.DialogContent.Render(padRight(label, 11))
		}
		view := field.View()
		if i == m.serverEditFocus {
			view = styles.DialogContent.Render(view)
		}
		lines = append(lines, marker+labelStyled+"  "+view)
	}
	if m.serverEditErr != "" {
		lines = append(lines, "", styles.StatusErr.Render(truncatePlain("✘ "+m.serverEditErr, bodyW)))
	}
	if note := m.serverDuplicateNote(); note != "" {
		lines = append(lines, "", styles.StatusWarn.Render(truncatePlain("! "+note, bodyW)))
	}
	if m.serverTestPending {
		lines = append(lines, "", styles.PanelMeta.Render("Testing connection (runs command / HTTP)…"))
	} else if m.serverTestResult != "" {
		lines = append(lines, "", styles.PanelMeta.Render(truncatePlain("Test: "+m.serverTestResult, bodyW)))
	}
	lines = append(lines, "")
	for _, ln := range wrapText("Use ${VAR} for credentials; literal secrets are flagged by Audit. Args accept a space-separated list or JSON array; env and headers accept KEY=VALUE lists or JSON objects.", bodyW) {
		lines = append(lines, styles.PanelMeta.Render(ln))
	}
	for _, ln := range wrapText("tab/↑↓ field · enter saves · ctrl+t test · esc cancels · I imports JSON from the MCPs tab", bodyW) {
		lines = append(lines, styles.EmptyHint.Render(ln))
	}
	return styles.DialogBox.Render(strings.Join(lines, "\n"))
}

func (m Model) serverDuplicateNote() string {
	if len(m.serverFields) == 0 {
		return ""
	}
	name := strings.TrimSpace(m.serverFields[0].Value())
	if name == "" {
		return ""
	}
	var parts []string
	if _, err := m.sc.CanonicalServer(name); err == nil {
		if name == m.serverEditOriginal {
			parts = append(parts, "updates existing canonical entry")
		} else {
			parts = append(parts, "replaces existing canonical entry")
		}
	}
	copies := 0
	for _, s := range m.sc.MCPServers() {
		if s.Name == name {
			copies++
		}
	}
	if copies > 0 {
		parts = append(parts, fmt.Sprintf("exists in %d client cop%s (S sync updates them)", copies, pluralS(copies)))
	}
	return strings.Join(parts, " · ")
}

func pluralS(n int) string {
	if n == 1 {
		return "y"
	}
	return "ies"
}

// --- server JSON import overlay ---

func (m *Model) ensureServerImportInput() {
	if m.serverImportInit {
		return
	}
	in := textinput.New()
	in.Prompt = "› "
	in.Placeholder = `{"mcpServers":{"name":{"command":"npx"}}}`
	in.SetStyles(searchFieldStyles())
	m.serverImportInput = in
	m.serverImportInit = true
}

func (m *Model) openServerImport() {
	if m.sc == nil {
		return
	}
	m.ensureServerImportInput()
	m.serverImportInput.SetValue("")
	m.serverImportInput.SetWidth(overlayBodyWidth(*m) - 4)
	m.serverImportInput.Focus()
	m.serverImportErr = ""
	m.openOverlay(overlayServerImport)
}

func parseImportedServer(raw string) (string, config.MCPServer, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", config.MCPServer{}, fmt.Errorf("paste a server JSON object first")
	}
	var root map[string]any
	if err := json.Unmarshal([]byte(raw), &root); err != nil {
		return "", config.MCPServer{}, fmt.Errorf("invalid JSON: %v", err)
	}
	// Unwrap common root shapes: {"mcpServers": {"name": {...}}}, mcp/servers.
	for _, k := range []string{"mcpServers", "mcp_servers", "mcp", "servers"} {
		if inner, ok := root[k].(map[string]any); ok {
			if nested, ok := inner["servers"].(map[string]any); ok {
				inner = nested
			}
			if name, fields, ok := firstImportedEntry(inner); ok {
				srv := scanner.ParseServerEntry(fields, name, "claude")
				if srv.Command == "" && srv.URL == "" {
					return "", config.MCPServer{}, fmt.Errorf("server %q has no command or URL", name)
				}
				return name, srv, nil
			}
		}
	}
	if _, _, ok := firstImportedEntry(root); ok {
		name, fields, _ := firstImportedEntry(root)
		srv := scanner.ParseServerEntry(fields, name, "claude")
		if srv.Command == "" && srv.URL == "" {
			return "", config.MCPServer{}, fmt.Errorf("server %q has no command or URL", name)
		}
		return name, srv, nil
	}
	// Single server object: {"command": "npx", ...}.
	for _, k := range []string{"command", "cmd", "url", "serverUrl", "httpUrl"} {
		if _, ok := root[k]; ok {
			name, _ := root["name"].(string)
			if name == "" {
				name = "imported"
			}
			srv := scanner.ParseServerEntry(root, name, "claude")
			if srv.Command == "" && srv.URL == "" {
				return "", config.MCPServer{}, fmt.Errorf("server has no command or URL")
			}
			return name, srv, nil
		}
	}
	return "", config.MCPServer{}, fmt.Errorf("could not find a server definition in the JSON")
}

func firstImportedEntry(m map[string]any) (string, map[string]any, bool) {
	if len(m) == 0 {
		return "", nil, false
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[j] < keys[i] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	for _, k := range keys {
		fields, ok := m[k].(map[string]any)
		if !ok {
			continue
		}
		looks := false
		for _, f := range []string{"command", "cmd", "url", "serverUrl", "httpUrl", "args", "env", "headers"} {
			if _, exists := fields[f]; exists {
				looks = true
				break
			}
		}
		if looks {
			if n, _ := fields["name"].(string); n != "" {
				return n, fields, true
			}
			return k, fields, true
		}
	}
	return "", nil, false
}

func (m Model) serverImportKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		name, srv, err := parseImportedServer(m.serverImportInput.Value())
		if err != nil {
			m.serverImportErr = err.Error()
			return m, nil
		}
		m.closeTopOverlay()
		m.openServerEditor("", srv)
		m.statusMsg = "Imported " + name + " · review fields and press enter to save to canonical.json"
		return m, nil
	}
	var cmd tea.Cmd
	m.serverImportInput, cmd = m.serverImportInput.Update(msg)
	return m, cmd
}

func (m Model) serverImportView() string {
	bodyW := overlayBodyWidth(m)
	lines := []string{
		styles.DialogTitle.Render("Import server JSON"),
		styles.PanelMeta.Render(truncatePlain("Paste a one-line mcpServers block or a single server object.", bodyW)),
		"",
		truncatePlain(m.serverImportInput.View(), bodyW),
	}
	if m.serverImportErr != "" {
		lines = append(lines, "", styles.StatusErr.Render(truncatePlain("✘ "+m.serverImportErr, bodyW)))
	}
	lines = append(lines, "",
		styles.EmptyHint.Render(truncatePlain("enter loads into the server editor for review · esc cancels", bodyW)))
	return styles.DialogBox.Render(strings.Join(lines, "\n"))
}

type serverEditTestMsg struct {
	tool string
	res  scanner.ProbeResult
}

// --- project canonical init ---

func (m *Model) requestProjectInit() {
	if m.sc == nil {
		return
	}
	root := m.sc.ProjectRoot()
	if root == "" {
		m.statusMsg = "No git repo detected; project canonical needs a repository root"
		return
	}
	path := filepath.Join(root, ".toolkitbox", "canonical.json")
	if _, err := os.Stat(path); err == nil {
		m.statusMsg = "Project canonical already exists: " + displayPath(m.sc.Home(), path)
		return
	}
	count := 0
	for _, s := range m.sc.MCPServers() {
		if s.Scope == "project" {
			count++
		}
	}
	m.pending = pendingAction{
		kind:  confirmProjectInit,
		label: "Create project canonical at " + filepath.Join(".toolkitbox", "canonical.json") + "?",
		desc:  fmt.Sprintf("seeds %d project-scope server%s; client configs are not changed · y yes · n no · esc cancel", count, plural(count)),
	}
	m.openOverlay(overlayConfirm)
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
	canonicalTarget := f.Tool == "canonical"
	var clientServer config.MCPServer
	if !canonicalTarget {
		if cs, err := m.sc.CanonicalServer(f.Name); err == nil && cs != nil {
			if canonicalHasLiteral(cs, source, f.Key) {
				canonicalTarget = true
			}
		}
	}
	if canonicalTarget {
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
		return
	}
	// Client-only literal: locate the exact server copy and rewrite its
	// config file with the format-aware writer.
	found := false
	for _, s := range m.sc.MCPServers() {
		if s.Tool == f.Tool && s.Name == f.Name && (f.Path == "" || s.SourcePath == f.Path) {
			clientServer = s
			found = true
			break
		}
	}
	if !found {
		for _, s := range m.sc.MCPServers() {
			if s.Tool == f.Tool && s.Name == f.Name {
				clientServer = s
				found = true
				break
			}
		}
	}
	if !found {
		m.statusMsg = "Could not locate " + f.Tool + "/" + f.Name + " in the current snapshot; press r to rescan"
		return
	}
	m.pending = pendingAction{
		kind:         confirmClientSecretFix,
		serverName:   f.Name,
		secretSource: source,
		secretKey:    f.Key,
		envVar:       envVar,
		secretClient: true,
		secretServer: clientServer,
		label:        fmt.Sprintf("Replace literal %s in %s/%s (%s) with ${%s}?", f.Key, clientServer.Tool, clientServer.Name, displayPath(m.sc.Home(), clientServer.SourcePath), envVar),
		desc:         "writes this client config only (backed up, undoable) · export " + envVar + " in shell · y yes · n no · esc cancel",
	}
	m.openOverlay(overlayConfirm)
}

func canonicalHasLiteral(cs *config.MCPServer, source, key string) bool {
	if cs == nil {
		return false
	}
	switch source {
	case "env":
		if v, ok := cs.Env[key]; ok {
			return !strings.Contains(v, "${")
		}
	case "headers":
		if v, ok := cs.Headers[key]; ok {
			return !strings.Contains(v, "${")
		}
	}
	return false
}

// secretFixScope describes where pressing v will write for a secret
// finding (used by the Audit detail pane).
func (m Model) secretFixScope(f audit.Finding) string {
	if f.Tool == "canonical" {
		return "canonical.json"
	}
	if cs, err := m.sc.CanonicalServer(f.Name); err == nil && cs != nil && canonicalHasLiteral(cs, secretSourceForFinding(f), f.Key) {
		return "canonical.json"
	}
	return f.Tool + " config"
}

func secretSourceForFinding(f audit.Finding) string {
	if strings.Contains(f.Message, "credential in env ") {
		return "env"
	}
	if strings.Contains(f.Message, "credential in headers ") {
		return "headers"
	}
	return ""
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
