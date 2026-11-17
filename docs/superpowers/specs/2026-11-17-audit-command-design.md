# Toolkitbox Audit Command — Design (short)

Date: 2026-11-17
Status: approved by delegation ("continue as you think would be best")

## Intent

Market research showed the defensible wedge is local-first hygiene, not sync.
Toolkitbox already has the raw signals (scan errors, config drift, protocol
health) but no single command that turns them into a shareable report. Add one.

## Goals

- One read-only command that scans all 17 tools and summarizes what is wrong.
- Human-readable output by default; machine-readable with `--json`.
- Safe by default: never execute configured commands or make network calls
  unless the user passes `--health`.
- CI-friendly: `--strict` exits non-zero when findings exist.

## Non-goals

- No config mutation, no auto-fix, no telemetry, no new dependencies.
- Not a replacement for `--json` (full snapshot dump). Audit is a curated
  findings view; both coexist.

## Constraints / decisions (builder's calls)

- Flags rather than a subcommand parser: `main.go` pre-parses flags before
  Bubble Tea. Accept both `--audit` and bare `audit`.
- Health probing reuses `scanner.ProbeServer` via an injected `Probe` function
  so the report builder is pure and testable. Health fields are transient in
  the scanner, so audit computes them itself.
- `Tool.HasConfigDrift` is derived from `MCPServer.Drift` (see `computeDrift`).
  Report drift once per server, not once per tool; tools-with-drift is a
  summary count only, to avoid double-reporting.
- Finding kinds: `scan_error` (error), `drift` (warning), `health` (error).
- Exit codes: 0 clean or non-strict; 1 on scan/encode failure or, with
  `--strict`, when any error/warning finding exists.
- JSON schema version 1 so it can evolve without breaking consumers.

## Files

- `internal/audit/audit.go` — pure report builder + exit-code decision.
- `internal/audit/audit_test.go` — tests written first.
- `main.go` — flag wiring, human/JSON rendering, stderr warnings.
- `README.md`, `AGENTS.md` — document the command.
