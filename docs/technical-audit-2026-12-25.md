# Toolkitbox Technical Audit

Date: 2026-12-25
Scope: source, tests, build/CI/release, dependency health, live config/client compatibility, market and product usefulness.
Method: code read of all packages, `go test ./...`, `go test -cover ./...`, `go vet ./...`, `go list -m -u all`, `govulncheck ./...`, sandboxed temp-HOME CLI runs, temporary probe tests (removed after use), live skills.sh API check, and current (Dec 2026) vendor documentation plus web research.

No files in the repo were changed except adding this report.

## 1. Verdict

Toolkitbox is a genuinely useful idea with solid TUI engineering, but the "17 tools, safe toggles, canonical sync" promise is not true today. Several tool formats are scanned or written incorrectly, including the two most important cases checked: Claude Code local-scope servers and OpenCode V2. Canonical sync writes one generic JSON/YAML/TOML shape to every tool, which silently produces configs that most clients will ignore.

The strongest product position remains local-first hygiene and observability (audit, drift, secret exposure, health, undo), not generic config sync. That position is more defensible now than the original docs claimed: 2026 research quantifies the "tools tax" at 10k-60k tokens per turn, MCP reference servers fixed 35 security advisories in December 2026 alone, and config sync is crowded (mcp-linker, Plexus, Wasla, AgentSync, mcp-sync, mcp-sync CLIs, skills CLI).

Current status: strong prototype, not yet a trustworthy release. Distribution is still absent: `ar4eve/toolkitbox` returns 404 publicly, there are 0 tags, origin is 11 commits behind local main, and release binaries would print `dev` for `--version` because the workflow never injects the version.

## 2. Project snapshot

| Metric | Value |
|---|---|
| Language | Go (module `github.com/ar4eve/toolkitbox`), go.mod requires Go 1.25.8 |
| Size | 9,071 non-test Go lines, 3,900 test Go lines |
| Packages | `main`, `internal/audit`, `internal/baseline`, `internal/config`, `internal/scanner`, `internal/secrets`, `internal/app`, `internal/ui/styles` |
| Tests | All pass; `go vet` clean |
| Coverage | audit 96.7%, secrets 100%, styles 72.9%, baseline 72.5%, scanner 70.5%, app 61.3%, config 0%, main 25% |
| Tools modeled | 17 (Claude Code, OpenCode, Cursor, Gemini CLI, Codex, Cline, Windsurf/Devin Desktop, Qwen Code, Continue.dev, Amazon Q, Goose, Trae, Zed, Crush, Kilo Code, Roo Code, Copilot CLI) |
| CLI | TUI, `--json`, `--audit`, `--audit --health`, `--strict`, `--export-canonical`, `--sync-canonical`, `--dry-run` |
| Local Go toolchain | go1.27.5 (go.mod pins 1.25.8; CI reads go.mod) |

What is well built: atomic writes, backup rotation, comment refusal for JSONC, YAML node-based edits for toggles, structured audit output, secret masking in inspect, cell-width-aware TUI layout, keyboard registry/help single sourcing, undo records, baseline health tracking, and a clear separation between read-only audit and opt-in command execution.

## 3. Priority 0 findings (correctness and trust)

These were reproduced with sandboxed temp homes/tests or verified against current vendor docs. They are ordered by user impact.

### 3.1 Claude Code: default local scope is invisible and toggles write ignored keys

Sources: `internal/scanner/scanner.go` (`findRootKey` parses top-level only), `internal/config/types.go:98-111` (`StateList{ListKey: "disabledMcpServers"}` with empty `ParentKey`), `internal/config/project.go:13` (`.mcp.json` mapped to claude), `internal/scanner/write.go:33-85` and `applyStateList`.

Current Claude Code docs (docs.claude.com/en/docs/claude-code/mcp-servers) state:

- Local scope is the default. Servers added with plain `claude mcp add` are stored in `~/.claude.json` under that project's path (`projects["<path>"].mcpServers`), not top-level `mcpServers`.
- Disabling a server records the choice per project in `~/.claude.json` (`projects["<path>"].disabledMcpServers`, per official docs and `jq '.projects[$p].disabledMcpServers'` guidance).
- Project servers in `.mcp.json` are rejected/approved through `disabledMcpjsonServers` / `enabledMcpjsonServers` in settings files, which are a different mechanism from `disabledMcpServers`.

Impact: toolkitbox misses local-scope Claude servers entirely (probably the majority of a user's Claude entries), and its toggle writes `disabledMcpServers` at the top level of `~/.claude.json` or into `.mcp.json`, where Claude Code does not consult it. For a tool whose top user is Claude Code, this breaks the core toggle workflow.

Fix direction: model Claude scopes explicitly. Scan `~/.claude.json` top-level `mcpServers` (user scope) and `projects["<path>"].mcpServers` (local scope); map project `.mcp.json` to settings-based `disabledMcpjsonServers` in `.claude/settings.local.json` or `.claude/settings.json`, not `disabledMcpServers` inside `.mcp.json`. Add fixture tests from the official docs.

### 3.2 OpenCode V2: scanning works, toggling fails, canonical output is wrong shape

Verified with a temp-home test: an `opencode.json` using the documented V2 shape

```json
{"mcp":{"servers":{"foo":{"type":"local","command":["npx","-y","x"],"disabled":false}}}}
```

scans as one enabled server, then `ApplyMCPToggle("opencode","foo",false)` returns `server entry not found`. Cause: `setServerEnabled` (`internal/scanner/write.go:33-85`) only handles a flat root map and never descends into `mcp.servers`, while scanning does (`internal/scanner/scanner.go:286-302`).

Additional OpenCode V2 problems verified against opencode.ai/docs/mcp-servers:

- V2 says "Use `disabled`, not an `enabled` field". Toolkitbox has `DisabledKey: false` for OpenCode, so disabling writes `enabled: false` (ignored by V2) and leaves the server connected.
- V2 local servers require `type: "local"`, `command` as an array, and `environment` (not `env`). Canonical sync writes `command` as a string plus `args`, uses `env`, omits `type`, and writes a `mcpServers` root for new files.

### 3.3 Canonical sync writes a generic shape to every tool and breaks most aliases

Reproduced by running `--sync-canonical` on an empty temp HOME. Created files showed:

| Tool | What toolkitbox wrote | What the client expects | Effect |
|---|---|---|---|
| OpenCode | root `mcpServers`, string `command`, `env`, no `type` | `mcp.servers.<name>`, `type`, array `command`, `environment`, `disabled` | Server ignored |
| Kilo Code | root `mcpServers` | `mcp` root | Server ignored |
| Crush | root `mcpServers` | `mcp` root | Server ignored |
| Windsurf / Devin Desktop | remote `url` | `serverUrl` for remote | Remote server ignored |
| Gemini CLI | remote `url` | `httpUrl` for streamable HTTP; `url` means SSE | Wrong or failing transport |
| Qwen Code | remote `url` | `httpUrl` for streamable HTTP | Wrong or failing transport |
| Goose | `command`, `env`, `url`, no `type`/`name` | `extensions` entries with `cmd`, `envs`, `uri`, `type`, `name` | Server ignored or rejected |
| Codex | `headers` | `http_headers` / `env_http_headers` / `bearer_token_env_var` | Auth missing |
| Zed | adds `enabled` key | `context_servers` with `command`/`url`/`headers`; no documented `enabled` | Extra unknown field, possibly rejected by schema |

Sources: `internal/scanner/canonical.go:90-134` (`defaultRootForTool`, `canonicalEntry`), `189-382` (`SyncCanonical`). The parser accepts aliases (`parseServerEntry`), which hides the problem inside toolkitbox because it reads back its own wrong keys as valid; real clients do not.

Fix direction: replace the single generic writer with a per-tool adapter that owns root key, nesting, field names, transport type, state key, and list/map shape. Drive it from declarative specs and add golden-file tests per tool. This is the single highest-leverage refactor.

### 3.4 Canonical sync creates configs for uninstalled tools

`SyncCanonical` defaults to every entry in `ToolDefinitions` and, when a config does not exist, creates directories and a new file (`canonical.go:213-235`, `365-373`). The temp-home run created configs for all 17 tools, including `.cline`, `.roo`, `.trae`, `.config/Code`, `.aws/amazonq`. Because `IsInstalled` is true when the config file exists (`types.go:404-406`), after one sync toolkitbox reports all 17 tools as installed.

Fix: target installed tools or existing config files by default. Creating a new tool config should require an explicit flag and confirmation.

### 3.5 Canonical sync destroys TOML/YAML comments and forces everything enabled

- Comment guard only covers JSON/JSONC (`canonical.go:247-250`). Verified: a `#` comment in Codex `config.toml` and Goose `config.yaml` was deleted on sync. `yaml.Marshal(map)` and `toml.Marshal(map)` cannot preserve comments. This contradicts the README safety model ("commented configs are never rewritten").
- `entryMatchesCanonical` / `entryEnabled` count disabled state as drift, and `ensureEnabledState(data, def, name)` always enables (`canonical.go:273-285`). Pushing canonical re-enables servers a user intentionally disabled in one tool. Verified by code path; dry-run reports these as changes.

Fix: use comment-preserving AST edits (YAML nodes already used for toggles; for TOML use a comment-aware editor or refuse when comments exist), and decide explicitly whether canonical owns enable-state. A safer default is to sync definition only and preserve per-tool enabled state unless a `--force-state` flag is passed.

### 3.6 Scope collisions: project and global servers share one identity

`findMCPServer` matches on tool + name only (`scanner.go:643-650`). Project servers are appended and sorted after global ones, so the global row is always found first. Verified: with `~/.claude.json` and repo `.mcp.json` both defining `shared`, calling toggle for `shared` edited the global file; the project file stayed untouched. The same identity problem exists in:

- marks (`markKey(tool,name)` in `internal/app/ux.go:11-12`, `markedRefs` map overwrite)
- bulk toggle scope resolution (`ApplyBulkToggle` uses full server records, so it is safer, but marks still collapse duplicates)
- health results (`SetHealth` matches tool+name and updates every scope)
- baseline keys (`tool|name` in `internal/baseline/baseline.go:96`)
- project skill/agent dedupe by path is fine, but tool MCPServers merging appends duplicates with the same name

Fix: identity must be tool + source path (or explicit scope id). Thread the full server (with `SourcePath` and `Scope`) into toggle, mark, health, and baseline keys.

### 3.7 Health probe violates the MCP lifecycle and reports failures as healthy

Verified with a fake stdio server. `healthCheckStdio` (`internal/scanner/health.go:128-210`) writes `initialize` and `tools/list` back-to-back, never waits for the initialize response, and never sends `notifications/initialized`. Test log showed:

```
{"jsonrpc":"2.0","id":1,"method":"initialize", ... "protocolVersion":"2024-11-05"}
{"jsonrpc":"2.0","id":2,"method":"tools/list", ...}
```

No `notifications/initialized` was sent. A strict server that rejects pre-initialization requests returned a JSON-RPC error, and the probe still returned `{Status: "ok", Message: "241 bytes"}`. A server that replied with errors to every request also returned `Status: ok` (`132 bytes`). Cause: any stdout bytes count as success (`health.go:198-201`).

Other health issues:

- Protocol version is hard-coded `2024-11-05`; the current MCP spec is `2026-07-28` (confirmed current as of Dec 2026; next release targeted 2027-03-30).
- Remote GET fallback drops the configured auth headers (`health.go:54-56` calls `healthCheckRemoteGet(url)` with no headers), so authenticated SSE servers fail.
- Remote probes only POST `initialize`; they never call `tools/list`, so remote servers always contribute 0 tools to `audit --health` tool budgeting.
- `readHandshake` can leave a reader goroutine blocked on an unbuffered channel after early return (`health.go:232-278`). Minor leak per probe.
- Health results are not persisted for the TUI; pressing `r` clears them. Only `audit --health` writes `health-baseline.json`.

Fix: implement a proper initialize -> wait -> `notifications/initialized` -> `tools/list` state machine with JSON-RPC error inspection; treat "bytes received without a valid MCP result" as `unknown`/`fail`, not `ok`; negotiate `2026-07-28`; pass headers on every request; count remote tools.

### 3.8 Sync preview: Ctrl+S cannot apply

Verified with a key-routing test: with `showSync = true`, pressing `ctrl+s` sets `showSync = false`, leaving `statusMsg` and `errorMsg` empty and applying nothing. Cause: `handleKey` sends non-esc keys to `overlayFallback`, and `overlayFallback` closes `showSync` on any key (`internal/app/dialog.go:146-149`). `sync.apply` is a base-layer binding (`internal/app/command.go:150-151`), unreachable while the modal preview is open. The preview hint and README both promise `ctrl+s apply`.

Fix: handle `ctrl+s` as an explicit overlay binding for `overlaySync`, and add a test that preview then ctrl+s applies.

### 3.9 Undo history is discarded on every rescan, including after canonical sync

`scanCmd` always constructs a new scanner (`internal/app/model.go:251-259`) and `scanDoneMsg` replaces `m.sc` (`model.go:284-289`). Undo history lives on the Scanner struct. Therefore `r` (rescan), editor exit, and crucially `syncApply` (which rescans immediately, `command.go:360-377`) all drop history. Undo after a canonical sync cannot work even though backups exist on disk.

Fix: keep one Scanner and rescan in place (preserve `history`), or store undo history on the Model / a persistent undo log under `~/.toolkitbox`.

### 3.10 Secret detection false positives and gaps

Verified with `secrets.LooksLikeSecret`:

- `Authorization: "Bearer ${GITHUB_TOKEN}"` returns `true` (flagged as an error finding), as does `"Bearer $GITHUB_TOKEN"` and `"Bearer ${API_KEY}"`. This is the correct pattern the README says should not be flagged. Cause: `isPlaceholder` only treats a value as a reference when the entire trimmed value starts with `${` or `$` (`internal/secrets/secrets.go:45-64`).
- Detection only inspects `env` and `headers`. `Args` and `URL` are not checked or masked, so `--api-key ghp_...` in `command` args appears raw in `--json`, inspect (`detail.go:377`), and drift breakdowns. Backup files are written 0644 inside a 0755 directory (`write.go:288-303`, `config/types.go:430-432`) regardless of the original config's mode, so secret-bearing backups are world-readable on multi-user machines.

Fix: strip/ignore embedded `${VAR}` / `$VAR` / `{env:VAR}` references before checking and masking (while preserving legitimate API-key prefix detection for literal values); cover args and query strings; preserve source file permissions for backups and create backup dir 0700.

### 3.11 Marketplace result mapping does not match the live skills.sh API

Live check: `GET https://skills.sh/api/search?q=git&limit=3` returns HTTP 200 with:

```json
{"skills":[{"id":"github/awesome-copilot/git-commit","source":"github/awesome-copilot","skillId":"git-commit","name":"git-commit","installs":50758}, ...]}
```

`MarketplaceItem` (`internal/scanner/marketplace.go:13-19`) expects `description`, `installCmd`, `repo`, `source`. Only `name` and `source` are present in the real response, so the overlay renders names with empty descriptions and never shows an install command, despite the UI hint "install cmd shown per skill". There is also no action to install a result, and no test covers the live shape.

Fix: decode `installs`, `id`, `skillId`; build the real install command from `source` + `skillId` (`npx skills add <source> --skill <skillId>`, per skills.sh CLI docs). Add an install action via `tea.ExecProcess` with confirmation, then rescan.

### 3.12 Release and distribution are still not shippable

Verified:

- `git ls-remote origin` HEAD is `f7a1801` (11 commits behind local main). GitHub API reports the repo 404 and `ar4eve` has 0 public repos.
- 0 tags exist, so the release workflow has never run.
- `.github/workflows/release.yml` builds with `go build` and never sets `-ldflags "-X main.version=..."`; `version` stays `"dev"`. README install/download commands will not work until the repo is public with a tag/release.
- Release workflow omits Windows builds even though the Makefile has them; no checksums; no brew/scoop/winget packaging.

## 4. Dependencies, freshness and security

All direct dependencies are used and relevant to the product. The Charm v2 generation is consistent and appropriate for a Go 1.25+ TUI. Nothing is dead weight except `samber/lo`, which is used only for small helpers (`CountBy`, `Filter`, `Keys`) that standard loops could replace if the team wants fewer deps.

### 4.1 Vulnerabilities (govulncheck, reachable)

| ID | Module | Found | Fixed | Trace |
|---|---|---|---|---|
| GO-2026-5970 | golang.org/x/text | v0.24.0 | v0.39.0 | main.go:237 via fmt.Fprintln (infinite loop on invalid input) |
| GO-2026-5320 | github.com/yuin/goldmark | v1.7.8 | v1.7.17 | internal/scanner/preview.go:87 via glamour markdown rendering (XSS class) |

The goldmark path matters: previews render external skill/agent markdown files and marketplace-installed content in the terminal renderer. Upgrade glamour and the indirect goldmark at minimum. `govulncheck` also reports 9 more vulnerabilities in imported packages and 11 in required modules not currently reachable.

### 4.2 Outdated dependencies

| Dependency | Current | Latest (Dec 2026) |
|---|---|---|
| charm.land/bubbletea/v2 | v2.0.9 | v2.4.1 |
| charm.land/bubbles/v2 | v2.2.1 | v2.2.2 |
| charm.land/lipgloss/v2 | v2.0.6 | v2.1.1 |
| charm.land/glamour/v2 | v2.0.1 | v2.1.0 |
| charm.land/huh/v2 | v2.0.3 | v2.0.3 (current) |
| pelletier/go-toml/v2 | v2.4.3 | current |
| samber/lo | v1.53.0 | current |
| gopkg.in/yaml.v3 | v3.0.1 | latest is still v3.0.1; upstream is maintenance mode |
| golang.org/x/text (indirect) | v0.24.0 | v0.45.0 (security fix at v0.39.0) |
| golang.org/x/net (indirect) | v0.39.0 | v0.65.0 |
| golang.org/x/sys (indirect) | v0.47.0 | v0.51.0 |
| golang.org/x/sync (indirect) | v0.22.0 | v0.25.0 |
| alecthomas/chroma/v2 (indirect) | v2.14.0 | v2.27.0 |
| yuin/goldmark (indirect) | v1.7.8 | v1.8.8 (security fix at v1.7.17) |

Recommendation: bump the Charm stack (bubbletea v2.4.1, lipgloss v2.1.1, bubbles v2.2.2, glamour v2.1.0), run `go get -u ./...`, then re-run tests and `govulncheck`. YAML v3 is acceptable short term because the toggle path depends on node editing; long term, track a maintained fork or move to a YAML library with comment-preserving nodes. TOML comment preservation needs a different library or surgical text edit, since go-toml v2 drops comments on marshal.

## 5. Other bugs and hardening opportunities

1. `audit --strict` exits 1 on informational `auth_required` findings (`internal/audit/audit.go:76-81`), so CI fails on healthy OAuth-protected servers. Only `error`/`warning` should fail strict, or add `--strict-level`.
2. `audit.Build` ignores `opts.Now` for `GeneratedAt` (`audit.go:86-91`).
3. `audit --health` probes every server sequentially with 6-8s timeouts (`health.go`); 30 dead servers can take minutes. Use bounded concurrency (e.g. 4-8 workers) and a shared timeout.
4. `ToggleMCPsInFile` re-serializes JSON with `encoding/json`, reordering keys and normalizing formatting (`write.go:442-451`). Combined with comment refusal this makes diffs noisy and breaks "minimal edit" expectations. Consider surgical/AST edits or a JSONC editor that preserves layout for must-edit cases.
5. Claude local/state scoping also affects `ApplyToolWideToggle` and `ApplyBulkToggle`, which write `disabledMcpServers` into a project `.mcp.json` when Claude project entries are toggled (`write.go` + project source path logic). That key is not part of Claude's project approval mechanism.
6. `dialog.go:44` declares an unused package-global `overlayStack`; overlay open/close state lives on the Model, so this is dead code and a race hazard if ever used.
7. View overlay priority (`views.go:82-93`: palette, help, confirm, detail, market, sync) does not match `topOverlay` priority (`dialog.go:73-89`: palette, detail, market, sync, help, confirm). If two overlays are ever open, rendering and key handling target different layers.
8. Inspect overlay hint says "space toggles · H health-checks", but any key dismisses the detail overlay (`dialog.go:138-141`). Likewise sync/help/market close on any key. Either implement those keys inside the overlay or fix the hint.
9. In `requestEdit` (`command.go:390-393`), when `errorMsg` is set on a non-Errors tab, pressing `e` replaces the error message with a generic "config contains comments..." message, which can mislead about the actual failure.
10. `search.submit` for marketplace sets `marketQuery` to an empty query when the user submits blank, while `SearchMarketplace` internally substitutes "popular"; empty result state then says `No results for ""`.
11. Health checks are not persisted in the TUI; any rescan clears them. The baseline file only helps CLI `audit --health`. Persisting last results (or wiring CLI baseline into the TUI) would make the health column trustworthy over time.
12. `--json` masks env/header values but not args/URLs (see 3.10); `audit` findings include severity info for OAuth; explore `--mask-all` or redact-by-default for all secret-bearing fields.

## 6. Test coverage gaps

The tests that exist are good unit tests (audit 96.7%, secrets 100%), but they encode the current assumptions. Missing contract tests would have caught every P0 above:

- Golden fixture per client, taken from current official docs, asserting scan, toggle on/off, and canonical write shapes (map vs list, root key, nested `mcp.servers`, state key, transport fields).
- Claude Code: top-level user scope, `projects[path]` local scope, `.mcp.json` approval lists.
- OpenCode V2 toggle test.
- Canonical sync: comment preservation (TOML/YAML), uninstalled-tool targeting, enable-state preservation, idempotency against real client-format fixtures.
- Scope collision test (global + project same server name) across toggle/marks/health/baseline.
- Health probe against a strict MCP state machine and against JSON-RPC error responses.
- Marketplace decode test using the real skills.sh response shape.
- Undo history survives rescan and sync apply.
- `internal/config` currently has 0% coverage despite holding all 17 tool definitions and path logic.

## 7. Web check: terminology, pain points, and product usefulness in Dec 2026

Terms refreshed from current sources:

- MCP specification current version is `2026-07-28` (stateless core, no protocol-level sessions or `Mcp-Session-Id`, cacheable list results, header-based routing, multi round-trip requests, extensions framework). Next release targeted 2027-03-30; no spec change in December 2026. Toolkitbox's probes still speak `2024-11-05`.
- Agent Skills is an open standard centered on `SKILL.md` (ported into the Linux Foundation / Agentic AI ecosystem), supported by ~40 agents. skills.sh documents `npx skills add <source> --skill <skill>` and a growing client list (Claude Code, Cursor, Codex, Copilot, Windsurf, Gemini, Cline, Goose, Kilo, OpenCode, Roo, Trae, and others). MCP itself now has a formal Skills extension in its 2026 extensions matrix, so "skills are only files" is no longer the whole picture.
- Client churn is real: Windsurf is now also shipped as Devin Desktop; OpenCode V2 moved servers under `mcp.servers` and changed disable semantics; Claude Code has three MCP scopes with different storage.

Pain points confirmed by 2026 sources:

- Tool/context tax: 2026 papers ("Tool Attention", JSPLIT, RAG-MCP) measure 10k-60k tokens per turn in realistic multi-server setups; arXiv 2604.21816 reports 47k tokens/turn at 120 tools and documents degradation as context utilization rises. The 2026-07-28 spec's stateless core and extensions (lazy loading, multi round trips) target this, but local tooling still has no easy "you are loading N tools, here is the cheapest subset" loop. This is toolkitbox's best differentiator if the tool count is real (currently remote servers count 0).
- Security: 35 advisories fixed in MCP reference servers between Dec 5 and Dec 18, 2026 (32 on Dec 5, 5 critical), plus registry releases and secret-leak reports. Local secret scanning + masking is valuable, but the false positives and args/URL gaps undermine confidence.
- Broken/stale servers: cold starts, auth walls, silent tool disappearance. Health checks + regression baselines are the right answer, but current probe semantics report "ok" for erroring or non-MCP processes.
- Sync is table stakes: direct competitors now include mcp-linker (desktop app, built-in marketplace, one-click sync, paid multi-client tier), Plexus Agent Config, Wasla, AgentSync, mcp-sync, and native CLIs (`claude mcp add`, `opencode mcp add`, `codex mcp add`). The old market doc's recommendation still holds: stop leading with sync, lead with local-first hygiene/audit/observability.

Product usefulness verdict:

- Useful today as an idea and as an audit/hygiene tool: yes. The audit output, backups, undo model, and zero-config local approach match real, unmet developer pain better than sync does.
- Useful today as a 17-tool config manager: not yet. Claude Code local scope, OpenCode V2 toggles, canonical format drift, and scope collisions are too central to ship without fixes; the marketplace view is currently name-only. A user trying two frequent workflows (toggle a server, sync a remote server) will hit broken behavior quickly.
- Best next moves: (1) make per-tool adapters and scope identity correct with golden fixtures, (2) make health/audit truthful (real handshake, error semantics, args/URL secret coverage), (3) fix the small UX bugs (ctrl+s overlay, undo history, marketplace mapping/install), (4) upgrade vulnerable/outdated deps, (5) actually publish v0.1.0 and inject version in releases. After that, add token estimates per server (schema-size based) and project profiles to own the "agent context hygiene" niche while ToolHive and others own enterprise governance.

## 8. Suggested repair order

1. Identity and scope model: `Scope`, `SourcePath`, and client-specific scope (Claude local/user/project) everywhere; unique IDs for toggles, marks, health, baseline.
2. Per-tool adapter layer for reading, toggling, and canonical writing; remove the generic `canonicalEntry` path; add golden contract tests from docs.
3. Canonical sync safety: only target installed tools by default, preserve comments in JSON/YAML/TOML or refuse, do not force enable state, dry-run matches apply.
4. Health protocol v2: proper initialize/initialized/tools/list, protocol `2026-07-28`, error-aware status, remote tools/list, headers on fallback, bounded concurrency in audit.
5. Secrets: embedded reference handling, args/URL coverage, 0700 backup dir/0600 backup mode.
6. UI routing fixes: ctrl+s in sync overlay, undo history across rescans, overlay precedence, inspect hints.
7. Marketplace: real API fields + install action (`npx skills add <source> --skill <skillId>`) with confirmation/rescan.
8. Dependency and release hygiene: upgrade Charm + goldmark/x/text, re-run govulncheck; release workflow ldflags version + Windows + checksums; make repo public, push, tag v0.1.0.

## 9. Verification commands run

```
go test ./...                    # all pass
go test -cover ./...             # coverage table above
go vet ./...                     # clean
go list -m -u all                # outdated modules listed above
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
git ls-remote origin             # f7a1801, 11 commits behind local main; 0 tags
curl https://skills.sh/api/search?q=git&limit=3   # 200, JSON shape documented above
```

Temporary probe tests (created under internal/*/zz_audit_*_test.go and removed after running) verified OpenCode V2 toggle failure, canonical new-file roots, project/global toggle collision, strict health handshake behavior, error-as-ok health probe, ctrl+s overlay routing, and secret false positives. Sandboxed CLI runs under a temp HOME verified comment loss, wrong alias fields, and creation of configs for all 17 tools.

## 10. Resolution status (fixed after the audit)

All P0 findings in this report were fixed in the working tree, with regression tests added:

- Claude Code: scans user, local (`projects["<cwd>"].mcpServers`), and project (`.mcp.json`) scopes; toggles write `projects["<cwd>"].disabledMcpServers` or `.claude/settings.local.json` `disabledMcpjsonServers`; `.mcp.json` is never rewritten by a toggle.
- OpenCode: V2 toggles edit `mcp.servers.<name>` with `disabled`; V1 uses `enabled`; canonical sync writes `type`, array `command`, `environment`, and the `mcp.servers` root.
- Canonical sync: per-tool adapters write Windsurf `serverUrl`, Gemini/Qwen `httpUrl` (or `url` for `/sse`), Goose `cmd`/`envs`/`uri` + `type`/`name`, Codex `http_headers`/`env_http_headers`/`bearer_token_env_var`, Kilo/Crush `mcp` root, Continue list shape; only installed tools are targeted by default; commented JSON/JSONC/YAML/TOML configs are skipped and reported in the preview; per-tool enable state is preserved; `ExportSnapshotToCanonical` keeps headers.
- Identity: server keys include tool + scope + source path + name across toggles, marks, health, and baselines; Claude local/user/project rows no longer collide.
- Health: proper `initialize` → response → `notifications/initialized` → `tools/list` lifecycle, protocol `2026-07-28`, JSON-RPC errors and non-MCP output fail, remote tools/list counted, session header honored, GET fallback keeps auth headers, reader goroutine leak fixed, health results survive rescans, audit probes run with bounded concurrency.
- Secrets: embedded references such as `Bearer ${TOKEN}` are not flagged; args and URL query/userinfo are detected, masked in `--json` and inspect; backups are 0600 in 0700 dirs; canonical.json is 0600.
- UI/CLI: `ctrl+s` applies from the sync preview; undo history survives rescans (including sync apply); marks are scope-aware; overlay render priority matches key priority; misleading hints/messages fixed; marketplace decodes the live API shape, shows installs/install command, and can install a selected skill after confirmation; `--json` snapshot keys match the documented schema; `audit --strict` ignores info findings; `GeneratedAt` honors `Options.Now`.
- Dependencies/release: Charm stack, goldmark, x/text, and transitive deps upgraded; `govulncheck` reports no vulnerabilities; Go directive is 1.26.0; release workflow injects `-ldflags -X main.version=...`, builds Windows binaries, and publishes checksums; CI runs `go vet`.

Still external to the working tree: the repo is not public, has 0 tags, and origin is behind local main, so install/release links stay dead until the repo is made public, pushed, and tagged.
