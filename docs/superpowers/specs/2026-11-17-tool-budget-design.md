# Tool Budget Report — Design (short)

Date: 2026-11-17
Status: approved (user chose opportunity A from the pain-point research).

## Intent

MCP tool definitions load into every request. Practitioners recommend keeping
10-15 tools in an agent's context, but developers typically install 5-6
servers without realizing they now have 80 tools. Nothing errors; the agent
just gets worse. Toolkitbox already performs `tools/list` handshakes but
throws the tool count away into a display string.

## Goals

- Expose tool count as structured data from the probe.
- In `audit --health`, report tools loaded per agent and flag agents over budget.
- Name the worst-offender servers so the existing toggles are an obvious remedy.

## Non-goals

- No token-cost estimation (needs schema measurement and a tokenizer).
- No automatic disabling. No per-project profiles (later).
- No history or regression tracking (that is opportunity C).

## Decisions (builder's calls)

- `scanner.ProbeResult{Status, Message, Tools}`. `ProbeServer` stays as a
  backward-compatible wrapper for the TUI and existing tests.
- `audit.Options.Probe` takes the new structured result; `Options.ToolBudget`
  overrides the default of 15 (0 means use the default).
- Fix remote probing to count tools before the generic "handshake ok" branch,
  otherwise remote servers always report zero tools.
- One `tool_budget` warning per over-budget agent, listing the top 3 servers.
- Sorting is explicit so JSON and text output are deterministic.

## Files

- `internal/scanner/health.go` (+ test) — structured probe result.
- `internal/audit/audit.go` (+ tests) — budget aggregation and findings.
- `main.go` — wire the new probe function.
- `README.md` — document the finding kind.
