package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/ar4eve/toolkitbox/internal/app"
	"github.com/ar4eve/toolkitbox/internal/audit"
	"github.com/ar4eve/toolkitbox/internal/baseline"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
	"github.com/ar4eve/toolkitbox/internal/secrets"
	"github.com/ar4eve/toolkitbox/internal/settings"
	"github.com/charmbracelet/x/term"
)

var version = "dev"

func isTTY() bool {
	return term.IsTerminal(os.Stdout.Fd()) && term.IsTerminal(os.Stdin.Fd())
}

func printHelp() {
	fmt.Printf(`toolkitbox %s — TUI for managing AI skills & MCPs across %d tools

Usage:
  toolkitbox              launch TUI (requires TTY)
  toolkitbox --audit      report drift, scan errors and health findings
  toolkitbox --json       dump full snapshot as JSON (works piped)
  toolkitbox --export-canonical [--project]   seed canonical.json from current snapshot
  toolkitbox --sync-canonical [--dry-run] [--profile name] [--tools a,b] [--diff]  push canonical → tools
  toolkitbox --sync-skills [--dry-run] [--project] [--tools a,b] [--json] [--force]  link canonical skills
  toolkitbox catalog search [query] [--source all|mcp-registry|skills.sh|links] [--json]
                                      unified catalog search with cache and source attribution
  toolkitbox catalog sources            list searchable providers and external directory links
  toolkitbox support-bundle [--out PATH] write a redacted JSON diagnostic report (no secret values)
  toolkitbox explain [question] [--json]   optional AI explanation of audit findings
  toolkitbox skills import-remote <server> <skill> [--tool t] [--project] [--force] [--trust] [--dry-run]  import with trust review
  toolkitbox skills check-remote [skill] [--tool t] [--project] [--diff] [--json]  check imported skills against upstream
  toolkitbox skills update-remote <skill> [--tool t] [--project] [--trust] [--force] [--dry-run] [--json]  review and update imported skill
  toolkitbox agent prompt [--json]   print the first-party agent setup prompt
  toolkitbox agent setup [--agent claude] [--dry-run] [--force] [--json]   install bundled skill (backup/undo)
  toolkitbox --profile-list | --profile-use name | --profile-delete name
  toolkitbox --profile-set name --servers a,b [--profile-tools claude,cursor] [--profile-desc text]
  toolkitbox --tool-filter server [--allow a,b] [--deny c,d]
  toolkitbox --validate-canonical | canonical validate   check canonical.json and profiles
  toolkitbox --find-tool query   search tool names discovered by health probes (baseline)
  toolkitbox doctor --tool name  diagnose config, env, command, and health for one client
  toolkitbox --registry-search q | --registry-install name   official MCP Registry (canonical-first)
  toolkitbox --stack-apply name [--dry-run]   apply profile MCP + skill + agent stack
  toolkitbox history | show id | restore id [--force]   persistent action log and rollback
  toolkitbox trust status | approve server    review/accept tool definition changes
  toolkitbox skills outdated [--json]         canonical skills changed since last sync lock
  toolkitbox --doctor | doctor   show effective settings, scope, profiles, baseline
  toolkitbox check --project     exit 1 when repo configs drift from project canonical
  toolkitbox --help       show this help
  toolkitbox --version    show version

Flags:
  --audit, audit          read-only findings report (human text; --json for JSON)
  --health                with --audit: probe every MCP server and report tool budget (runs commands / HTTP)
  --strict                with --audit: exit 1 when non-info findings exist (for CI)
  --fail-on level         with --audit: exit 1 at or above level (error | warning | info)
  --sarif                 with --audit: emit SARIF 2.1.0 for code scanning
  --show-secrets          with --json: include raw env/header values (unsafe)
  --json, -j              JSON output to stdout (Snapshot: tools/mcpServers/skills/errors)
                          secrets are masked; --show-secrets includes raw values (unsafe)
  --export-canonical      create canonical.json (fails if exists; use --force)
  --project               with --export-canonical: write <repo>/.toolkitbox/canonical.json;
                          sync auto-detects a project canonical and targets project configs
  --project-dir path      run audit/sync/check/profile/export against another repo path
  --sync-canonical        push canonical to tool configs (honors active profile; --profile all ignores it)
  --sync-skills           link ~/.toolkitbox/skills/<name> into installed clients' skill dirs
                          (alias: skills sync; --project uses <repo>/.toolkitbox/skills)
  --tools a,b             with sync: explicit target tools (default auto)
  --force                 with --sync-skills: replace symlink conflicts and back up real dirs
  --dry-run               with sync: preview only
  --diff                  with --sync-canonical: print per-server add/update/remove lines
                          (combine with --json for structured changes/notes/counts)
  --profile name          with --sync-canonical: sync a specific profile (prunes other canonical servers)
  --profile-list          list profiles and active profile
  --profile-use name      activate a profile ("all" clears it)
  --profile-set name      create/update profile from --servers a,b (--profile-desc optional)
  --profile-tools a,b     with --profile-set: restrict profile targets (default all)
  --profile-delete name   delete a profile (servers stay)
  --tool-filter server    set canonical tool allow/deny (--allow a,b --deny c,d)
  --force                 with --export-canonical: overwrite
  --find-tool query       search cached tool names from last health probe (use --json for JSON)
  --registry-search q     search official MCP Registry (use --json for JSON)
  --registry-install name install pinned registry server into canonical.json only
  --stack-apply name      apply profile MCP servers, skills, and agents (--dry-run previews)
  --history | --restore id  persistent action history / rollback (aliases: history, restore)
  --trust                 show/accept tool fingerprint changes (trust status, trust approve <server>)
  --skills-outdated       report canonical skills changed since last sync lock
  --profile-skills a,b    with --profile-set: stack skills linked by --stack-apply
  --profile-agents a,b    with --profile-set: agents enabled by --stack-apply
  --doctor [--tool name]  print effective settings/state or diagnose one client
  --help, -h              help
  --version, -v           version

Settings: ~/.toolkitbox/config.json (optional; env vars override; invalid file warns)
  {"theme":"storm","mode":"auto","probe_workers":4,"backup_retention":10,"default_profile":"",
   "ai_provider":"off","ai_base_url":"","ai_model":""}

TUI keys:
  1-6/t/m/s/A/E/6 switch tabs   / filter   x/X mark/clear   a toggle marked/all   H health   ctrl+h health all
  n add server   e edit server/error   d remove canonical server   c adopt as canonical   I import server JSON
  N server presets   C init project canonical   f tool filter (picker from probed tools)   P profiles (e edits)
  , settings (theme, appearance auto/dark/light, AI provider, probe workers, backup retention)
  K catalog search (MCP Registry + skills.sh + external directory links)
  ! explain audit with AI (optional configured provider)   T import remote skill (MCPs)   O Claude plugins
  i inspect (full scrollable details: ↑↓ j/k pgup/pgdn g/G or wheel; click details pane opens it)
  l command log   u/ctrl+r undo/redo (sync batches and skill ops are one step)   S/Ctrl+S sync preview/apply (d full diff)
  B marketplace   R remove skill   U update skills (snapshot + undoable)   v replace secret literal (canonical or client)
  : palette

TTY fallback:
  When stdout is not a TTY (piped), toolkitbox auto-dumps JSON instead of
  hanging. Use: toolkitbox --json | jq .

Env:
  NO_COLOR=1              disable colors (respects lipgloss)
  TOOLKITBOX_THEME=name   palette: storm (default), catppuccin-mocha, tokyonight, nord
  TOOLKITBOX_APPEARANCE=auto|dark|light  override settings appearance
  TOOLKITBOX_AI_API_KEY   optional API key for the AI explainer (also OPENAI_API_KEY / OPENROUTER_API_KEY)
  TOOLKITBOX_FOLLOW_BG=0  pin startup palette (ignore live terminal bg probes: Warp)
  EDITOR                  used with 'e' in Errors tab to open failing config
  TOOLKITBOX_ALLOW_COMMENT_STRIP=1  allow stripping // comments on toggle (unsafe)

`, version, len(config.ToolDefinitions))
}

func dumpJSON() int {
	sc := scanner.New()
	if err := sc.ScanAll(); err != nil {
		fmt.Fprintf(os.Stderr, "scan error: %v\n", err)
	}
	// ScanAll collects per-file problems into the snapshot instead of
	// failing: surface them on stderr so piped users don't miss them.
	for _, se := range sc.Snapshot().Errors {
		fmt.Fprintf(os.Stderr, "scan warning [%s] %s: %v\n", se.Tool, se.Path, se.Err)
	}
	snap := sc.Snapshot()
	if !hasArg("--show-secrets") {
		snap = secrets.SanitizeSnapshot(snap)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(snap); err != nil {
		fmt.Fprintf(os.Stderr, "encode error: %v\n", err)
		return 1
	}
	return 0
}

func hasArg(name string) bool {
	for _, a := range os.Args[1:] {
		if a == name {
			return true
		}
	}
	return false
}

// argValue reads the value after a flag, supporting "--flag value" and
// "--flag=value".
func argValue(name string) string {
	args := os.Args[1:]
	for i, a := range args {
		if a == name && i+1 < len(args) {
			return args[i+1]
		}
		if strings.HasPrefix(a, name+"=") {
			return strings.TrimPrefix(a, name+"=")
		}
	}
	return ""
}

func splitCSV(raw string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' }) {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func runProfileCLI() int {
	sc := scanner.New()
	if err := sc.ScanAll(); err != nil {
		fmt.Fprintf(os.Stderr, "scan error: %v\n", err)
		return 1
	}
	if hasArg("--profile-list") {
		profiles, active, err := sc.CanonicalProfiles()
		if err != nil {
			fmt.Fprintf(os.Stderr, "profile-list: %v\n", err)
			return 1
		}
		if active == "" {
			fmt.Println("active: all canonical servers")
		} else {
			fmt.Println("active:", active)
		}
		if len(profiles) == 0 {
			fmt.Println("no profiles (create with --profile-set <name> --servers a,b)")
			return 0
		}
		for _, p := range profiles {
			mark := " "
			if p.Active {
				mark = "*"
			}
			line := fmt.Sprintf("%s %-14s %d server(s): %s", mark, p.Name, len(p.Servers), strings.Join(p.Servers, ", "))
			if len(p.Tools) > 0 {
				line += " · tools: " + strings.Join(p.Tools, ",")
			}
			if p.Description != "" {
				line += " — " + p.Description
			}
			fmt.Println(line)
		}
		return 0
	}
	if hasArg("--profile-set") {
		name := argValue("--profile-set")
		desc := argValue("--profile-desc")
		servers := splitCSV(argValue("--servers"))
		if err := sc.SetProfile(name, desc, servers); err != nil {
			fmt.Fprintf(os.Stderr, "profile-set: %v\n", err)
			return 1
		}
		if hasArg("--profile-tools") {
			if err := sc.SetProfileTools(name, splitCSV(argValue("--profile-tools"))); err != nil {
				fmt.Fprintf(os.Stderr, "profile-tools: %v\n", err)
				return 1
			}
		}
		fmt.Printf("Saved profile %s (%d servers)\n", name, len(servers))
		return 0
	}
	if hasArg("--profile-use") {
		name := argValue("--profile-use")
		if err := sc.UseProfile(name); err != nil {
			fmt.Fprintf(os.Stderr, "profile-use: %v\n", err)
			return 1
		}
		if name == "" || strings.EqualFold(name, "all") {
			fmt.Println("Profiles: using all canonical servers")
		} else {
			fmt.Printf("Active profile: %s\n", name)
		}
		return 0
	}
	if hasArg("--profile-delete") {
		name := argValue("--profile-delete")
		if err := sc.DeleteProfile(name); err != nil {
			fmt.Fprintf(os.Stderr, "profile-delete: %v\n", err)
			return 1
		}
		fmt.Printf("Deleted profile %s\n", name)
		return 0
	}
	if hasArg("--tool-filter") {
		name := argValue("--tool-filter")
		if err := sc.SetServerToolFilter(name, splitCSV(argValue("--allow")), splitCSV(argValue("--deny"))); err != nil {
			fmt.Fprintf(os.Stderr, "tool-filter: %v\n", err)
			return 1
		}
		fmt.Printf("Saved tool filter for %s in canonical.json\n", name)
		return 0
	}
	return -1
}

// renderAuditText is intentionally plain ASCII: audit output is piped and
// logged, so it must not depend on terminal width or font support.
func renderAuditText(r audit.Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "toolkitbox audit - %s\n\n", r.GeneratedAt.Format(time.RFC3339))
	s := r.Summary
	fmt.Fprintf(&b, "  %d/%d tools installed | %d MCP servers (%d enabled) | %d skills | %d agents\n",
		s.ToolsInstalled, s.ToolsTotal, s.MCPServers, s.MCPEnabled, s.Skills, s.Agents)
	fmt.Fprintf(&b, "  drift: %d | scan errors: %d | health: %d checked, %d failed",
		s.Drifted, s.ScanErrors, s.HealthChecked, s.HealthFailed)
	if s.HealthChecked > 0 {
		fmt.Fprintf(&b, " | tools: %d loaded, %d agent(s) over budget", s.ToolsLoaded, s.OverBudgetAgents)
	}
	if s.AuthRequired > 0 {
		fmt.Fprintf(&b, " | oauth required: %d", s.AuthRequired)
	}
	if s.Regressions > 0 {
		fmt.Fprintf(&b, " | regressions: %d", s.Regressions)
	}
	if len(r.Capabilities) > 0 {
		fmt.Fprintf(&b, "\n  capabilities: %d server(s) reviewed | %d with review notes", len(r.Capabilities), s.CapabilityWarnings)
	}
	if len(r.Capabilities) > 0 {
		anyNotes := false
		for _, c := range r.Capabilities {
			if len(c.Warnings) == 0 {
				continue
			}
			if !anyNotes {
				b.WriteString("\n\nCAPABILITY NOTES\n")
				anyNotes = true
			}
			target := c.Tool + "/" + c.Name
			if !c.Enabled {
				target += " (disabled)"
			}
			fmt.Fprintf(&b, "  %s\n    %s\n", target, strings.Join(c.Warnings, "; "))
		}
	}
	b.WriteString("\n\n")

	if len(r.Findings) == 0 {
		b.WriteString("No findings.\n")
		return b.String()
	}

	b.WriteString("FINDINGS\n")
	for _, f := range r.Findings {
		target := f.Tool
		if f.Name != "" {
			if target != "" {
				target += "/"
			}
			target += f.Name
		}
		if target == "" {
			target = "-"
		}
		fmt.Fprintf(&b, "  %-8s %-11s %s\n", f.Severity, f.Kind, target)
		if f.Path != "" {
			fmt.Fprintf(&b, "             %s\n", f.Path)
		}
		fmt.Fprintf(&b, "             %s\n", f.Message)
	}
	fmt.Fprintf(&b, "\n%d finding(s).\n", len(r.Findings))
	return b.String()
}

func runAudit() int {
	sc := scanner.New()
	if err := sc.ScanAll(); err != nil {
		fmt.Fprintf(os.Stderr, "audit scan error: %v\n", err)
		return 1
	}
	snap := sc.Snapshot()
	for _, se := range snap.Errors {
		fmt.Fprintf(os.Stderr, "scan warning [%s] %s: %v\n", se.Tool, se.Path, se.Err)
	}

	pc, pcErr := scanner.LoadProbeConsent(config.UserHome())
	if pcErr != nil {
		fmt.Fprintf(os.Stderr, "probe consent load: %v\n", pcErr)
	}
	opts := audit.Options{
		Home:          config.UserHome(),
		ProjectRoot:   sc.ProjectRoot(),
		Canonical:     sc.CanonicalServers(),
		CanonicalPath: sc.CanonicalPath(),
		ProbeConsent:  pc,
	}
	if st, err := settings.Load(config.UserHome()); err == nil {
		opts.ProbeWorkers = settings.Normalize(st).ProbeWorkers
	}
	if hasArg("--health") {
		opts.Health = true
		opts.Probe = scanner.ProbeServerDetailed
		bl, err := baseline.Load(config.UserHome())
		if err != nil {
			fmt.Fprintf(os.Stderr, "baseline load: %v\n", err)
			bl = baseline.New()
		}
		opts.Baseline = bl
	}
	if opts.Health && pc != nil {
		for _, m := range snap.MCPServers {
			if m.Command != "" || m.URL != "" {
				pc.Approve(m)
			}
		}
		if err := scanner.SaveProbeConsent(config.UserHome(), pc); err != nil {
			fmt.Fprintf(os.Stderr, "probe consent save: %v\n", err)
		}
	}
	r := audit.Build(snap, opts)
	if opts.Baseline != nil {
		if err := baseline.Save(config.UserHome(), opts.Baseline); err != nil {
			fmt.Fprintf(os.Stderr, "baseline save: %v\n", err)
		}
	}

	failOn := ""
	for i, a := range os.Args[1:] {
		if a == "--fail-on" && i+2 < len(os.Args) {
			failOn = os.Args[i+2]
		} else if strings.HasPrefix(a, "--fail-on=") {
			failOn = strings.TrimPrefix(a, "--fail-on=")
		}
	}
	if failOn != "" {
		switch strings.ToLower(failOn) {
		case "error", "warning", "warn", "info", "note":
		default:
			fmt.Fprintf(os.Stderr, "audit: --fail-on must be error, warning, or info (got %q)\n", failOn)
			return 2
		}
	}
	if hasArg("--sarif") {
		if hasArg("--json") || hasArg("-j") {
			fmt.Fprintln(os.Stderr, "audit: --sarif cannot be combined with --json")
			return 2
		}
		raw, err := r.SARIF(version)
		if err != nil {
			fmt.Fprintf(os.Stderr, "SARIF encode error: %v\n", err)
			return 1
		}
		fmt.Println(string(raw))
	} else if hasArg("--json") || hasArg("-j") || hasArg("--jsonl") {
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(r); err != nil {
			fmt.Fprintf(os.Stderr, "encode error: %v\n", err)
			return 1
		}
	} else {
		fmt.Print(renderAuditText(r))
	}
	return r.ExitCodeFor(hasArg("--strict"), failOn)
}

func main() {
	applyProjectDir()
	warnSettings()
	if hasArg("--completions") {
		os.Exit(runCompletions([]string{argValue("--completions")}))
	}
	if len(os.Args) > 2 && os.Args[1] == "completions" {
		os.Exit(runCompletions(os.Args[2:]))
	}
	if hasArg("--demo") && hasArg("--completions") {
		os.Exit(2)
	}
	if len(os.Args) > 1 && os.Args[1] == "skills" && len(os.Args) > 2 {
		switch os.Args[2] {
		case "import-remote":
			os.Exit(runImportRemoteSkill(os.Args[3:]))
		case "check-remote":
			os.Exit(runCheckRemoteSkills(os.Args[3:]))
		case "update-remote":
			os.Exit(runUpdateRemoteSkill(os.Args[3:]))
		}
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "history":
			os.Exit(runHistory(os.Args[2:]))
		case "restore":
			id := ""
			if len(os.Args) > 2 {
				id = os.Args[2]
			}
			os.Exit(runRestore(id))
		case "trust":
			os.Exit(runTrust(os.Args[2:]))
		case "explain":
			os.Exit(runExplain(os.Args[2:]))
		case "catalog":
			os.Exit(runCatalog(os.Args[2:]))
		case "support-bundle":
			os.Exit(runSupportBundle(os.Args[2:]))
		case "agent":
			os.Exit(runAgent(os.Args[2:]))
		}
	}
	if hasArg("--history") {
		os.Exit(runHistory(nil))
	}
	if hasArg("--restore") {
		os.Exit(runRestore(argValue("--restore")))
	}
	if hasArg("--trust") {
		os.Exit(runTrust(os.Args[1:]))
	}
	if hasArg("--registry-search") {
		os.Exit(runRegistry())
	}
	if hasArg("--registry-install") {
		os.Exit(runRegistry())
	}
	if hasArg("--stack-apply") {
		os.Exit(runStackApply())
	}
	if hasArg("--skills-outdated") {
		os.Exit(runSkillsOutdated())
	}
	if len(os.Args) > 2 && os.Args[1] == "canonical" && os.Args[2] == "validate" {
		os.Exit(runValidateCanonical())
	}
	if hasArg("--validate-canonical") {
		os.Exit(runValidateCanonical())
	}
	if (len(os.Args) > 1 && os.Args[1] == "doctor") || hasArg("--doctor") {
		os.Exit(runDoctor())
	}
	if (len(os.Args) > 1 && os.Args[1] == "check") || hasArg("--check") {
		os.Exit(runCheckProject())
	}
	if hasArg("--find-tool") {
		os.Exit(runFindTool(argValue("--find-tool")))
	}
	if hasArg("--sync-skills") || (len(os.Args) > 2 && os.Args[1] == "skills" && os.Args[2] == "sync") {
		os.Exit(runSyncSkills())
	}
	if len(os.Args) > 2 && os.Args[1] == "skills" && os.Args[2] == "outdated" {
		os.Exit(runSkillsOutdated())
	}
	// Audit is checked before the other flags so `toolkitbox --json --audit`
	// still produces the audit report rather than the full snapshot.
	if hasArg("--audit") || hasArg("audit") {
		os.Exit(runAudit())
	}
	// pre-parse flags before Bubble Tea (avoid flag pkg confusions with TUI keys)
	for _, a := range os.Args[1:] {
		switch a {
		case "--help", "-h", "help":
			printHelp()
			os.Exit(0)
		case "--version", "-v", "version":
			fmt.Printf("toolkitbox %s\n", version)
			os.Exit(0)
		case "--json", "-j", "--jsonl":
			os.Exit(dumpJSON())
		case "--export-canonical":
			sc := scanner.New()
			_ = sc.ScanAll()
			force := hasArg("--force")
			path, err := sc.ExportCanonical(force, hasArg("--project"))
			if err != nil {
				fmt.Fprintf(os.Stderr, "export-canonical: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf("Wrote canonical %s (%d servers)\n", path, len(sc.Snapshot().MCPServers))
			os.Exit(0)
		case "--sync-canonical":
			dry := hasArg("--dry-run")
			sc := scanner.New()
			_ = sc.ScanAll()
			res, err := sc.SyncCanonicalOptions(scanner.SyncOptions{
				Targets: splitCSV(argValue("--tools")),
				DryRun:  dry,
				Profile: argValue("--profile"),
			})
			if err != nil {
				fmt.Fprintf(os.Stderr, "sync-canonical: %v\n", err)
				os.Exit(1)
			}
			if hasArg("--diff") {
				if hasArg("--json") || hasArg("-j") {
					payload := struct {
						Scope   string               `json:"scope"`
						Profile string               `json:"profile,omitempty"`
						Counts  map[string]int       `json:"counts"`
						Changes []scanner.SyncChange `json:"changes"`
						Notes   []string             `json:"notes,omitempty"`
						Skipped map[string]string    `json:"skipped,omitempty"`
					}{
						Scope:   sc.CanonicalScope(),
						Profile: sc.LastSyncProfile(),
						Counts:  res,
						Changes: sc.LastSyncChanges(),
						Notes:   sc.LastSyncNotes(),
						Skipped: sc.LastSyncSkipped(),
					}
					enc := json.NewEncoder(os.Stdout)
					enc.SetIndent("", "  ")
					_ = enc.Encode(payload)
					os.Exit(0)
				}
				for _, c := range sc.LastSyncChanges() {
					fmt.Printf("%-10s %-6s %s\n", c.Tool, c.Action, c.Name)
				}
				for _, n := range sc.LastSyncNotes() {
					fmt.Fprintf(os.Stderr, "note: %s\n", n)
				}
				os.Exit(0)
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(res)
			os.Exit(0)
		case "--profile-list", "--profile-set", "--profile-use", "--profile-delete", "--tool-filter":
			if code := runProfileCLI(); code >= 0 {
				os.Exit(code)
			}
		}
	}
	if !isTTY() {
		fmt.Fprintln(os.Stderr, "toolkitbox: no TTY detected — dumping JSON (use --json | jq, or run in a real terminal)")
		os.Exit(dumpJSON())
	}
	// v2: alt-screen + mouse are declarative View fields (set in
	// Model.View), not program options. TTY input is automatic.
	var model app.Model
	if hasArg("--demo") {
		demoHome, cleanup, err := scanner.SetupDemoHome()
		if err != nil {
			fmt.Fprintf(os.Stderr, "demo setup failed: %v\n", err)
			os.Exit(1)
		}
		defer cleanup()
		model = app.NewDemo(demoHome)
	} else {
		model = app.New()
	}
	program := tea.NewProgram(model)
	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
