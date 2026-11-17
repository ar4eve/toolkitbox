# User Pain Points & Product Opportunities

Date: 2026-11-17
Purpose: understand the real job-to-be-done in the MCP/agent-tooling market and
find improvements that make toolkitbox genuinely useful, beyond config syncing.

## The user and the job

Primary user: a solo developer running 2-5 AI coding agents (Claude Code,
Cursor, Copilot, Codex, OpenCode), with anywhere from 5 to 30+ MCP servers and
a growing pile of Agent Skills. They are not an enterprise platform team.

Jobs, in order of how well they are served today:

| Job | Current state |
|---|---|
| Keep one config in sync across tools | Crowded: 7+ CLI/npm competitors, symlink tools, native `claude mcp add` |
| Know what is installed and enabled | Toolkitbox is strong, but rarely the reason someone installs a tool |
| Keep the agent fast / context clean | Almost entirely unserved. This is the silent failure mode |
| Avoid leaking credentials | Widely acknowledged, rarely checked locally |
| Know when a server is actually broken | Partially served (health probes exist, but no history or regression view) |

Source for multi-tool behavior: Pragmatic Engineer 2026 (70% use 2-4 tools,
15% use 5+); Stack Overflow 2026 (65.9% use an AI coding assistant/agent).

---

## Pain 1: Silent context degradation from too many MCP tools

This is the strongest pain point found, and the least served.

Evidence:
- GitHub's official MCP server loads roughly 55,000 tokens across 93 tool
  definitions before the user types anything ([dev.to analysis](https://dev.to/aws-builders/mcp-token-cost-i-cut-my-mcp-server-from-15-tools-to-4-cek)).
- Measured schema overhead is 5-15x a minimal schema; 20-30 tools consume
  15-30 KB of context before the first message ([MCP spec discussion #2812](https://github.com/modelcontextprotocol/modelcontextprotocol/discussions/2812)).
- Practitioners recommend no more than 10-15 tools at once, yet "most people
  don't hand-curate their MCP server list per task. They install 5-6 servers
  and suddenly have 80 tools loaded by default" ([The New Stack](https://thenewstack.io/how-to-reduce-mcp-token-bloat/),
  [Hacker News discussion](https://news.ycombinator.com/item?id=47193064)).
- The failure is quiet: "Nothing errors. The agent just gets a little worse
  with each server you add" ([localskills.sh](https://localskills.sh/blog/too-many-mcp-tools-token-bloat)).
- Models also select tools less reliably when many similar tools are present.

Why toolkitbox can win here: it is the only tool in the config-management
category that already (a) inventories every MCP server across 17 agents,
(b) performs real `tools/list` handshakes that count tools per server, and
(c) has per-tool enable/disable toggles. It can connect "your agent is loading
80 tools" directly to "turn these three off for Claude Code."

Opportunity A: **Tool budget report**
- Extend the health probe to expose tool count as structured data (it already
  counts tools internally, then throws the number away into a string).
- Add a context-budget section to `audit --health`: tools loaded per agent,
  worst-offender servers, agents over a sane threshold.
- Let the existing toggles act as the remedy. No new config format needed.
- Later: token estimates from tool schemas, and per-project profiles that
  load a different subset of servers per repo.

Effort: M. Risk: low. Differentiation: high.

---

## Pain 2: Plaintext credentials in MCP configs

Evidence:
- A scan of 2,000 public MCP configs found roughly 25% with plaintext API keys.
- The MCP spec has an open discussion on standardized secrets management
  (#1066) citing hardcoded credentials and plaintext config files.
- ArcadeDB CVE-2026-67357 and a September 2026 disclosure showed MCP settings
  tools returning secrets in plaintext.
- "We collectively spent a decade teaching engineers not to do this - and
  then MCP showed up and everybody speed-ran the mistake all over again."

Where toolkitbox stands today: inspect masks remote header values as
`••••••••`, but **Env values are printed raw** in `internal/app/detail.go:358-368`
(truncated to 60 characters, otherwise exposed). Audit has no secret findings.

Opportunity B: **Secret exposure findings**
- Detect literal credentials in `env` and `headers` (as opposed to `${ENV_VAR}`
  references) and emit high-severity `secret` findings in audit.
- Mask env values in inspect by default, with an explicit reveal action.
- Never print detected values, only the tool/server/key name.

Effort: S-M. Risk: low. Differentiation: high. Also fixes an existing
information-disclosure issue in toolkitbox itself.

---

## Pain 3: Broken and stale servers are hard to diagnose

Evidence:
- "An MCP server can return 200 and still be broken - the body might be HTML
  from a misconfigured proxy, the JSON-RPC id might not echo, the server might
  not implement ping, or tools/list might come back empty"
  ([OpenStatus](https://www.openstatus.dev/play/mcp-health)).
- Users report tools silently vanishing and coming back, and config edits not
  taking effect until a full restart ([Cursor forum](https://forum.cursor.com/t/mcp-server-regression-does-not-reload-tools-disconnect-does-nothing-ignores-mcp-json-changes-etc/166216)).
- An open Codex issue requests a bounded `codex mcp check <server>` command
  because users must manually debug config files today ([openai/codex#24439](https://github.com/openai/codex/issues/24439)).

Where toolkitbox stands: it has the right primitive (JSON-RPC handshake,
early-kill, tool counting, header passthrough) behind `H` and `audit --health`.
What is missing is continuity: results are transient, so there is no way to
see "this server has failed three checks" or "it used to expose 12 tools and
now exposes 0."

Opportunity C: **Health history and regression findings**
- Persist compact health results locally (server identity, timestamp, status,
  tool count).
- Report regressions in audit: tool-count drops, repeated failures, servers
  that respond with zero tools.

Effort: M-L. Risk: medium (new storage format). Differentiation: medium-high.

---

## Pain 4: Config sync (the current headline) - real but commoditized

The original pain is genuine: Reddit threads repeatedly describe maintaining
the same 8 MCP servers across Cursor, Claude Desktop and Claude Code by hand,
and several people built CLIs to solve it. But at least seven tools now do
this, most with npm distribution and preview/apply flows.

Recommendation: keep sync as a capability, stop leading with it. Lead with
hygiene: "See every MCP server, skill and agent across 17 tools, know which
are broken, overloaded, or leaking secrets."

---

## Recommendation

Sequence: **B -> A -> C**.

1. Secret exposure findings first: smallest change, fixes a real disclosure in
   toolkitbox itself, and produces an immediately shareable "wow" result.
2. Tool budget second: the largest unmet pain and the strongest differentiator,
   built on the health machinery that already exists.
3. Health history third: powerful but requires a storage decision and more
   product thought about retention and noise.

Non-goal: do not build an enterprise governance platform. That is ToolHive's
game, backed by Stacklok and Red Hat. Stay local-first, zero-config, no
account, no telemetry.
