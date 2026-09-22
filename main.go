package main

import (
	"encoding/json"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"
	"github.com/toolkitbox/toolkitbox/internal/app"
	"github.com/toolkitbox/toolkitbox/internal/config"
	"github.com/toolkitbox/toolkitbox/internal/scanner"
)

var version = "dev"

func isTTY() bool {
	return term.IsTerminal(os.Stdout.Fd()) && term.IsTerminal(os.Stdin.Fd())
}

func printHelp() {
	fmt.Printf(`toolkitbox %s — TUI for managing AI skills & MCPs across %d tools

Usage:
  toolkitbox              launch TUI (requires TTY)
  toolkitbox --json       dump snapshot as JSON (works piped)
  toolkitbox --export-canonical   seed ~/.toolkitbox/canonical.json from current snapshot
  toolkitbox --sync-canonical [--dry-run]  push canonical → all tools
  toolkitbox --help       show this help
  toolkitbox --version    show version

Flags:
  --json, -j              JSON output to stdout (Snapshot: tools/mcpServers/skills/errors)
  --export-canonical      create canonical.json (fails if exists; use --force)
  --sync-canonical        push canonical to tool configs
  --dry-run               with --sync-canonical: preview only
  --force                 with --export-canonical: overwrite
  --help, -h              help
  --version, -v           version

TUI keys:
  1-5/t/m/s/A/E switch tabs (Tools/MCPs/Skills/Agents/Errors)   / filter   x/X mark/clear (MCP bulk)   a toggle marked/all   H health (MCPs)   S/Ctrl+S sync preview/apply   B marketplace   e edit error   : palette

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

func main() {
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
