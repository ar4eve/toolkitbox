// Package ai provides an optional, explicitly triggered audit explainer
// backed by a local Ollama server or an OpenAI-compatible endpoint.
//
// Toolkitbox stays local-first: nothing here runs in the background, no API
// keys are stored in config.json, and only an audit report (never env/header
// secret values) is sent when the user invokes the explainer.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/ar4eve/toolkitbox/internal/audit"
)

// Provider presets, inspired by terminal agents such as BOX that offer a
// local Ollama default alongside hosted OpenAI-compatible endpoints.
const (
	ProviderOff        = "off"
	ProviderOllama     = "ollama"
	ProviderOpenAI     = "openai"
	ProviderOpenRouter = "openrouter"
	ProviderCustom     = "custom"
)

type Config struct {
	Provider string
	BaseURL  string
	Model    string
	APIKey   string // resolved from the environment at call time; never persisted
}

type preset struct {
	provider string
	baseURL  string
	model    string
	keyEnv   string
}

var presets = map[string]preset{
	ProviderOllama:     {ProviderOllama, "http://127.0.0.1:11434/v1", "llama3.2", ""},
	ProviderOpenAI:     {ProviderOpenAI, "https://api.openai.com/v1", "gpt-4o-mini", "OPENAI_API_KEY"},
	ProviderOpenRouter: {ProviderOpenRouter, "https://openrouter.ai/api/v1", "openai/gpt-4o-mini", "OPENROUTER_API_KEY"},
	ProviderCustom:     {ProviderCustom, "", "", "TOOLKITBOX_AI_API_KEY"},
}

// Providers lists selectable providers in UI order.
func Providers() []string {
	return []string{ProviderOff, ProviderOllama, ProviderOpenAI, ProviderOpenRouter}
}

// Preset returns the default base URL, model, and key env var for a provider.
func Preset(provider string) (baseURL, model, keyEnv string) {
	p, ok := presets[strings.ToLower(strings.TrimSpace(provider))]
	if !ok {
		return "", "", ""
	}
	return p.baseURL, p.model, p.keyEnv
}

// ProviderLabel is the short label shown in the settings overlay.
func ProviderLabel(provider, model string) string {
	switch provider {
	case ProviderOllama:
		if model == "" {
			model = presets[ProviderOllama].model
		}
		return "Ollama (local) · " + model
	case ProviderOpenAI:
		if model == "" {
			model = presets[ProviderOpenAI].model
		}
		return "OpenAI · " + model
	case ProviderOpenRouter:
		if model == "" {
			model = presets[ProviderOpenRouter].model
		}
		return "OpenRouter · " + model
	case ProviderCustom:
		if model == "" {
			model = "custom model"
		}
		return "Custom · " + model
	default:
		return "Off"
	}
}

// Resolve fills provider defaults and environment overrides for a config.
func Resolve(provider, baseURL, model string) Config {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" {
		provider = ProviderOff
	}
	cfg := Config{Provider: provider}
	p, ok := presets[provider]
	if ok {
		cfg.BaseURL = p.baseURL
		cfg.Model = p.model
	}
	if strings.TrimSpace(baseURL) != "" {
		cfg.BaseURL = strings.TrimSpace(baseURL)
	}
	if strings.TrimSpace(model) != "" {
		cfg.Model = strings.TrimSpace(model)
	}
	if env := strings.TrimSpace(os.Getenv("TOOLKITBOX_AI_BASE_URL")); env != "" {
		cfg.BaseURL = env
	}
	if env := strings.TrimSpace(os.Getenv("TOOLKITBOX_AI_MODEL")); env != "" {
		cfg.Model = env
	}
	// Environment key convention: explicit TOOLKITBOX_AI_API_KEY first, then
	// the provider's conventional env var. Keys are never written to config.
	if key := strings.TrimSpace(os.Getenv("TOOLKITBOX_AI_API_KEY")); key != "" {
		cfg.APIKey = key
	} else if ok && p.keyEnv != "" {
		if key := strings.TrimSpace(os.Getenv(p.keyEnv)); key != "" {
			cfg.APIKey = key
		}
	}
	return cfg
}

// Configured reports whether the provider is on and has enough fields to call.
func Configured(cfg Config) bool {
	if cfg.Provider == "" || cfg.Provider == ProviderOff {
		return false
	}
	return cfg.BaseURL != "" && cfg.Model != ""
}

// ValidateBaseURL refuses plaintext HTTP except for loopback endpoints, and
// rejects credentials in URLs so keys only travel via headers.
func ValidateBaseURL(raw string, hasKey bool) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("base URL is empty")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid base URL: %w", err)
	}
	if u.User != nil {
		return errors.New("base URL must not include credentials; use an API key environment variable")
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return nil
	case "http":
		host := u.Hostname()
		if host == "localhost" || host == "127.0.0.1" || host == "::1" {
			return nil
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			return nil
		}
		if hasKey {
			return errors.New("refusing to send an API key over plaintext http:// to a non-localhost endpoint")
		}
		return errors.New("refusing to send audit data over plaintext http:// to a non-localhost endpoint; use https:// or a local Ollama endpoint")
	default:
		return errors.New("base URL must start with https:// or http://")
	}
}

func endpoint(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	return base + "/chat/completions"
}

// BuildAuditPrompt produces a compact, redaction-safe prompt from an audit
// report. Only finding metadata and messages are included; config values and
// secret values never enter the prompt.
func BuildAuditPrompt(r audit.Report, question string) (system, user string) {
	system = "You are a concise assistant inside toolkitbox, a local-first manager for MCP servers, skills, and agents. " +
		"Use only the audit data provided. Do not invent servers, tools, or findings, and do not claim that any change was made. " +
		"Never ask for secrets. Give a short prioritised answer with concrete next steps in toolkitbox (TUI keys or CLI commands)."
	var b strings.Builder
	s := r.Summary
	fmt.Fprintf(&b, "Audit summary: %d/%d tools installed, %d MCP servers (%d enabled), %d skills, %d agents, %d drifted, %d scan errors, %d secrets, %d risky configs, %d over-budget agents, %d regressions, %d findings total.\n",
		s.ToolsInstalled, s.ToolsTotal, s.MCPServers, s.MCPEnabled, s.Skills, s.Agents, s.Drifted, s.ScanErrors, s.Secrets, s.RiskyConfigs, s.OverBudgetAgents, s.Regressions, len(r.Findings))
	if len(r.Findings) == 0 {
		b.WriteString("Findings: none.\n")
	} else {
		b.WriteString("Findings (severity, kind, target, message):\n")
		limit := len(r.Findings)
		if limit > 60 {
			limit = 60
		}
		for _, f := range r.Findings[:limit] {
			target := f.Tool
			if f.Name != "" {
				if target != "" {
					target += "/"
				}
				target += f.Name
			}
			if f.Path != "" && target == "" {
				target = f.Path
			}
			fmt.Fprintf(&b, "- %s %s %s: %s\n", f.Severity, f.Kind, target, f.Message)
		}
		if len(r.Findings) > limit {
			fmt.Fprintf(&b, "- ... %d more findings omitted\n", len(r.Findings)-limit)
		}
	}
	if q := strings.TrimSpace(question); q != "" {
		if len(q) > 600 {
			q = q[:600] + "…"
		}
		fmt.Fprintf(&b, "\nUser question: %s\n", q)
	} else {
		b.WriteString("\nTask: explain the most important findings in plain language and give an ordered fix plan.\n")
	}
	return system, b.String()
}

// Client talks to OpenAI-compatible chat completions endpoints (including
// Ollama's /v1 API). It does not retry or log request bodies.
type Client struct {
	HTTP *http.Client
}

func NewClient() Client {
	return Client{HTTP: &http.Client{Timeout: 60 * time.Second}}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Explain sends the audit prompt to the configured provider and returns the
// answer text. The caller must have explicit user intent and a configured
// provider.
func (c Client) Explain(ctx context.Context, cfg Config, report audit.Report, question string) (string, error) {
	if !Configured(cfg) {
		return "", errors.New("AI provider is not configured")
	}
	if err := ValidateBaseURL(cfg.BaseURL, cfg.APIKey != ""); err != nil {
		return "", err
	}
	system, user := BuildAuditPrompt(report, question)
	body, err := json.Marshal(chatRequest{
		Model: cfg.Model,
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
	})
	if err != nil {
		return "", err
	}
	endpoint := endpoint(cfg.BaseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}
	if cfg.Provider == ProviderOpenRouter {
		req.Header.Set("HTTP-Referer", "https://ar4eve.github.io/toolkitbox/")
		req.Header.Set("X-Title", "toolkitbox")
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var parsed chatResponse
		_ = json.Unmarshal(raw, &parsed)
		if parsed.Error != nil && parsed.Error.Message != "" {
			return "", fmt.Errorf("AI provider returned %d: %s", resp.StatusCode, parsed.Error.Message)
		}
		msg := strings.TrimSpace(string(raw))
		if len(msg) > 240 {
			msg = msg[:240] + "…"
		}
		return "", fmt.Errorf("AI provider returned %d: %s", resp.StatusCode, msg)
	}
	var parsed chatResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("decode AI response: %w", err)
	}
	if len(parsed.Choices) == 0 || strings.TrimSpace(parsed.Choices[0].Message.Content) == "" {
		return "", errors.New("AI provider returned no answer")
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}
