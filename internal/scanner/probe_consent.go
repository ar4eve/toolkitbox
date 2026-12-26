package scanner

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/ar4eve/toolkitbox/internal/config"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ProbeConsent records the definition hash a server had when the user last
// approved running a health probe for it. It is deliberately separate from
// tool trust (which approves tool-definition fingerprints after a probe).
type ProbeConsent struct {
	Version int               `json:"version"`
	Servers map[string]string `json:"servers"`
}

func newProbeConsent() *ProbeConsent {
	return &ProbeConsent{Version: 1, Servers: map[string]string{}}
}

func ProbeConsentPath(home string) string {
	return filepath.Join(config.ToolkitDir(home), "probe-consent.json")
}

func LoadProbeConsent(home string) (*ProbeConsent, error) {
	raw, err := os.ReadFile(ProbeConsentPath(home))
	if err != nil {
		if os.IsNotExist(err) {
			return newProbeConsent(), nil
		}
		return newProbeConsent(), err
	}
	pc := newProbeConsent()
	if err := json.Unmarshal(raw, pc); err != nil {
		return newProbeConsent(), err
	}
	if pc.Servers == nil {
		pc.Servers = map[string]string{}
	}
	return pc, nil
}

func SaveProbeConsent(home string, pc *ProbeConsent) error {
	if pc == nil {
		return nil
	}
	if pc.Version == 0 {
		pc.Version = 1
	}
	dir := config.ToolkitDir(home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(pc, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	tmp := ProbeConsentPath(home) + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, ProbeConsentPath(home))
}

// ProbeConsentKey identifies a server definition's origin.
func ProbeConsentKey(s config.MCPServer) string {
	return strings.Join([]string{s.Tool, s.SourcePath, s.Scope, s.Name}, "|")
}

// ProbeTargetHash hashes what a probe would execute or connect to. Env and
// header values are intentionally excluded (keys are included) so rotating a
// token does not invalidate consent, while changing the command, args, URL,
// or injected key set requires re-approval.
func ProbeTargetHash(s config.MCPServer) string {
	h := sha256.New()
	write := func(parts ...string) {
		for _, p := range parts {
			_, _ = h.Write([]byte(p))
			_, _ = h.Write([]byte{0})
		}
	}
	write("command", s.Command, "url", s.URL)
	write("args", strings.Join(s.Args, "\x1f"))
	envKeys := make([]string, 0, len(s.Env))
	for k := range s.Env {
		envKeys = append(envKeys, k)
	}
	sort.Strings(envKeys)
	write("env", strings.Join(envKeys, "\x1f"))
	headerKeys := make([]string, 0, len(s.Headers))
	for k := range s.Headers {
		headerKeys = append(headerKeys, k)
	}
	sort.Strings(headerKeys)
	write("headers", strings.Join(headerKeys, "\x1f"))
	return hex.EncodeToString(h.Sum(nil))
}

// Status reports whether the server was approved and whether its probe
// target changed since that approval.
func (pc *ProbeConsent) Status(s config.MCPServer) (trusted, changed bool) {
	if pc == nil {
		return false, false
	}
	prev, ok := pc.Servers[ProbeConsentKey(s)]
	if !ok {
		return false, false
	}
	return true, prev != ProbeTargetHash(s)
}

// Trusted reports whether the exact current target is approved.
func (pc *ProbeConsent) Trusted(s config.MCPServer) bool {
	trusted, changed := pc.Status(s)
	return trusted && !changed
}

// Approve records the current target hash.
func (pc *ProbeConsent) Approve(s config.MCPServer) {
	if pc.Servers == nil {
		pc.Servers = map[string]string{}
	}
	pc.Servers[ProbeConsentKey(s)] = ProbeTargetHash(s)
}

// ProbeTargetPreview returns a compact human-readable command or URL for
// confirmations and audit messages.
func ProbeTargetPreview(s config.MCPServer) string {
	if s.URL != "" {
		return s.URL
	}
	if s.Command == "" {
		return "(no command or URL)"
	}
	parts := append([]string{s.Command}, s.Args...)
	out := strings.Join(parts, " ")
	if len(out) > 100 {
		out = out[:97] + "..."
	}
	return out
}
