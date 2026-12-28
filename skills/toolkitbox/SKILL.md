---
name: toolkitbox
description: Inspect and manage MCP servers, skills, and agents across coding tools with toolkitbox.
---

# toolkitbox

Use toolkitbox for read-only diagnosis and safe config changes across Claude Code, Codex, Cursor, Copilot, Gemini, OpenCode, and other clients.

## Read-only checks (safe to run anytime)

```bash
toolkitbox --json                 # full snapshot (secrets masked)
toolkitbox audit --json           # drift, secrets, skills/agents, risky configs
toolkitbox audit --health --json  # opt-in: runs server commands / HTTP probes
toolkitbox audit --sarif          # SARIF 2.1.0 for code scanning
toolkitbox audit --fail-on warning  # explicit CI failure threshold
toolkitbox doctor --tool cursor --json
toolkitbox check --project        # exit 1 on MCP drift from repo canonical
toolkitbox --validate-canonical
toolkitbox --find-tool create_issue
toolkitbox history --json
toolkitbox trust status --json
toolkitbox skills outdated --json
```

- `--json` output is stable and secret values are masked. Never print raw secret values.
- `audit` without `--health` does not execute server commands or make network requests.
- `doctor --tool <name>` explains missing configs, parse errors, disabled servers, unset `${VAR}` refs, missing commands, and health state. `doctor` also lists companion CLIs (mcporter, mcpm, mcpjungle, docker) and never invokes them.
- `audit` may emit informational `gateway_endpoint` findings when a remote URL is shared by multiple tools on loopback or with gateway-like names; gateway processes stay external.

## Safe mutations (preview first)

```bash
toolkitbox --sync-canonical --dry-run --diff --json
toolkitbox --sync-canonical --tools claude,cursor
toolkitbox --sync-skills --dry-run --json
toolkitbox --sync-skills --tools claude,cursor
toolkitbox --stack-apply work --dry-run --json
toolkitbox --stack-apply work
toolkitbox --registry-search filesystem
toolkitbox --registry-install filesystem
toolkitbox catalog search filesystem --source mcp-registry --json
toolkitbox catalog search filesystem --source docker-mcp --json
toolkitbox catalog search filesystem --source github-mcp --json
toolkitbox catalog search code-review --source skills.sh --json
toolkitbox catalog search filesystem --sort name --kind mcp --installable --page 2 --json
toolkitbox catalog search filesystem --offline --json
toolkitbox catalog recent --json
toolkitbox catalog sources --json
toolkitbox agent prompt --json
toolkitbox agent setup --agent claude --dry-run --json
toolkitbox skills import-remote <server> <skill> --dry-run --json
toolkitbox skills check-remote --json
toolkitbox skills update-remote <skill> --dry-run --json
```

- Registry and catalog installs write `canonical.json` only, with pinned package versions; they never write client configs directly. Run sync dry-run before applying.
- Catalog search is cached for 15 minutes; `--offline` and `ctrl+o` use only cached results (empty-query offline browse surfaces recent cache), and `catalog recent` lists previous queries. External directory links (including Agensi) are display-only and never scraped. Do not attempt OAuth, checkout, or remote tool execution for Agensi from toolkitbox.
- Docker MCP Catalog local images require Docker MCP Toolkit and are search-only; remote Docker entries can be added. GitHub MCP Registry results link to repositories and are not auto-installed.
- Remote skill imports and updates are gated by a trust review (digest, tool permissions, prompt-injection/dangerous-command/script-hook/network signals). `skills update-remote <skill> --dry-run --json` shows a diff and trust report; never pass `--trust` without showing that review to the user and getting explicit approval, and never trust content just because the scan is clean. Local edits require `--force`. `skills check-remote` contacts configured servers; check results are cached locally for audit warnings. Never run `check-remote` or `update-remote` without explicit user consent.
- `toolkitbox agent setup` previews conflicts with `--dry-run` first; it writes canonical skills and client links with snapshots/backups and history, so use `--force` only with explicit user approval.
- Skill sync links canonical `~/.toolkitbox/skills/<name>` directories into client skill dirs; inspect conflicts and use `--force` only intentionally.
- Every mutation records a persistent history entry: `toolkitbox history`, `toolkitbox restore <id>` (use `--force` if files changed after the action).
- Tool definition fingerprints are stored in the baseline; `toolkitbox audit --health` reports `tool_changed` after a server changes tools. Review and run `toolkitbox trust approve <server>` to accept.

## Rules for agents

1. Read `toolkitbox --json` or `toolkitbox audit --json` before proposing edits.
2. Prefer `--dry-run --json` and report exact planned changes.
3. Never rewrite client configs by hand when canonical sync can do it with backup and history.
4. Any command that runs MCP servers requires explicit user consent (`audit --health`, `doctor` does not execute servers, `--stack-apply` without dry-run writes).
5. Exit codes: `0` ok, `1` actionable finding/error (drift, validation issues, conflicts, doctor errors).
