# Catalog search, Agensi, gateways, and companion tools

Toolkitbox is a local control plane for MCP servers, skills, and agents. It
does not host a registry, run an MCP gateway, or process payments. This guide covers catalog search, Agensi, gateways, and companion tools.

## Unified catalog search

Open the catalog with `K` in the TUI, or use the CLI:

```bash
toolkitbox catalog sources
toolkitbox catalog search filesystem
toolkitbox catalog search code-review --source skills.sh
toolkitbox catalog search demo --source mcp-registry --json
toolkitbox catalog search --source links
```

What it does:

- Searches the **Official MCP Registry**, **Docker MCP Catalog**, **GitHub MCP Registry**, and **skills.sh** behind one provider
  layer, with per-source errors so one failing source does not hide the other
- Caches successful results under `~/.toolkitbox/catalog-cache.json` for 15
  minutes; `--refresh` or `ctrl+r` in the TUI bypasses the cache
- Shows source attribution and cache state on every result group
- MCP results open the prefilled server editor (canonical-first, review before
  save); skill results open the existing install picker and skills.sh audit
  flow
- External directories are linked, never scraped

TUI keys inside the catalog overlay:

| Key | Action |
|---|---|
| type + `enter` | Search; on an already loaded result, add MCP to canonical or open skill install |
| `tab` / `shift+tab` | Cycle All → MCP Registry → Docker → GitHub → skills.sh → Recent → Links |
| `↑` / `↓`, `pgup` / `pgdn`, wheel | Move selection |
| `ctrl+r` | Refresh current source, bypassing cache |
| `enter` / `o` on Links | Open the selected directory in the browser |
| `esc` | Close |

### Sources and terms

| Source | Integration | Notes |
|---|---|---|
| Official MCP Registry | Search adapter, open REST API | Preview; metadata CC0; cached and refreshed infrequently; installs are pinned npm/PyPI versions or remote URLs |
| skills.sh | Search adapter + existing install/audit flow | Audit endpoint requires `SKILLS_SH_TOKEN` or `VERCEL_OIDC_TOKEN` |
| Docker MCP Catalog | OCI artifact provider | Remote entries installable; local images require Docker MCP Toolkit |
| GitHub MCP Registry | Public metadata provider | Links to repositories; not auto-installed |
| Agensi | External link + optional remote-server preset | OAuth-only MCP skill marketplace; not an open catalog API |
| Glama | External link | API needs a key and visible attribution; scraping forbidden |
| mcp.so, PulseMCP, MCP Market, ClawHub, Docker MCP Catalog, GitHub MCP Registry | External links | No open search API suitable for automated reads |

Tools that may later become providers if their APIs and terms allow:
Docker MCP Catalog (Docker Hub API, requires Docker runtime for execution),
GitHub MCP Registry, and optional trust signals from MCP Census or Glama.
Until then they stay links.

## Agensi remote-server recipe

Agensi delivers skills and its own tools through a remote MCP server at
`https://mcp.agensi.io/mcp/auth`. Toolkitbox can help you write the server
entry to your configs, but it cannot complete OAuth and should not be used as
a payment or tool-execution client.

Recommended flow:

1. Pick **one** agent or client you want to use with Agensi. Agensi keeps only
   the newest signed-in agent per account; adding it to every config will
   disconnect the others as they sign in.
2. In the TUI open MCPs (`m`), press `N` (presets), select **agensi**, review
   the prefilled remote entry, and save it to canonical.
3. If you do not want every installed tool to receive it, create a profile
   targeting your chosen client before syncing:

   ```bash
   toolkitbox --profile-set agensi --servers agensi --profile-tools claude
   toolkitbox --profile-use agensi
   ```

   (Replace `claude` with the target tool name; manage profiles with `P` in
   the TUI.)
4. Sync the canonical server (`S` preview, `ctrl+s` apply). Start the chosen
   agent and complete Agensi's browser OAuth prompt there.
5. A health probe (`H`) should show `auth_required` until you sign in. That is
   expected and is informational, not a failure.

Do not:

- Add Agensi to every agent at once
- Paste API keys or tokens; Agensi only uses OAuth
- Expect Agensi skills to appear in the local Skills tab; they load in the
  agent chat and are not files under `~/.claude/skills`

## Gateway endpoint recipe

If you already run a gateway such as MCPJungle, MCPHub, or Toolport, keep the
gateway outside toolkitbox and let toolkitbox manage the client side.

1. Start the gateway separately and note the exact MCP endpoint and any auth
   header it requires. Example for MCPHub: `http://localhost:3000/mcp`.
2. In the TUI open MCPs (`m`), press `n`, name the server (for example
   `gateway`), enter the URL and headers, and save it to canonical.
3. Sync it to the clients that should use the gateway (`S` preview, `ctrl+s`
   apply). Existing direct server entries are left alone; toggle or remove
   them per client if you want clients to use only the gateway.
4. Run `toolkitbox audit` or open the Audit tab (`6`). A remote URL reused by
   two or more tools on loopback or with a gateway-like name/host/path appears
   as an info finding `gateway_endpoint`. Toolkitbox never starts, proxies, or
   authenticates the gateway.

Toolkitbox is not a replacement for a gateway, proxy, OAuth broker, or secret
vault. It owns configuration, canonical sync, and auditing; the gateway owns
runtime serving and credentials.

## Companion tools

`toolkitbox doctor` lists installed companion CLIs it detects on `PATH`:
`mcporter`, `mcpm`, `mcpjungle`, and `docker`. Toolkitbox only reports them
and never runs or modifies them.

Examples of complementary use:

```bash
# Inspect or call a server's tools from a script without a client
npx mcporter list https://mcp.context7.com/mcp --brief
npx mcporter call https://mcp.context7.com/mcp.resolve-library-id query="React hooks" libraryName=react

# Or inspect a server written to a client config
npx mcporter list <server-name> --brief
```

Use mcporter when you need a terminal runtime; use toolkitbox when you need to
see, audit, or sync configs across many clients.

## Explicit non-goals

- Hosting or scraping a public registry index
- Running or proxying MCP servers in the background
- OAuth token brokerage, credential vaults, or keychains
- Paid skill checkout, balances, payouts, or remote tool execution
- Autonomous model-driven config edits or tool calls
