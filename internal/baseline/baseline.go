// Package baseline stores the last known good state of each MCP server so
// silent regressions (tool-count drops, repeated failures) can be reported
// without keeping a growing history.
package baseline

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

const Version = 1

type ServerState struct {
	Tools           int       `json:"tools"`
	LastGood        time.Time `json:"last_good,omitempty"`
	ConsecutiveFail int       `json:"consecutive_fail,omitempty"`
}

type Baseline struct {
	Version int                    `json:"version"`
	Servers map[string]ServerState `json:"servers"`
}

func New() *Baseline {
	return &Baseline{Version: Version, Servers: map[string]ServerState{}}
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
	if err := os.Rename(name, path(home)); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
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
	prev := b.Servers[key]
	var msg string

	switch res.Status {
	case "ok":
		if !prev.LastGood.IsZero() && prev.Tools > res.Tools {
			msg = fmt.Sprintf("tool count dropped from %d to %d since last good check (%s)",
				prev.Tools, res.Tools, prev.LastGood.Format(time.RFC3339))
		}
		b.Servers[key] = ServerState{Tools: res.Tools, LastGood: now, ConsecutiveFail: 0}
	case "fail":
		n := prev.ConsecutiveFail + 1
		b.Servers[key] = ServerState{Tools: prev.Tools, LastGood: prev.LastGood, ConsecutiveFail: n}
		if !prev.LastGood.IsZero() && n >= 2 {
			msg = fmt.Sprintf("failed %d consecutive checks since last good (%s)",
				n, prev.LastGood.Format(time.RFC3339))
		}
	}
	return msg
}
