# mcp-office-assistant

[![Go Reference](https://pkg.go.dev/badge/github.com/numoru-ia/mcp-office-assistant.svg)](https://pkg.go.dev/github.com/numoru-ia/mcp-office-assistant)
[![License](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/go-1.22%2B-00ADD8.svg)](https://go.dev)
[![MCP](https://img.shields.io/badge/MCP-server-8A2BE2.svg)](https://modelcontextprotocol.io)

> **A minimal Go [Model Context Protocol](https://modelcontextprotocol.io) server** that exposes Postgres (row-level-security scoped), Gmail, and Google Calendar as safe, tenant-aware tools — ready to plug into Claude Desktop, Claude Code, Cursor, or any MCP client.

Companion to the article [MCP desde cero: servidor en Go con Postgres, Gmail y Calendar](https://numoru.com/contribuciones/mcp-desde-cero-go-postgres-gmail).

---

## Why

MCP gives LLM clients a standard way to call tools, but most reference servers are single-user, single-tenant toys. `mcp-office-assistant` is the smallest Go implementation we could write that does what a real office agent needs:

- **Multi-tenant Postgres access** enforced by Postgres native RLS (`SET LOCAL app.current_tenant`) — the LLM cannot reach data outside its tenant, even under prompt injection.
- **SELECT-only guard** on the SQL tool (hard regex, not prompt-level) so nothing can mutate data through `pg.query`.
- **Gmail + Calendar** via OAuth2, per-user refreshable tokens stored hashed in Postgres, auto-refreshed 5 minutes before expiry.
- **Idempotency** via `operation_id` on write tools, persisted in `mcp_operations`.
- Two transports: **stdio** (Claude Desktop) and **streamable HTTP** (for remote agents or Cloudflare Workers).

---

## Exposed tools

| Tool | Type | Parameters | Backend | Safety model |
|---|---|---|---|---|
| `pg.query` | read | `sql` (string, required), `limit` (number, default 100) | Postgres via `pgxpool` | Hard `^\s*SELECT` regex + `SET LOCAL app.current_tenant` + 500-row cap |
| `gmail.search` | read | `query` (Gmail search syntax, required), `max` (default 20) | Gmail API (scope `gmail.modify`) | Per-user OAuth token, auto-refreshed |
| `gmail.send` | write | `to`, `subject`, `body`, `operation_id` (all required) | Gmail API | Idempotency via `operation_id` in `mcp_operations` |
| `calendar.find_slot` | read | `timezone` (default `America/Mexico_City`), `from`, `to`, `duration_min` (default 30) | Google Calendar (scope `calendar`) | Read-only; respects caller TZ |
| `calendar.create_event` | write | `title`, `start_iso`, `end_iso`, `attendees[]`, `operation_id` | Google Calendar | Idempotency via `operation_id` |

---

## Install

```bash
go install github.com/numoru-ia/mcp-office-assistant/cmd/server@latest
# or
git clone https://github.com/numoru-ia/mcp-office-assistant.git
cd mcp-office-assistant && go build -o bin/mcp-office-assistant ./cmd/server
```

### Database bootstrap

```bash
psql "$DATABASE_URL" -f migrations/0001_init.sql
```

This creates:

- **`mcp_principals`** — one row per authorized `(user, tenant)` pair, storing `digest(opaque_token, 'sha256')`, OAuth access + refresh tokens, expiry, and `revoked_at`.
- **`mcp_operations`** — `(tenant_id, operation_id)` primary key for idempotent writes and audit.

### Wire into Claude Desktop (stdio)

`~/Library/Application Support/Claude/claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "numoru-office": {
      "command": "/usr/local/bin/mcp-office-assistant",
      "env": {
        "DATABASE_URL": "postgres://...",
        "GOOGLE_CLIENT_ID": "...",
        "GOOGLE_CLIENT_SECRET": "..."
      }
    }
  }
}
```

### Run as streamable HTTP

```bash
MCP_TRANSPORT=http MCP_PORT=8080 ./bin/mcp-office-assistant
```

---

## Architecture

```mermaid
flowchart LR
    Client[MCP client<br/>Claude Desktop / Claude Code / Cursor]
    subgraph Server["mcp-office-assistant"]
        MCP[server.NewMCPServer<br/>mark3labs/mcp-go]
        Auth[internal/auth.Service.Validate]
        PG[internal/tools.pg.query]
        GM[internal/tools.gmail.*]
        CAL[internal/tools.calendar.*]
    end
    Client -- stdio or HTTP --> MCP
    MCP --> Auth
    MCP --> PG --> PGDB[(Postgres<br/>RLS on app.current_tenant)]
    MCP --> GM --> GAPI[Gmail API]
    MCP --> CAL --> CalAPI[Google Calendar API]
    Auth --- Princ[(mcp_principals<br/>sha256-hashed tokens)]
    PG --- Ops[(mcp_operations<br/>idempotency)]
    GM --- Ops
    CAL --- Ops

    style PGDB fill:#dbeafe,stroke:#2563eb
    style GAPI fill:#fee2e2,stroke:#dc2626
    style CalAPI fill:#dcfce7,stroke:#16a34a
    style Princ fill:#fef3c7,stroke:#d97706
    style Ops fill:#fef3c7,stroke:#d97706
```

### Tool call lifecycle — state diagram

```mermaid
stateDiagram-v2
    [*] --> Received: MCP tools/call
    Received --> AuthzCheck: auth.Service.Validate(opaque)
    AuthzCheck --> Rejected: token invalid / revoked
    AuthzCheck --> TokenRefresh: expiry < 5m
    TokenRefresh --> Authorized: new access_token
    AuthzCheck --> Authorized: token OK
    Authorized --> PolicyCheck: tool-specific guard
    PolicyCheck --> Rejected: selectOnly regex fails
    PolicyCheck --> TxBegin: pg.query path
    TxBegin --> RLSContext: SET LOCAL app.current_tenant = $1
    RLSContext --> Executing: tx.Query(sql)
    Executing --> ResultBuilt: rows → JSON (cap 500)
    PolicyCheck --> BackendCall: gmail / calendar path
    BackendCall --> ResultBuilt
    ResultBuilt --> Persisted: upsert mcp_operations (writes only)
    Persisted --> [*]: CallToolResult
    Rejected --> [*]: error
```

### Sequence — `pg.query` under RLS

```mermaid
sequenceDiagram
    autonumber
    participant C as MCP client
    participant S as MCPServer (mcp-go)
    participant Q as queryHandler
    participant A as auth.Service
    participant P as Postgres (pgxpool)

    C->>S: tools/call pg.query {sql, _opaque_token}
    S->>Q: dispatch
    Q->>A: Validate(ctx, opaque_token)
    A->>P: SELECT ... FROM mcp_principals<br/>WHERE opaque_token_hash = digest($1,'sha256')
    P-->>A: row
    A-->>Q: Principal{TenantID, Email, Token}
    Q->>Q: selectOnly.MatchString(sql) ✅
    Q->>P: BEGIN
    Q->>P: SET LOCAL app.current_tenant = $1 (TenantID)
    Q->>P: tx.Query(sql)
    P-->>Q: rows (RLS-filtered)
    Q->>Q: serialize ≤500 rows as JSON
    Q->>P: COMMIT
    Q-->>S: NewToolResultText(json)
    S-->>C: CallToolResult
```

---

## Postgres RLS — how tenant isolation works

The server does not rely on the LLM to filter by tenant. Every call to `pg.query` opens a transaction, sets `app.current_tenant` **for the transaction only**, and executes the caller's SQL. Application tables should enable RLS:

```sql
ALTER TABLE invoices ENABLE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON invoices
  USING (tenant_id::text = current_setting('app.current_tenant', true));
```

Postgres refuses to return rows from other tenants, regardless of what SQL the LLM produced. `selectOnly` in `internal/tools/postgres.go` is a second belt: mutation verbs never reach Postgres. The 500-row cap bounds context blowup.

---

## OAuth — Gmail + Calendar

- Scopes requested: `https://www.googleapis.com/auth/gmail.modify` and `https://www.googleapis.com/auth/calendar` (see `internal/auth/auth.go`).
- Tokens live in Postgres. The client's **opaque token** is never stored in plaintext — only `digest($1,'sha256')` is.
- Auto-refresh: if `time.Until(p.Token.Expiry) < 5*time.Minute`, the service calls `s.cfg.TokenSource(ctx, p.Token).Token()` before returning the principal.
- Revoking access is a single `UPDATE mcp_principals SET revoked_at = now()`.

---

## Configuration

| Env var | Required | Default | Description |
|---|---|---|---|
| `DATABASE_URL` | ✅ | — | Postgres connection string |
| `GOOGLE_CLIENT_ID` | ✅ | — | Google OAuth client ID |
| `GOOGLE_CLIENT_SECRET` | ✅ | — | Google OAuth client secret |
| `MCP_TRANSPORT` | — | `stdio` | `stdio` or `http` |
| `MCP_PORT` | — | `8080` | HTTP port when `MCP_TRANSPORT=http` |

---

## Testing with the MCP Inspector

```bash
npx @modelcontextprotocol/inspector ./bin/mcp-office-assistant
```

The Inspector lets you exercise every tool, inspect schemas, and watch errors without a real LLM in the loop.

---

## Deployment

- **Dockerfile** included for container builds.
- **wrangler.toml** included for experimental Cloudflare Workers deployment of the HTTP transport: `npx wrangler deploy`.
- `systemd` + managed Postgres on a Digital Ocean droplet is the path Numoru runs in production.

---

## Roadmap

- [ ] Wire real Gmail / Calendar API calls (currently stubbed, returning empty sets)
- [ ] Structured output schemas per tool (MCP resource metadata)
- [ ] Per-tool rate limits stored in Postgres
- [ ] OpenTelemetry traces emitted to Langfuse via sister library [`langfuse-go`](https://github.com/numoru-ia/langfuse-go)
- [ ] Revocation event stream (so long-lived clients can react quickly)

## License

Apache 2.0 — see [LICENSE](LICENSE).
