// Package baseline stores the last known good state of each MCP server so
// silent regressions (tool-count drops, repeated failures) and the last
// discovered tool names can be reported without keeping a growing history.
package baseline

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

const Version = 1

type ServerState struct {
	Tools            int               `json:"tools"`
	ToolNames        []string          `json:"tool_names,omitempty"`
	SchemaBytes      int               `json:"schema_bytes,omitempty"`
	LatencyMS        int64             `json:"latency_ms,omitempty"`
	ToolFingerprints map[string]string `json:"tool_fingerprints,omitempty"`
	ApprovedTools    map[string]string `json:"approved_tools,omitempty"`
	LastGood         time.Time         `json:"last_good,omitempty"`
	ConsecutiveFail  int               `json:"consecutive_fail,omitempty"`
}

// Regression is the latest active health regression for one server key.
type Regression struct {
	Tool    string    `json:"tool,omitempty"`
	Name    string    `json:"name,omitempty"`
	Message string    `json:"message"`
	At      time.Time `json:"at"`
}

type Baseline struct {
	Version     int                    `json:"version"`
	Servers     map[string]ServerState `json:"servers"`
	Regressions map[string]Regression  `json:"regressions,omitempty"`
}

func New() *Baseline {
	return &Baseline{Version: Version, Servers: map[string]ServerState{}, Regressions: map[string]Regression{}}
}

func path(home string) string {
	return filepath.Join(config.ToolkitDir(home), "health-baseline.json")
}

func Load(home string) (*Baseline, error) {
	raw, err := os.ReadFile(path(home))
	if err != nil {
		if os.IsNotExist(err) {
			return New(), nil
		}
		return nil, err
	}
	var b Baseline
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, fmt.Errorf("health baseline %s: %w", path(home), err)
	}
	if b.Servers == nil {
		b.Servers = map[string]ServerState{}
	}
	if b.Regressions == nil {
		b.Regressions = map[string]Regression{}
	}
	if b.Version == 0 {
		b.Version = Version
	}
	return &b, nil
}

func Save(home string, b *Baseline) error {
	dir := config.ToolkitDir(home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	tmp, err := os.CreateTemp(dir, ".health-baseline-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	_ = os.Chmod(name, 0o600)
	if err := os.Rename(name, path(home)); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

// KeyIdentity splits a full server key (tool\0scope\0path\0name) into
// tool and server name; legacy tool|name keys also parse.
func KeyIdentity(key string) (tool, name string) {
	if parts := strings.Split(key, "\x00"); len(parts) >= 4 {
		return parts[0], parts[len(parts)-1]
	}
	if i := strings.LastIndex(key, "|"); i > 0 {
		return key[:i], key[i+1:]
	}
	return "", key
}

// Observe compares one probe result with the stored state, updates that state,
// and returns a regression message (empty when nothing notable changed).
// The key is tool|name for legacy callers; ObserveKey takes the full server
// identity (tool + scope + source path + name) so global/project duplicates
// do not collide.
func (b *Baseline) Observe(tool, name string, res scanner.ProbeResult, now time.Time) string {
	return b.ObserveKey(tool+"|"+name, res, now)
}

// ObserveKey is Observe with an explicit stable server key.
func (b *Baseline) ObserveKey(key string, res scanner.ProbeResult, now time.Time) string {
	if res.Status == "auth" || res.Status == "" {
		return ""
	}
	if b.Regressions == nil {
		b.Regressions = map[string]Regression{}
	}
	prev := b.Servers[key]
	var msg string
	names := prev.ToolNames
	if res.Status == "ok" && res.ToolNames != nil {
		names = append([]string(nil), res.ToolNames...)
		sort.Strings(names)
	}

	switch res.Status {
	case "ok":
		if !prev.LastGood.IsZero() && prev.Tools > res.Tools {
			msg = fmt.Sprintf("tool count dropped from %d to %d since last good check (%s)",
				prev.Tools, res.Tools, prev.LastGood.Format(time.RFC3339))
		}
		fps := cloneStringMap(res.ToolFingerprints)
		approved := cloneStringMap(prev.ApprovedTools)
		if approved == nil && fps != nil {
			// First observation is the implicit initial approval.
			approved = cloneStringMap(fps)
		}
		b.Servers[key] = ServerState{
			Tools: res.Tools, ToolNames: names, SchemaBytes: res.ToolSchemaBytes, LatencyMS: res.LatencyMS,
			ToolFingerprints: fps, ApprovedTools: approved, LastGood: now, ConsecutiveFail: 0,
		}
		if msg != "" {
			tool, name := KeyIdentity(key)
			b.Regressions[key] = Regression{Tool: tool, Name: name, Message: msg, At: now}
		} else {
			delete(b.Regressions, key)
		}
	case "fail":
		n := prev.ConsecutiveFail + 1
		b.Servers[key] = ServerState{Tools: prev.Tools, ToolNames: names, SchemaBytes: prev.SchemaBytes,
			LatencyMS: prev.LatencyMS, ToolFingerprints: prev.ToolFingerprints, ApprovedTools: prev.ApprovedTools,
			LastGood: prev.LastGood, ConsecutiveFail: n}
		if !prev.LastGood.IsZero() && n >= 2 {
			msg = fmt.Sprintf("failed %d consecutive checks since last good (%s)",
				n, prev.LastGood.Format(time.RFC3339))
			tool, name := KeyIdentity(key)
			b.Regressions[key] = Regression{Tool: tool, Name: name, Message: msg, At: now}
		}
	}
	return msg
}

// RegressionList returns active regressions sorted by tool/name.
func (b *Baseline) RegressionList() []Regression {
	if b == nil || len(b.Regressions) == 0 {
		return nil
	}
	out := make([]Regression, 0, len(b.Regressions))
	for _, r := range b.Regressions {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tool != out[j].Tool {
			return out[i].Tool < out[j].Tool
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func cloneStringMap(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// ApprovedToolDiff compares a fresh probe's tool fingerprints against the
// approved set (or the previous observation when no explicit approval exists
// yet). It returns human-readable added/removed/changed descriptions.
func (b *Baseline) ApprovedToolDiff(key string, fps map[string]string) []string {
	if b == nil || fps == nil {
		return nil
	}
	st, ok := b.Servers[key]
	if !ok {
		return nil
	}
	base := st.ApprovedTools
	if base == nil {
		base = st.ToolFingerprints
	}
	if base == nil {
		return nil
	}
	var out []string
	for name, fp := range fps {
		old, had := base[name]
		switch {
		case !had:
			out = append(out, "added "+name)
		case old != fp:
			out = append(out, "changed "+name)
		}
	}
	for name := range base {
		if _, ok := fps[name]; !ok {
			out = append(out, "removed "+name)
		}
	}
	sort.Strings(out)
	return out
}

// ApproveTools marks the latest observed tool fingerprints as approved for a
// server key (accepting added/changed/removed tools).
func (b *Baseline) ApproveTools(key string) bool {
	if b == nil {
		return false
	}
	st, ok := b.Servers[key]
	if !ok || st.ToolFingerprints == nil {
		return false
	}
	st.ApprovedTools = cloneStringMap(st.ToolFingerprints)
	st.ToolFingerprints = cloneStringMap(st.ToolFingerprints)
	b.Servers[key] = st
	return true
}

// FindServerKey resolves a server name (or exact tool/name) to a baseline key.
func (b *Baseline) FindServerKey(query string) string {
	if b == nil {
		return ""
	}
	if _, ok := b.Servers[query]; ok {
		return query
	}
	matches := []string{}
	for k := range b.Servers {
		tool, name := KeyIdentity(k)
		if name == query || tool+"/"+name == query {
			matches = append(matches, k)
		}
	}
	sort.Strings(matches)
	if len(matches) > 0 {
		return matches[0]
	}
	return ""
}
