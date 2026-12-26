# Roadmap

Toolkitbox is a local-first terminal dashboard for MCP servers, skills, and
agents. The roadmap prioritizes safety and adapter correctness over adding
surface area.

## Now

- Adapter correctness matrix for all 26 agents: read, sync, toggle, undo,
  unknown-field preservation, and Windows/macOS/Linux checks
- First-run onboarding, actionable empty states, `toolkitbox --demo`, and
  clearer `doctor` next steps
- Trust-on-first-use for health probes with exact command/URL confirmation and
  changed-target warnings
- Skills-over-MCP import from the TUI, capability badges, remote/local skill
  collision audit, and read-only Claude plugin inventory
- Settings overlay with theme and appearance controls, transparent surfaces
  that match both dark and light terminals, and optional AI audit explainer
- Cross-platform CI matrix, govulncheck, CodeQL, and OpenSSF Scorecard

## Next

- Automated Homebrew tap and Scoop bucket updates from release checksums
- Shell completions for bash, zsh, and fish
- Richer demo assets and walkthroughs for GitHub Pages
- Optional registry providers beyond the official MCP Registry (token-gated)
- More skill security signals in the install picker before install

## Later

- AUR and winget manifests when there is user demand
- Additional agent adapters guided by official config schemas
- Community-requested workflows that keep toolkitbox local-first and avoid
  becoming a gateway or process supervisor

## Non-goals

- Running or proxying MCP servers in the background
- Cloud sync, telemetry, or accounts
- Auto-installing or auto-running skills from remote sources without explicit
  user action
