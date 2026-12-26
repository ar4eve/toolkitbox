// Package settings loads optional user preferences from
// ~/.toolkitbox/config.json. Environment variables remain overrides.
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/ar4eve/toolkitbox/internal/config"
)

type Settings struct {
	Theme           string `json:"theme,omitempty"`            // storm, catppuccin-mocha, tokyonight, nord
	Mode            string `json:"mode,omitempty"`             // auto (follow terminal), dark, light
	AIProvider      string `json:"ai_provider,omitempty"`      // off, ollama, openai, openrouter, custom
	AIBaseURL       string `json:"ai_base_url,omitempty"`      // optional override for OpenAI-compatible endpoint
	AIModel         string `json:"ai_model,omitempty"`         // optional model override
	FollowBG        *bool  `json:"follow_bg,omitempty"`        // legacy: false pins startup palette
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

// NormalizeMode maps an appearance value to auto, dark, or light.
func NormalizeMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "dark":
		return "dark"
	case "light":
		return "light"
	default:
		return "auto"
	}
}

// Normalize fills safe defaults and clamps numeric knobs.
func Normalize(s Settings) Settings {
	s.Mode = NormalizeMode(s.Mode)
	switch strings.ToLower(strings.TrimSpace(s.AIProvider)) {
	case "ollama", "openai", "openrouter", "custom":
		s.AIProvider = strings.ToLower(strings.TrimSpace(s.AIProvider))
	default:
		s.AIProvider = "off"
	}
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

// Save writes settings atomically (0600) to ~/.toolkitbox/config.json.
func Save(home string, s Settings) error {
	s = Normalize(s)
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	dir := config.ToolkitDir(home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := Path(home)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// FollowBackground reports whether live terminal background following is on.
func (s Settings) FollowBackground() bool {
	if s.FollowBG == nil {
		return true
	}
	return *s.FollowBG
}
