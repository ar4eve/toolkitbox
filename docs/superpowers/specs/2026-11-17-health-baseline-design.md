# Health Baseline (scoped C) — Design (short)

Date: 2026-11-17
Status: approved (user asked to continue with feature improvements).

## Intent

Current-state health is now accurate, but a server that silently loses tools
after an update still goes unnoticed. Full history brings retention, identity
and noise problems. Store only the last known good state per server.

## Goals

- Detect tool-count drops and repeated failures across `--health` runs.
- Keep the stored state bounded: one small record per server.

## Non-goals

- No full history, timestamps series, or UI timeline (that would be full C).
- No auto-fix. No OAuth handling (classified separately as `auth_required`).
- No TUI `H` integration in this pass; CLI `audit --health` writes the baseline.

## Decisions (builder's calls)

- File: `~/.toolkitbox/health-baseline.json`, atomic write, version 1.
- Key: `tool + "|" + name`. A rename starts a fresh baseline (no false alarm).
- `ok` probe: if prior tool count is higher, emit `health_regression` warning;
  update tools, last-good time, reset consecutive failures.
- `fail` probe: increment consecutive failures; emit a warning only after two
  consecutive failures from a previously-good server.
- `auth` probe: ignored entirely. It is not a failure and cannot be verified.
- First run seeds the baseline and produces no findings.

## Files

- `internal/baseline/baseline.go` (+ tests) — store and comparison logic.
- `internal/audit/audit.go` (+ tests) — `health_regression` findings.
- `main.go` — load/save around `audit --health`.
- `README.md`, `AGENTS.md` — document behaviour.
