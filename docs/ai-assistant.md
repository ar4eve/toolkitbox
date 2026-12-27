# AI assistant design notes

Toolkitbox is a local-first manager for MCP servers, skills, and agents. It
stays useful without an LLM, so the AI helper is optional, explicit, and
bounded to one task: explaining the local audit report.

## What shipped

An optional **audit explainer**:

- TUI: press `!` or run the palette command "Explain audit with AI".
- CLI: `toolkitbox explain [question] [--json]`.
- Providers:
  - `ollama` (default `http://127.0.0.1:11434/v1`, model `llama3.2`)
  - `openai` (`gpt-4o-mini`, key from `OPENAI_API_KEY`)
  - `openrouter` (`openai/gpt-4o-mini`, key from `OPENROUTER_API_KEY`)
  - `custom` (set `ai_base_url` and `ai_model`; optional key from
    `TOOLKITBOX_AI_API_KEY`)
- Configure in the TUI with `,` then **AI assistant**, or in
  `~/.toolkitbox/config.json`:

```json
{
  "ai_provider": "ollama",
  "ai_base_url": "http://127.0.0.1:11434/v1",
  "ai_model": "llama3.2"
}
```

Environment overrides: `TOOLKITBOX_AI_API_KEY`, `TOOLKITBOX_AI_BASE_URL`,
`TOOLKITBOX_AI_MODEL`.

## Safety and privacy

- Nothing runs in the background. No request is made until the user invokes
  `!`, the palette command, or `toolkitbox explain`.
- Only the static audit report is sent: summary counts and finding metadata
  (severity, kind, tool/server names, messages). Configuration values and
  secret values are not included. Audit already reports secret names without
  values.
- Health probing is not triggered by the explainer; it never executes MCP
  server commands.
- API keys come from environment variables and are never written to
  `config.json`. Settings and AI responses are not logged.
- Plaintext `http://` is accepted only for loopback hosts (for local Ollama).
  Remote endpoints must use `https://`, and credentials in URLs are rejected.
- The model returns advice only. It cannot write files, toggle servers, or
  run commands; every change stays an explicit, undoable TUI/CLI action.

## Non-goals

- No built-in chat agent, tool-calling loop, or autonomous config editing.
- No gateway/proxy or background MCP runtime.
- No cloud sync, telemetry, or account system.
- No embeddings or semantic skill search until there is a clear, private
  design that works with local models.
