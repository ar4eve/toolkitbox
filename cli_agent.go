package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

//go:embed skills/toolkitbox/SKILL.md
var bundledAgentSkill string

const (
	agentPromptText = "Set up Toolkitbox from https://github.com/ar4eve/toolkitbox and read its skill at https://raw.githubusercontent.com/ar4eve/toolkitbox/main/skills/toolkitbox/SKILL.md before making any changes."
	agentSkillName  = "toolkitbox"
)

func agentUsage() {
	fmt.Fprintln(os.Stderr, `usage:
  toolkitbox agent prompt [--json]
      Print the first-party agent setup prompt
  toolkitbox agent setup [--agent name] [--dry-run] [--force] [--project] [--json]
      Install the bundled toolkitbox skill for agents (canonical write + sync,
      conflict preview, backups, and undoable history)`)
}

func runAgent(args []string) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		agentUsage()
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	switch strings.ToLower(args[0]) {
	case "prompt":
		if hasArgIn(args[1:], "--json") || hasArgIn(args[1:], "-j") {
			_ = json.NewEncoder(os.Stdout).Encode(map[string]string{
				"prompt":    agentPromptText,
				"skill_url": "https://raw.githubusercontent.com/ar4eve/toolkitbox/main/skills/toolkitbox/SKILL.md",
				"command":   "toolkitbox agent setup",
			})
			return 0
		}
		fmt.Println(agentPromptText)
		return 0
	case "setup":
		return runAgentSetup(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "agent: unknown subcommand %q\n", args[0])
		agentUsage()
		return 2
	}
}

func hasArgIn(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

type agentSetupResult struct {
	Skill             string                    `json:"skill"`
	Canonical         string                    `json:"canonical"`
	DryRun            bool                      `json:"dry_run"`
	CanonicalChanged  bool                      `json:"canonical_changed"`
	CanonicalConflict bool                      `json:"canonical_conflict,omitempty"`
	Changes           []scanner.SkillLinkChange `json:"changes,omitempty"`
	Conflicts         int                       `json:"conflicts"`
	Prompt            string                    `json:"prompt"`
}

func runAgentSetup(args []string) int {
	agent := ""
	dryRun, force, project, jsonOut := false, false, false, false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--agent" || a == "-a":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "agent setup: --agent needs a tool name")
				return 2
			}
			i++
			agent = args[i]
		case strings.HasPrefix(a, "--agent="):
			agent = strings.TrimPrefix(a, "--agent=")
		case a == "--dry-run":
			dryRun = true
		case a == "--force":
			force = true
		case a == "--project":
			project = true
		case a == "--json" || a == "-j":
			jsonOut = true
		case a == "--help" || a == "-h":
			agentUsage()
			return 0
		default:
			fmt.Fprintf(os.Stderr, "agent setup: unknown argument %s\n", a)
			return 2
		}
	}
	if agent != "" && config.FindToolByName(agent) == nil {
		fmt.Fprintf(os.Stderr, "agent setup: unknown agent %q\n", agent)
		return 2
	}
	home := config.UserHome()
	sc := scanner.NewWithHome(home)
	if project {
		sc.SetProjectRoot(config.FindProjectRoot(""))
		if sc.ProjectRoot() == "" {
			fmt.Fprintln(os.Stderr, "agent setup: --project needs a git repository root")
			return 1
		}
	}
	content := bundledAgentSkill
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	canonicalPath := filepath.Join(sc.CanonicalSkillsDir(project), agentSkillName, "SKILL.md")
	canonicalExists := false
	canonicalSame := false
	if raw, err := os.ReadFile(canonicalPath); err == nil {
		canonicalExists = true
		canonicalSame = string(raw) == content
	}
	canonicalConflict := canonicalExists && !canonicalSame && !force
	opts := scanner.SyncSkillsOptions{
		Project: project, Force: force, OnlySkills: []string{agentSkillName}, NoPrune: true,
	}
	if agent != "" {
		opts.Tools = []string{agent}
	}
	changes, err := sc.PreviewSkillSyncChanges(agentSkillName, opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, "agent setup: preview:", err)
		return 1
	}
	if len(changes) == 0 {
		fmt.Fprintln(os.Stderr, "agent setup: no agent skill targets detected; pass --agent <tool> (for example --agent claude) or install an agent first")
		return 1
	}
	conflicts := 0
	for _, ch := range changes {
		if ch.Action == "conflict" {
			conflicts++
		}
	}
	result := agentSetupResult{
		Skill: agentSkillName, Canonical: canonicalPath, DryRun: dryRun,
		CanonicalConflict: canonicalConflict, Changes: changes, Conflicts: conflicts, Prompt: agentPromptText,
	}
	if canonicalConflict {
		conflicts++
		result.Conflicts = conflicts
	}
	if dryRun || canonicalConflict || conflicts > 0 {
		if jsonOut {
			_ = json.NewEncoder(os.Stdout).Encode(result)
		} else {
			printAgentSetupResult(result)
			if canonicalConflict {
				fmt.Fprintf(os.Stderr, "agent setup: canonical skill %s already exists with different content (pass --force to replace)\n", canonicalPath)
			}
			if conflicts > 0 && !canonicalConflict {
				fmt.Fprintln(os.Stderr, "agent setup: resolve conflicts above (pass --force to back up and replace existing paths)")
			}
		}
		if dryRun && conflicts == 0 {
			return 0
		}
		return 1
	}
	// Apply: canonical write is snapshotted; sync is snapshotted separately.
	if !canonicalSame {
		_, changed, err := sc.InstallCanonicalSkill(agentSkillName, content, force)
		if err != nil {
			fmt.Fprintln(os.Stderr, "agent setup:", err)
			return 1
		}
		result.CanonicalChanged = changed
	}
	applied, err := sc.SyncCanonicalSkills(opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, "agent setup: sync:", err)
		return 1
	}
	result.Changes = applied
	for _, ch := range applied {
		if ch.Action == "conflict" {
			result.Conflicts++
		}
	}
	if jsonOut {
		_ = json.NewEncoder(os.Stdout).Encode(result)
	} else {
		printAgentSetupResult(result)
		fmt.Printf("\nInstalled %s into canonical skills and synced the selected agent path(s).\n", agentSkillName)
		fmt.Println("Undo with `toolkitbox` u or `toolkitbox history` + `toolkitbox restore <id>`.")
		fmt.Printf("Next: %s\n", agentPromptText)
	}
	if result.Conflicts > 0 {
		return 1
	}
	return 0
}

func printAgentSetupResult(r agentSetupResult) {
	mode := "Apply"
	if r.DryRun {
		mode = "Dry run"
	}
	fmt.Printf("%s: bundled skill %s\n", mode, r.Skill)
	canonicalAction := "exists, up to date"
	if r.CanonicalConflict {
		canonicalAction = "conflict: existing file differs (use --force to replace)"
	} else if !r.CanonicalChanged {
		// In dry-run we cannot know canonicalSame directly from the result;
		// the caller prints the path, and conflict is the actionable state.
		canonicalAction = "write/keep canonical skill"
	}
	fmt.Printf("  canonical: %s (%s)\n", r.Canonical, canonicalAction)
	for _, ch := range r.Changes {
		msg := ch.Action
		if ch.Message != "" {
			msg += " · " + ch.Message
		}
		fmt.Printf("  %-9s %s: %s\n", ch.Action, ch.Tool, ch.Link)
		if ch.Action == "conflict" || ch.Action == "relink" || ch.Action == "backup-link" {
			fmt.Printf("            %s\n", msg)
		}
	}
}
