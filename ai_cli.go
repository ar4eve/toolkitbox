package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ar4eve/toolkitbox/internal/ai"
	"github.com/ar4eve/toolkitbox/internal/audit"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
	"github.com/ar4eve/toolkitbox/internal/settings"
)

func aiSetupMessage(cfg ai.Config) string {
	base, model, keyEnv := ai.Preset(ai.ProviderOpenAI)
	return fmt.Sprintf(`AI assistant is off.

Enable it in the TUI with , Settings -> AI assistant, or edit ~/.toolkitbox/config.json:

  {"ai_provider":"ollama","ai_base_url":"%s","ai_model":"%s","probe_workers":4}

Providers:
  ollama      local Ollama at http://127.0.0.1:11434/v1
  openai      https://api.openai.com/v1 (key from OPENAI_API_KEY; default %s, %s)
  openrouter  https://openrouter.ai/api/v1 (key from OPENROUTER_API_KEY)
  custom      set ai_base_url and ai_model; key from TOOLKITBOX_AI_API_KEY

Keys are read from the environment and never stored in config.json.`, "http://127.0.0.1:11434/v1", "llama3.2", base, model+" with "+keyEnv)
}

func runExplain(args []string) int {
	jsonOut := false
	var questionParts []string
	for _, a := range args {
		if a == "--json" || a == "-j" {
			jsonOut = true
			continue
		}
		if strings.HasPrefix(a, "-") {
			fmt.Fprintf(os.Stderr, "explain: unknown flag %s\n", a)
			return 2
		}
		questionParts = append(questionParts, a)
	}
	question := strings.TrimSpace(strings.Join(questionParts, " "))

	home := config.UserHome()
	st, err := settings.Load(home)
	if err != nil {
		fmt.Fprintf(os.Stderr, "explain: settings: %v\n", err)
		return 1
	}
	st = settings.Normalize(st)
	cfg := ai.Resolve(st.AIProvider, st.AIBaseURL, st.AIModel)
	if !ai.Configured(cfg) {
		fmt.Fprintln(os.Stderr, aiSetupMessage(cfg))
		return 2
	}
	if err := ai.ValidateBaseURL(cfg.BaseURL, cfg.APIKey != ""); err != nil {
		fmt.Fprintf(os.Stderr, "explain: %v\n", err)
		return 2
	}
	if _, _, keyEnv := ai.Preset(cfg.Provider); cfg.APIKey == "" && (cfg.Provider == ai.ProviderOpenAI || cfg.Provider == ai.ProviderOpenRouter) {
		fmt.Fprintf(os.Stderr, "explain: %s is not set in the environment\n", keyEnv)
		return 2
	}

	sc := scanner.NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		fmt.Fprintf(os.Stderr, "explain: scan error: %v\n", err)
		return 1
	}
	pc, _ := scanner.LoadProbeConsent(home)
	report := audit.Build(sc.Snapshot(), audit.Options{
		Home:          home,
		ProjectRoot:   sc.ProjectRoot(),
		Canonical:     sc.CanonicalServers(),
		CanonicalPath: sc.CanonicalPath(),
		ProbeConsent:  pc,
		ProbeWorkers:  st.ProbeWorkers,
		ToolBudget:    audit.DefaultToolBudget,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	answer, err := ai.NewClient().Explain(ctx, cfg, report, question)
	if err != nil {
		fmt.Fprintf(os.Stderr, "explain: %v\n", err)
		return 1
	}
	if jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{
			"provider": cfg.Provider,
			"model":    cfg.Model,
			"answer":   answer,
			"findings": len(report.Findings),
		})
		return 0
	}
	fmt.Println(answer)
	return 0
}
