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
  toolkitbox --export-canonical   seed ~/.toolkitbox/canonical.json from current snapshot
  toolkitbox --sync-canonical [--dry-run]  push canonical → all tools
  toolkitbox --help       show this help
  toolkitbox --version    show version

Flags:
  --audit, audit          read-only findings report (human text; --json for JSON)
  --health                with --audit: probe every MCP server and report tool budget (runs commands / HTTP)
  --strict                with --audit: exit 1 when findings exist (for CI)
  --show-secrets          with --json: include raw env/header values (unsafe)
  --json, -j              JSON output to stdout (Snapshot: tools/mcpServers/skills/errors)
                          secrets are masked; --show-secrets includes raw values (unsafe)
  --export-canonical      create canonical.json (fails if exists; use --force)
  --sync-canonical        push canonical to tool configs
  --dry-run               with --sync-canonical: preview only
  --force                 with --export-canonical: overwrite
  --help, -h              help
  --version, -v           version

TUI keys:
  1-6/t/m/s/A/E/6 switch tabs (Tools/MCPs/Skills/Agents/Errors/Audit)   / filter   x/X mark/clear (MCP bulk)   a toggle marked/all   H health (MCPs)   S/Ctrl+S sync preview/apply   B marketplace   e edit error   : palette

TTY fallback:
  When stdout is not a TTY (piped), toolkitbox auto-dumps JSON instead of
  hanging. Use: toolkitbox --json | jq .

Env:
  NO_COLOR=1              disable colors (respects lipgloss)
  TOOLKITBOX_THEME=name   palette: storm (default), catppuccin-mocha, tokyonight, nord
  TOOLKITBOX_FOLLOW_BG=0  pin startup palette (ignore live terminal bg probes: Warp)
  EDITOR                  used with 'e' in Errors tab to open failing config
  TOOLKITBOX_ALLOW_COMMENT_STRIP=1  allow stripping // comments on toggle (unsafe)

`, version, 17)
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

	opts := audit.Options{}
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
	r := audit.Build(snap, opts)
	if opts.Baseline != nil {
		if err := baseline.Save(config.UserHome(), opts.Baseline); err != nil {
			fmt.Fprintf(os.Stderr, "baseline save: %v\n", err)
		}
	}

	if hasArg("--json") || hasArg("-j") || hasArg("--jsonl") {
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
	return r.ExitCode(hasArg("--strict"))
}

func main() {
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
			path, err := scanner.ExportSnapshotToCanonical(config.UserHome(), sc.Snapshot(), force)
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
			res, err := sc.SyncCanonical(nil, dry)
			if err != nil {
				fmt.Fprintf(os.Stderr, "sync-canonical: %v\n", err)
				os.Exit(1)
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(res)
			os.Exit(0)
		}
	}
	if !isTTY() {
		fmt.Fprintln(os.Stderr, "toolkitbox: no TTY detected — dumping JSON (use --json | jq, or run in a real terminal)")
		os.Exit(dumpJSON())
	}
	// v2: alt-screen + mouse are declarative View fields (set in
	// Model.View), not program options. TTY input is automatic.
	program := tea.NewProgram(app.New())
	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
