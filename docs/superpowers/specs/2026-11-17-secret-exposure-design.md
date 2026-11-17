# Secret Exposure Findings — Design (short)

Date: 2026-11-17
Status: approved (user chose opportunity B from the pain-point research).

## Intent

MCP configs routinely hold plaintext API keys (~25% of 2,000 scanned public
configs). Toolkitbox already parses every `env` and `headers` value, and its
inspect pane masks headers but prints env values raw. Fix that and turn the
signal into an audit finding.

## Goals

- Detect likely plaintext credentials in `env` and `headers`.
- Emit `secret` findings from `audit` with key names but never values.
- Mask detected values in inspect by default.

## Non-goals

- No remediation, no rotation, no keychain integration.
- Do not change the full `--json` snapshot dump schema (separate decision).
- No new dependencies.

## Detection rules (builder's calls)

A value is a secret when it is non-empty, not a placeholder, and either:
1. matches a known credential prefix (`sk-`, `ghp_`, `AKIA`, `xoxb-`, ...), or
2. has a credential-bearing key (`*_TOKEN`, `*_KEY`, `*_SECRET`, `PASSWORD`,
   `AUTHORIZATION`, ...) and is at least 8 characters.

Placeholders (`${VAR}`, `$VAR`, `{{...}}`, "your_token_here", "REPLACE_ME")
are deliberately not secrets: they are the correct pattern and should stay
visible so users can see the indirection.

Findings use severity `error`, kind `secret`, and an added `key` field. Values
are never included in the message, JSON output, or logs.

## Files

- `internal/secrets/secrets.go` (+ tests) — shared detector and mask helper.
- `internal/audit/audit.go` (+ tests) — `secret` findings and `secrets` count.
- `internal/app/detail.go` (+ test) — mask env values in inspect.
- `README.md` — document the new finding kind.
