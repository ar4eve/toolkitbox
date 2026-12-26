package app

import (
	"strings"
	"testing"
)

func TestAIOverlayUnconfiguredShowsSetup(t *testing.T) {
	m := graftFull(newScannedModel(t, nil))
	m.width, m.height = 120, 40
	m.prefs.AIProvider = "off"
	_ = m.openAIExplain()
	if !m.showAI {
		t.Fatal("AI overlay should open even when unconfigured")
	}
	view := m.aiView()
	for _, want := range []string{"AI audit explainer", "AI assistant is off", "Ollama"} {
		if !strings.Contains(view, want) {
			t.Errorf("AI setup view missing %q:\n%s", want, view)
		}
	}
	// Done message populates scrollable answer lines.
	um, _ := m.Update(aiExplainDoneMsg{answer: "# Plan\n1. Fix drift\n2. Rotate token"})
	m = um.(Model)
	if m.aiLoading || m.aiErr != "" || len(m.aiLines) == 0 {
		t.Fatalf("answer not applied: loading=%v err=%q lines=%d", m.aiLoading, m.aiErr, len(m.aiLines))
	}
	if !strings.Contains(m.aiView(), "Fix drift") {
		t.Errorf("answer missing from view:\n%s", m.aiView())
	}
}
