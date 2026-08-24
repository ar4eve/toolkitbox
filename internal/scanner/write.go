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

	toml "github.com/pelletier/go-toml/v2"
	"github.com/toolkitbox/toolkitbox/internal/config"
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
	maxBackups      = 10
)

func setServerEnabled(data map[string]any, serverName string, enabled, disabledKey bool) error {
	root := findRootKey(data)
	if root == "" {
		return ErrServerNotFound
	}
	section, ok := asObject(data[root])
	if !ok {
		return ErrServerNotFound
	}
	entry, ok := asObject(section[serverName])
	if !ok {
		return ErrServerNotFound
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
		node, err := yamlFindChildMap(root, candidate)
		if err == nil {
			section = node
			break
		}
	}
	if section == nil {
		return nil, ErrServerNotFound
	}
	entry, err := yamlFindChildMap(section, serverName)
	if err != nil {
		return nil, err
	}
	stateKey := enabledKeyName
	if disabledKey {
		stateKey = disabledKeyName
	}
	yamlSetBool(entry, stateKey, enabled)
	yamlRemoveOtherStateKey(entry, stateKey)
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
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
	if len(matches) <= maxBackups {
		return
	}
	for _, stale := range matches[maxBackups:] {
		_ = os.Remove(filepath.Join(dir, stale))
	}
}

func backupFile(home, path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	dir := config.BackupsDir(home)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	stamp := time.Now().Format("20060102-150405.000000000")
	dst := filepath.Join(dir, fmt.Sprintf("%s.%s.bak", filepath.Base(path), stamp))
	if err := os.WriteFile(dst, data, 0o644); err != nil {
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

func ToggleMCPServerInFile(home, path string, format config.Format, serverName string, enabled, disabledKey bool) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	mode := currentMode(path)

	var out []byte
	switch format {
	case config.FormatYAML:
		out, err = toggleYAML(raw, serverName, enabled, disabledKey)
	case config.FormatTOML:
		var data map[string]any
		if err = toml.Unmarshal(raw, &data); err == nil {
			if err = setServerEnabled(data, serverName, enabled, disabledKey); err == nil {
				out, err = toml.Marshal(data)
			}
		}
	default:
		clean, hadComments := stripJSONComments(string(raw))
		if hadComments {
			return "", ErrCommentedConfig
		}
		var data map[string]any
		if err = json.Unmarshal([]byte(clean), &data); err == nil {
			if err = setServerEnabled(data, serverName, enabled, disabledKey); err == nil {
				var buf bytes.Buffer
				enc := json.NewEncoder(&buf)
				enc.SetEscapeHTML(false)
				enc.SetIndent("", "  ")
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
