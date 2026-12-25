// Package settings loads optional user preferences from
// ~/.toolkitbox/config.json. Environment variables remain overrides.
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/ar4eve/toolkitbox/internal/config"
)

type Settings struct {
	Theme           string `json:"theme,omitempty"`            // storm, catppuccin-mocha, tokyonight, nord
	FollowBG        *bool  `json:"follow_bg,omitempty"`        // false pins startup palette
	ProbeWorkers    int    `json:"probe_workers,omitempty"`    // health probe concurrency
	BackupRetention int    `json:"backup_retention,omitempty"` // backups kept per config file
	DefaultProfile  string `json:"default_profile,omitempty"`  // canonical profile used when none is active
}

func Path(home string) string {
	return filepath.Join(config.ToolkitDir(home), "config.json")
}

// Load reads settings if present. A missing file returns zero defaults.
func Load(home string) (Settings, error) {
	raw, err := os.ReadFile(Path(home))
	if err != nil {
		if os.IsNotExist(err) {
			return Settings{}, nil
		}
		return Settings{}, err
	}
	var s Settings
	if err := json.Unmarshal(raw, &s); err != nil {
		return Settings{}, err
	}
	return s, nil
}

// Normalize fills safe defaults and clamps numeric knobs.
func Normalize(s Settings) Settings {
	if s.ProbeWorkers <= 0 {
		s.ProbeWorkers = 4
	}
	if s.ProbeWorkers > 16 {
		s.ProbeWorkers = 16
	}
	if s.BackupRetention <= 0 {
		s.BackupRetention = 10
	}
	if s.BackupRetention > 100 {
		s.BackupRetention = 100
	}
	return s
}

// FollowBackground reports whether live terminal background following is on.
func (s Settings) FollowBackground() bool {
	if s.FollowBG == nil {
		return true
	}
	return *s.FollowBG
}
