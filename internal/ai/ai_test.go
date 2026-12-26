package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ar4eve/toolkitbox/internal/audit"
)

func TestValidateBaseURL(t *testing.T) {
	ok := []string{"https://api.openai.com/v1", "http://127.0.0.1:11434/v1", "http://localhost:11434", "http://[::1]:8080/v1"}
	for _, u := range ok {
		if err := ValidateBaseURL(u, true); err != nil {
			t.Errorf("ValidateBaseURL(%q) = %v, want ok", u, err)
		}
	}
	bad := []string{"", "ftp://x", "http://remote.example.com/v1", "https://user:pass@example.com/v1"}
	for _, u := range bad {
		if err := ValidateBaseURL(u, false); err == nil {
			t.Errorf("ValidateBaseURL(%q) should fail", u)
		}
	}
}

func TestPresetsAndResolve(t *testing.T) {
	base, model, keyEnv := Preset(ProviderOpenAI)
	if base != "https://api.openai.com/v1" || model == "" || keyEnv != "OPENAI_API_KEY" {
		t.Fatalf("unexpected openai preset: %q %q %q", base, model, keyEnv)
	}
	t.Setenv("TOOLKITBOX_AI_API_KEY", "test-key")
	t.Setenv("TOOLKITBOX_AI_MODEL", "override-model")
	cfg := Resolve(ProviderOllama, "", "")
	if cfg.BaseURL != "http://127.0.0.1:11434/v1" || cfg.Model != "override-model" || cfg.APIKey != "test-key" {
		t.Fatalf("unexpected resolved config: %+v", cfg)
	}
	if Configured(Resolve(ProviderOff, "", "")) {
		t.Fatal("off provider must not be configured")
	}
}

func TestBuildAuditPromptIncludesMetadataNotSecrets(t *testing.T) {
	r := audit.Report{
		Summary: audit.Summary{ToolsInstalled: 2, ToolsTotal: 26, MCPServers: 3},
		Findings: []audit.Finding{
			{Severity: "warning", Kind: "drift", Tool: "claude", Name: "gh", Message: "definition differs across tools"},
			{Severity: "error", Kind: "secret", Tool: "cursor", Name: "fs", Key: "API_TOKEN", Message: "plaintext credential in env API_TOKEN"},
		},
	}
	_, user := BuildAuditPrompt(r, "What should I fix first?")
	for _, want := range []string{"warning drift claude/gh", "plaintext credential in env API_TOKEN", "What should I fix first?"} {
		if !strings.Contains(user, want) {
			t.Errorf("prompt missing %q:\n%s", want, user)
		}
	}
}

func TestExplainCallsChatCompletionsAndSendsAuth(t *testing.T) {
	var gotAuth, gotPath, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		b := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(b)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"Fix drift first.\nThen rotate the token."}}]}`))
	}))
	defer srv.Close()

	report := audit.Report{
		Summary:  audit.Summary{ToolsInstalled: 1, ToolsTotal: 26, MCPServers: 1},
		Findings: []audit.Finding{{Severity: "warning", Kind: "drift", Tool: "claude", Name: "gh", Message: "definition differs"}},
	}
	cfg := Config{Provider: ProviderOpenAI, BaseURL: srv.URL + "/v1", Model: "gpt-test", APIKey: "sk-test"}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ans, err := (Client{HTTP: srv.Client()}).Explain(ctx, cfg, report, "")
	if err != nil {
		t.Fatal(err)
	}
	if ans != "Fix drift first.\nThen rotate the token." {
		t.Fatalf("answer = %q", ans)
	}
	if gotAuth != "Bearer sk-test" {
		t.Errorf("Authorization = %q", gotAuth)
	}
	if gotPath != "/v1/chat/completions" {
		t.Errorf("path = %q", gotPath)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(gotBody), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["model"] != "gpt-test" {
		t.Errorf("model = %v", payload["model"])
	}
	if !strings.Contains(gotBody, "definition differs") {
		t.Errorf("body missing finding: %s", gotBody)
	}
}

func TestExplainRejectsPlaintextRemoteKey(t *testing.T) {
	cfg := Config{Provider: ProviderCustom, BaseURL: "http://example.com/v1", Model: "m", APIKey: "secret"}
	_, err := (Client{}).Explain(context.Background(), cfg, audit.Report{}, "")
	if err == nil || !strings.Contains(err.Error(), "plaintext") {
		t.Fatalf("expected plaintext refusal, got %v", err)
	}
}
