package app

import (
	"time"

	"github.com/ar4eve/toolkitbox/internal/audit"
	"github.com/ar4eve/toolkitbox/internal/baseline"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

// recordHealthBaseline updates ~/.toolkitbox/health-baseline.json with the
// latest probe results and refreshes TUI health_regression findings. The
// CLI audit --health path uses the same baseline file and ObserveKey rules.
func (m *Model) recordHealthBaseline(servers []config.MCPServer, results []scanner.ProbeResult) int {
	if m.sc == nil || len(servers) == 0 {
		return 0
	}
	home := m.sc.Home()
	b, err := baseline.Load(home)
	if err != nil {
		b = baseline.New()
	}
	now := time.Now()
	regressions := 0
	for i, srv := range servers {
		if i >= len(results) {
			break
		}
		msg := b.ObserveKey(srv.Key(), results[i], now)
		m.removeRegression(srv.Tool, srv.Name)
		if msg != "" {
			regressions++
			m.regressions = append(m.regressions, audit.Finding{
				Severity: "warning",
				Kind:     "health_regression",
				Tool:     srv.Tool,
				Name:     srv.Name,
				Message:  msg,
			})
		}
	}
	if err := baseline.Save(home, b); err != nil {
		return regressions
	}
	// Reload from the persisted baseline so local findings match stored
	// state (for example an older regression remains until a good probe).
	m.loadBaselineRegressions()
	return regressions
}

// loadBaselineRegressions seeds Audit findings from persisted regressions
// so warnings survive restarts without re-probing.
func (m *Model) loadBaselineRegressions() {
	if m.sc == nil {
		return
	}
	b, err := baseline.Load(m.sc.Home())
	if err != nil {
		return
	}
	list := b.RegressionList()
	if len(list) == 0 {
		m.regressions = nil
		return
	}
	out := make([]audit.Finding, 0, len(list))
	for _, r := range list {
		out = append(out, audit.Finding{
			Severity: "warning",
			Kind:     "health_regression",
			Tool:     r.Tool,
			Name:     r.Name,
			Message:  r.Message,
		})
	}
	m.regressions = out
}

func (m *Model) removeRegression(tool, name string) {
	if len(m.regressions) == 0 {
		return
	}
	kept := m.regressions[:0]
	for _, f := range m.regressions {
		if f.Kind == "health_regression" && f.Tool == tool && f.Name == name {
			continue
		}
		kept = append(kept, f)
	}
	m.regressions = kept
}
