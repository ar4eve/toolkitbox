# Security Policy

Toolkitbox reads and writes local AI agent configuration files, manages
symlinked skill directories, and can execute configured MCP server commands
for opt-in health checks. We take those boundaries seriously.

## Supported versions

| Version | Supported |
|---------|-----------|
| `0.2.x` | Yes |
| older | No |

## Reporting a vulnerability

Please do **not** open a public issue for security problems.

Use GitHub private vulnerability reporting:

https://github.com/ar4eve/toolkitbox/security/advisories/new

If that form is unavailable, contact the maintainer privately through
GitHub (@ar4eve) and share only the minimum detail needed to establish
contact.

Useful report details:

- Affected version, OS, and terminal/client involved
- Steps to reproduce or a minimal proof of concept
- Impact, especially whether credentials, local config files, backups, or
  command execution are affected
- Any suggested fix

Please avoid attaching real secrets or full private configuration files.
Redact token values and replace them with `${VAR}` placeholders.

## What is in scope

- Secret exposure in TUI output, audit reports, JSON exports, logs, or
  backups
- Path traversal, symlink attacks, or unsafe file replacement in canonical
  sync, skill sync, snapshots, undo/restore, or remote skill import
- Unexpected command or network execution triggered by scanning or audit
- Bypass of comment-preservation or write-refusal safeguards
- Remote skill import writing outside the intended canonical directory

## Out of scope

- Vulnerabilities in third-party MCP servers, agent clients, or packages you
  configure. Report those upstream.
- The expected behavior of `H`, `ctrl+h`, or `audit --health`, which execute
  commands and make network requests from your own MCP configuration. These
  actions are opt-in and documented.
- Config files containing literal credentials. Audit reports them by key
  name only; rotate the credential and replace it with an environment
  reference such as `${GITHUB_TOKEN}`.

## Response

Reports are reviewed on a best-effort basis. Confirmed issues are fixed with
a test and released as a patch or minor release, with credit if requested.
