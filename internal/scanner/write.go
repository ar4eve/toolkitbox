package scanner

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ar4eve/toolkitbox/internal/config"
	toml "github.com/pelletier/go-toml/v2"
	"gopkg.in/yaml.v3"
)

var (
	ErrCommentedConfig = errors.New("config contains comments that would be destroyed by rewriting; edit it manually")
	ErrServerNotFound  = errors.New("server entry not found")
	ErrInvalidLayout   = errors.New("unexpected config structure")
)

const (
	enabledKeyName  = "enabled"
	disabledKeyName = "disabled"
	skillFileOn     = "SKILL.md"
	skillFileOff    = "SKILL.md.disabled"
)

var backupRetention = 10

// SetBackupRetention controls how many backups are kept per config file
// (1..100). Loaded from ~/.toolkitbox/config.json at scanner creation.
func SetBackupRetention(n int) {
	if n <= 0 {
		n = 10
	}
	if n > 100 {
		n = 100
	}
	backupRetention = n
}

func setServerEnabled(data map[string]any, toolName, serverName string, enabled, disabledKey bool) error {
	root := findRootKey(data)
	if root == "" {
		return ErrServerNotFound
	}
	switch section := data[root].(type) {
	case map[string]any:
		entry, ok := asObject(section[serverName])
		if !ok {
			return ErrServerNotFound
		}
		if toolName == "copilot" {
			// Copilot ignores "disabled":true upstream; gate via tools.
			if enabled {
				delete(entry, "tools")
			} else {
				entry["tools"] = []any{}
			}
			return nil
		}
		onKey, offKey := enabledKeyName, disabledKeyName
		value := enabled
		if disabledKey {
			onKey, offKey = disabledKeyName, enabledKeyName
			value = !enabled
		}
		delete(entry, offKey)
		entry[onKey] = value
		return nil
	case []any:
		// List-shaped configs (Continue.dev): entries carry a "name".
		for _, raw := range section {
			entry, ok := asObject(raw)
			if !ok {
				continue
			}
			if name, _ := entry["name"].(string); name == serverName {
				onKey, offKey := enabledKeyName, disabledKeyName
				value := enabled
				if disabledKey {
					onKey, offKey = disabledKeyName, enabledKeyName
					value = !enabled
				}
				delete(entry, offKey)
				entry[onKey] = value
				return nil
			}
		}
		return ErrServerNotFound
	default:
		return ErrServerNotFound
	}
}

// applyStateList toggles membership in a name-based disable list
// (Claude disabledMcpServers, Gemini/Qwen mcp.excluded).
func applyStateList(data map[string]any, sl *config.StateList, serverName string, enable bool) error {
	parent := data
	if sl.ParentKey != "" {
		p, ok := asObject(data[sl.ParentKey])
		if !ok {
			p = map[string]any{}
			data[sl.ParentKey] = p
		}
		parent = p
	}
	raw, _ := parent[sl.ListKey].([]any)
	names := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok {
			names = append(names, s)
		}
	}
	idx := -1
	for i, n := range names {
		if n == serverName {
			idx = i
			break
		}
	}
	switch {
	case enable && idx >= 0:
		names = append(names[:idx], names[idx+1:]...)
	case !enable && idx < 0:
		names = append(names, serverName)
	default:
		return nil
	}
	out := make([]any, len(names))
	for i, n := range names {
		out[i] = n
	}
	parent[sl.ListKey] = out
	return nil
}

// yamlChild returns the direct child mapping/scalar node for key.
func yamlChild(parent *yaml.Node, key string) *yaml.Node {
	if parent.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(parent.Content); i += 2 {
		if parent.Content[i].Value == key {
			return parent.Content[i+1]
		}
	}
	return nil
}

func yamlFindChildMap(parent *yaml.Node, key string) (*yaml.Node, error) {
	if parent.Kind != yaml.MappingNode {
		return nil, ErrInvalidLayout
	}
	for i := 0; i+1 < len(parent.Content); i += 2 {
		if parent.Content[i].Value == key {
			child := parent.Content[i+1]
			if child.Kind != yaml.MappingNode {
				return nil, ErrInvalidLayout
			}
			return child, nil
		}
	}
	return nil, ErrServerNotFound
}

func yamlSetBool(parent *yaml.Node, key string, value bool) {
	strVal := "false"
	if value {
		strVal = "true"
	}
	for i := 0; i+1 < len(parent.Content); i += 2 {
		k, v := parent.Content[i], parent.Content[i+1]
		if k.Value == key && v.Kind == yaml.ScalarNode {
			v.Tag = "!!bool"
			v.Value = strVal
			return
		}
	}
	keyNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}
	valNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strVal}
	parent.Content = append(parent.Content, keyNode, valNode)
}

func yamlRemoveOtherStateKey(entry *yaml.Node, keepKey string) {
	other := disabledKeyName
	if keepKey == disabledKeyName {
		other = enabledKeyName
	}
	for i := 0; i+1 < len(entry.Content); i += 2 {
		if entry.Content[i].Value == other {
			entry.Content = append(entry.Content[:i], entry.Content[i+2:]...)
			return
		}
	}
}

func toggleYAML(raw []byte, serverName string, enabled, disabledKey bool) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, ErrInvalidLayout
	}
	root := doc.Content[0]
	var section *yaml.Node
	for _, candidate := range mcpRootKeys {
		if node := yamlChild(root, candidate); node != nil {
			section = node
			break
		}
	}
	if section == nil {
		return nil, ErrServerNotFound
	}

	if section.Kind == yaml.SequenceNode {
		// List-shaped configs (Continue.dev): match entries by "name".
		for _, item := range section.Content {
			if item.Kind != yaml.MappingNode {
				continue
			}
			nameNode := childValue(item, "name")
			if nameNode == nil || nameNode.Value != serverName {
				continue
			}
			stateKey, value := stateKeyFor(disabledKey, enabled)
			yamlSetBool(item, stateKey, value)
			yamlRemoveOtherStateKey(item, stateKey)
			return encodeYAMLDoc(&doc)
		}
		return nil, ErrServerNotFound
	}

	entry, err := yamlFindChildMap(section, serverName)
	if err != nil {
		return nil, err
	}
	stateKey, value := stateKeyFor(disabledKey, enabled)
	yamlSetBool(entry, stateKey, value)
	yamlRemoveOtherStateKey(entry, stateKey)
	return encodeYAMLDoc(&doc)
}

// stateKeyFor picks the entry key and its value for a toggle. Tools
// using the "disabled" convention store the inverse of enabled.
func stateKeyFor(disabledKey, enabled bool) (string, bool) {
	if disabledKey {
		return disabledKeyName, !enabled
	}
	return enabledKeyName, enabled
}

func childValue(mapping *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1]
		}
	}
	return nil
}

func encodeYAMLDoc(doc *yaml.Node) ([]byte, error) {
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func pruneBackups(dir, prefix string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var matches []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), prefix) && strings.HasSuffix(e.Name(), ".bak") {
			matches = append(matches, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(matches)))
	if len(matches) <= backupRetention {
		return
	}
	for _, stale := range matches[backupRetention:] {
		_ = os.Remove(filepath.Join(dir, stale))
	}
}

func backupFile(home, path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	dir := config.BackupsDir(home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	// Backups of MCP configs often contain plaintext credentials: keep
	// the directory private and each backup 0600 regardless of source mode.
	_ = os.Chmod(dir, 0o700)
	stamp := time.Now().Format("20060102-150405.000000000")
	dst := filepath.Join(dir, fmt.Sprintf("%s.%s.bak", filepath.Base(path), stamp))
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(dst)
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	pruneBackups(dir, filepath.Base(path)+".")
	return dst, nil
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".toolkitbox-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, mode); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func currentMode(path string) os.FileMode {
	info, err := os.Stat(path)
	if err != nil {
		return 0o644
	}
	return info.Mode().Perm()
}

// hasTOMLComments reports whether raw TOML contains a `#` comment outside
// of strings. go-toml v2 re-marshal drops comments, so callers refuse to
// rewrite commented files (same policy as commented JSON) unless
// TOOLKITBOX_ALLOW_COMMENT_STRIP=1 is set.
func hasTOMLComments(raw []byte) bool {
	var (
		inBasic   bool // "..." (escapes honored)
		inLiteral bool // '...' (no escapes)
		escaped   bool
	)
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch {
		case inBasic:
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inBasic = false
			}
		case inLiteral:
			if c == '\'' {
				inLiteral = false
			}
		case c == '"':
			inBasic = true
		case c == '\'':
			inLiteral = true
		case c == '#':
			return true
		case c == '\n':
			// comments run to end of line; nothing to reset outside strings
		}
	}
	return false
}

func ToggleMCPServerInFile(home, path string, format config.Format, toolName, serverName string, enabled, disabledKey bool, stateList *config.StateList) (string, error) {
	return ToggleMCPsInFile(home, path, format, toolName, map[string]bool{serverName: enabled}, disabledKey, stateList)
}

// ToggleMCPsInFile toggles multiple servers in a single read-modify-write
// cycle (one backup, one atomic write). This is the transactional path for
// bulk operations (tool-wide, filtered all). Single-server callers delegate
// here with a one-entry map.
func ToggleMCPsInFile(home, path string, format config.Format, toolName string, targets map[string]bool, disabledKey bool, stateList *config.StateList) (string, error) {
	if len(targets) == 0 {
		return "", nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	mode := currentMode(path)

	var out []byte
	switch format {
	case config.FormatYAML:
		out, err = toggleYAMLMany(raw, targets, disabledKey)
	case config.FormatTOML:
		if hasTOMLComments(raw) && os.Getenv("TOOLKITBOX_ALLOW_COMMENT_STRIP") != "1" {
			return "", ErrCommentedConfig
		}
		var data map[string]any
		if err = toml.Unmarshal(raw, &data); err == nil {
			if stateList != nil {
				err = fmt.Errorf("list-based toggling is not supported for TOML configs")
			} else {
				for name, en := range targets {
					if e := setServerEnabled(data, toolName, name, en, disabledKey); e != nil {
						err = e
						break
					}
				}
				if err == nil {
					out, err = toml.Marshal(data)
				}
			}
		}
	default:
		clean, hadComments := stripJSONComments(string(raw))
		if hadComments {
			if os.Getenv("TOOLKITBOX_ALLOW_COMMENT_STRIP") == "1" {
				// unsafe strip is explicitly opted-in — fall through
			} else {
				return "", ErrCommentedConfig
			}
		}
		var data map[string]any
		if err = json.Unmarshal([]byte(clean), &data); err == nil {
			if stateList != nil {
				for name, en := range targets {
					if e := applyStateList(data, stateList, name, en); e != nil {
						err = e
						break
					}
				}
			} else {
				for name, en := range targets {
					if e := setServerEnabled(data, toolName, name, en, disabledKey); e != nil {
						err = e
						break
					}
				}
			}
			if err == nil {
				var buf bytes.Buffer
				enc := json.NewEncoder(&buf)
				enc.SetEscapeHTML(false)
				enc.SetIndent("", "  ")
				// Note: encoding/json sorts map keys, so rewrites normalize
				// key order (deterministic, but diff-noisy vs hand-ordered files).
				err = enc.Encode(data)
				out = buf.Bytes()
			}
		}
	}
	if err != nil {
		return "", err
	}

	bk, err := backupFile(home, path)
	if err != nil {
		return "", err
	}
	return bk, atomicWrite(path, out, mode)
}

func toggleYAMLMany(raw []byte, targets map[string]bool, disabledKey bool) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, ErrInvalidLayout
	}
	root := doc.Content[0]
	var section *yaml.Node
	for _, candidate := range mcpRootKeys {
		if node := yamlChild(root, candidate); node != nil {
			section = node
			break
		}
	}
	if section == nil {
		return nil, ErrServerNotFound
	}
	if section.Kind == yaml.SequenceNode {
		for _, item := range section.Content {
			if item.Kind != yaml.MappingNode {
				continue
			}
			nameNode := childValue(item, "name")
			if nameNode == nil {
				continue
			}
			en, ok := targets[nameNode.Value]
			if !ok {
				continue
			}
			stateKey, value := stateKeyFor(disabledKey, en)
			yamlSetBool(item, stateKey, value)
			yamlRemoveOtherStateKey(item, stateKey)
		}
		return encodeYAMLDoc(&doc)
	}
	for _, name := range sortedKeys(targets) {
		en := targets[name]
		entry, err := yamlFindChildMap(section, name)
		if err != nil {
			return nil, err
		}
		stateKey, value := stateKeyFor(disabledKey, en)
		yamlSetBool(entry, stateKey, value)
		yamlRemoveOtherStateKey(entry, stateKey)
	}
	return encodeYAMLDoc(&doc)
}

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func RestoreBackup(path, backupPath string) error {
	data, err := os.ReadFile(backupPath)
	if err != nil {
		return err
	}
	return atomicWrite(path, data, currentMode(path))
}

func FindLatestBackup(home, path string) (string, bool) {
	prefix := filepath.Base(path) + "."
	matches, _ := filepath.Glob(filepath.Join(config.BackupsDir(home), prefix+"*.bak"))
	if len(matches) == 0 {
		return "", false
	}
	sort.Sort(sort.Reverse(sort.StringSlice(matches)))
	return matches[0], true
}

// toggleMCPTargets routes a toggle request to the file/key layout the
// client actually reads. It returns the modified file path and the
// backup path (empty when a new file was created) so undo records the
// right target.
func toggleMCPTargets(home, path string, def *config.ToolDefinition, targets map[string]bool) (string, string, error) {
	switch def.Name {
	case "claude":
		if filepath.Base(path) == ".mcp.json" {
			settings := filepath.Join(filepath.Dir(path), ".claude", "settings.local.json")
			bk, err := toggleJSONNameList(home, settings, "disabledMcpjsonServers", targets)
			return settings, bk, err
		}
		bk, err := toggleClaudeState(home, path, targets)
		return path, bk, err
	case "opencode":
		bk, err := toggleOpenCode(home, path, targets)
		return path, bk, err
	}
	bk, err := ToggleMCPsInFile(home, path, def.Format, def.Name, targets, def.DisabledKey, def.StateList)
	return path, bk, err
}

func loadEditJSON(raw []byte, requireNoComments bool) (map[string]any, error) {
	clean, hadComments := stripJSONComments(string(raw))
	if hadComments && requireNoComments && os.Getenv("TOOLKITBOX_ALLOW_COMMENT_STRIP") != "1" {
		return nil, ErrCommentedConfig
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(clean), &data); err != nil {
		return nil, err
	}
	if data == nil {
		data = map[string]any{}
	}
	return data, nil
}

func writeEditedJSON(home, path string, data map[string]any, existed bool) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(data); err != nil {
		return "", err
	}
	var bk string
	mode := os.FileMode(0o600)
	if existed {
		mode = currentMode(path)
		var err error
		bk, err = backupFile(home, path)
		if err != nil {
			return "", err
		}
	} else if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := atomicWrite(path, buf.Bytes(), mode); err != nil {
		return bk, err
	}
	return bk, nil
}

// toggleJSONNameList edits a top-level string list in a JSON file
// (Claude's disabledMcpjsonServers). Creating the file is allowed when
// disabling; enabling when no file exists is a no-op.
func toggleJSONNameList(home, path, listKey string, targets map[string]bool) (string, error) {
	raw, err := os.ReadFile(path)
	existed := err == nil
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	var data map[string]any
	if existed {
		data, err = loadEditJSON(raw, true)
		if err != nil {
			return "", err
		}
	} else {
		data = map[string]any{}
	}
	names := map[string]bool{}
	for _, n := range jsonStringList(data[listKey]) {
		names[n] = true
	}
	changed := false
	for name, enable := range targets {
		if enable {
			if names[name] {
				delete(names, name)
				changed = true
			}
		} else if !names[name] {
			names[name] = true
			changed = true
		}
	}
	if !existed && !changed {
		return "", nil
	}
	if !changed {
		return "", nil
	}
	list := make([]string, 0, len(names))
	for n := range names {
		list = append(list, n)
	}
	sort.Strings(list)
	out := make([]any, len(list))
	for i, n := range list {
		out[i] = n
	}
	if len(out) == 0 {
		delete(data, listKey)
	} else {
		data[listKey] = out
	}
	return writeEditedJSON(home, path, data, existed)
}

// toggleClaudeState edits ~/.claude.json. Claude records per-project
// toggle choices in projects["<cwd>"].disabledMcpServers; legacy
// top-level disabledMcpServers entries are removed when enabling so old
// files converge.
func toggleClaudeState(home, path string, targets map[string]bool) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	data, err := loadEditJSON(raw, true)
	if err != nil {
		return "", err
	}
	cwd, err := os.Getwd()
	if err != nil || cwd == "" {
		return "", fmt.Errorf("cannot resolve current project path")
	}
	projects, ok := asObject(data["projects"])
	if !ok {
		projects = map[string]any{}
		data["projects"] = projects
	}
	project, ok := asObject(projects[cwd])
	if !ok {
		project = map[string]any{}
		projects[cwd] = project
	}
	names := map[string]bool{}
	for _, n := range jsonStringList(project["disabledMcpServers"]) {
		names[n] = true
	}
	changed := false
	for name, enable := range targets {
		if enable {
			if names[name] {
				delete(names, name)
				changed = true
			}
		} else if !names[name] {
			names[name] = true
			changed = true
		}
	}
	list := make([]string, 0, len(names))
	for n := range names {
		list = append(list, n)
	}
	sort.Strings(list)
	out := make([]any, len(list))
	for i, n := range list {
		out[i] = n
	}
	if len(out) == 0 {
		delete(project, "disabledMcpServers")
	} else {
		project["disabledMcpServers"] = out
	}
	// Legacy top-level list: apply the same target state, then drop it
	// when empty so Claude reads only the project-scoped list.
	legacy := map[string]bool{}
	for _, n := range jsonStringList(data["disabledMcpServers"]) {
		legacy[n] = true
	}
	for name, enable := range targets {
		if enable {
			if legacy[name] {
				delete(legacy, name)
				changed = true
			}
		} else if !legacy[name] {
			legacy[name] = true
			changed = true
		}
	}
	if len(legacy) == 0 {
		if _, ok := data["disabledMcpServers"]; ok {
			delete(data, "disabledMcpServers")
			changed = true
		}
	} else {
		lout := make([]any, 0, len(legacy))
		keys := make([]string, 0, len(legacy))
		for n := range legacy {
			keys = append(keys, n)
		}
		sort.Strings(keys)
		for _, n := range keys {
			lout = append(lout, n)
		}
		data["disabledMcpServers"] = lout
	}
	if !changed {
		return "", nil
	}
	return writeEditedJSON(home, path, data, true)
}

// toggleOpenCode handles both OpenCode layouts: V1 mcp.<name> (enabled
// key) and V2 mcp.servers.<name> (disabled key, command array,
// environment). It picks the layout the file already uses.
func toggleOpenCode(home, path string, targets map[string]bool) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	data, err := loadEditJSON(raw, true)
	if err != nil {
		return "", err
	}
	if mcp, ok := asObject(data["mcp"]); ok {
		if servers, ok := asObject(mcp["servers"]); ok {
			if err := toggleEntries(servers, targets, true); err != nil {
				return "", err
			}
			return writeEditedJSON(home, path, data, true)
		}
	}
	if servers, ok := asObject(data["mcpServers"]); ok {
		if err := toggleEntries(servers, targets, false); err != nil {
			return "", err
		}
		return writeEditedJSON(home, path, data, true)
	}
	// Flat mcp.<name> (V1) or another root key.
	if mcp, ok := asObject(data["mcp"]); ok {
		if err := toggleEntries(mcp, targets, false); err != nil {
			return "", err
		}
		return writeEditedJSON(home, path, data, true)
	}
	root := findRootKey(data)
	if root == "" {
		return "", ErrServerNotFound
	}
	section, ok := asObject(data[root])
	if !ok {
		return "", ErrInvalidLayout
	}
	if err := toggleEntries(section, targets, false); err != nil {
		return "", err
	}
	return writeEditedJSON(home, path, data, true)
}

func toggleEntries(section map[string]any, targets map[string]bool, disabledStyle bool) error {
	for name, enable := range targets {
		entry, ok := asObject(section[name])
		if !ok {
			return ErrServerNotFound
		}
		if disabledStyle {
			entry["disabled"] = !enable
			delete(entry, "enabled")
		} else {
			entry["enabled"] = enable
			delete(entry, "disabled")
		}
	}
	return nil
}
