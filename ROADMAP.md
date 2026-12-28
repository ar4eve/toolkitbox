# Roadmap

Toolkitbox is a local-first terminal dashboard for MCP servers, skills, and
agents. The roadmap prioritizes safety and adapter correctness over adding
surface area.

## Now

- Adapter correctness matrix for all 26 agents: read, sync, toggle, undo,
  unknown-field preservation, spaced/Unicode home paths, and Windows/macOS/Linux
  checks
- Windows-safe skill sync with managed-copy fallback when symlinks are denied
- Redacted `support-bundle` diagnostics and catalog offline/concurrent search
- First-run onboarding, actionable empty states, `toolkitbox --demo`, and
  clearer `doctor` next steps
- Trust-on-first-use for health probes with exact command/URL confirmation and
  changed-target warnings
- Skills-over-MCP import from the TUI, capability badges, remote/local skill
  collision audit, and read-only Claude plugin inventory
- Settings overlay with theme and appearance controls, transparent surfaces
  that match both dark and light terminals, and optional AI audit explainer
- Unified catalog search over the Official MCP Registry and skills.sh with
  TTL cache, attribution, pinned MCP installs, and external directory links
- Agensi remote preset and recipes, gateway endpoint audit detection, and
  companion CLI awareness in doctor
- Cross-platform CI matrix, govulncheck, CodeQL, and OpenSSF Scorecard
- Windows scanner/adapter CI, parser/secret fuzz smoke, and dependency-license CI
- Build provenance attestations, checksum-pinned nfpm tooling, and doctor
  install-source/update hints
- Capability-first MCP summaries, service seams with deterministic fakes,
  incremental config parsing, and model-based undo/restore safety tests
- Agent onboarding prompt plus `agent setup` installation command with conflict
  preview, snapshots, backups, and undo
- Remote skill trust review gates (digest, permissions, injection/command/script
  scans, explicit trust)
- Docker MCP Catalog and GitHub MCP Registry providers, recent catalog
  searches, and richer offline catalog browsing in the TUI
- Automated release notes from CHANGELOG, per-repo packaging deploy keys, and
  clean-machine install.sh/Homebrew/Scoop smoke tests
- Real-world sanitized adapter fixtures and legacy Zed env preservation fix
- First-run doctor/welcome/empty-state guidance improvements

## Next

- Optional trust enrichment from MCP Census or Glama with attribution
- Gateway JSON import/export formats where documented, beyond the current endpoint recipe and audit detection
- Richer remote-skill diff/update flow when a canonical imported skill changes upstream
- Catalog search pagination and deterministic sort/filter controls

## Later

- AUR and winget manifests when there is user demand
- Additional agent adapters guided by official config schemas
- Community-requested workflows that keep toolkitbox local-first and avoid
  becoming a gateway or process supervisor

## Non-goals

- Running or proxying MCP servers in the background
- Hosting or scraping our own public registry index
- Paid skill checkout, balances, or MCP tool execution
- Cloud sync, telemetry, or accounts
- Auto-installing or auto-running skills from remote sources without explicit
  user action
