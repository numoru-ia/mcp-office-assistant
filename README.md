# mcp-office-assistant

[![ci](https://github.com/numoru-ia/mcp-office-assistant/actions/workflows/ci.yml/badge.svg)](https://github.com/numoru-ia/mcp-office-assistant/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/go-1.25%2B-00ADD8.svg)](https://go.dev)
[![MCP](https://img.shields.io/badge/MCP-server-8A2BE2.svg)](https://modelcontextprotocol.io)

> **A small Go [Model Context Protocol](https://modelcontextprotocol.io) server** that lets an MCP client (Claude Desktop, Claude Code, Cursor…) query Postgres with tenant isolation enforced by Postgres row-level security.

Companion to the article [Connect your AI agent to your data without mixing customers](https://numoru.com/en/contributions/mcp-desde-cero-go-postgres-gmail) ([es](https://numoru.com/es/contributions/mcp-desde-cero-go-postgres-gmail), [pt](https://numoru.com/pt/contributions/mcp-desde-cero-go-postgres-gmail)).

## What is real and what is simulated

| Tool | Status | What it does |
|---|---|---|
| `pg.query` | **Implemented, tested** | One `SELECT` in a read-only transaction, with `app.current_tenant` set for that transaction, so RLS policies filter rows. `limit` 1–500 (default 100). |
| `gmail.search` | **Simulated** | Checks its arguments and returns `{"threads":[],"simulated":true}`. Does not call Gmail. |
| `gmail.send` | **Simulated** | Checks its arguments and returns `{"sent":false,"simulated":true}`. Sends nothing. |
| `calendar.find_slot` | **Simulated** | Returns `{"slots":[],"simulated":true}`. Does not call Google Calendar. |
| `calendar.create_event` | **Simulated** | Checks its arguments and returns `{"created":false,"simulated":true}`. Creates nothing. |

The Gmail and Calendar tools are there to show the tool shape (required arguments, an `operation_id` for writes). Wiring them to Google is on the roadmap. Until then, the `mcp_operations` table in the migration is not used by any code, and the Google OAuth settings are read but not used.

The server exposes no resources and no prompts.

## Build and run

Requires Go 1.25 or newer (the version `mark3labs/mcp-go` v1.10.0 needs).

```bash
git clone https://github.com/numoru-ia/mcp-office-assistant.git
cd mcp-office-assistant
go build -o bin/mcp-office-assistant ./cmd/server
```

### Database

```bash
psql "$DATABASE_URL" -f migrations/0001_init.sql        # mcp_principals, mcp_operations (needs pgcrypto)
psql "$DATABASE_URL" -f migrations/0002_example_rls.sql # example table `contacts` with RLS
```

- **`mcp_principals`**: one row per opaque token, stored only as `digest(token, 'sha256')`, with the user, tenant and `revoked_at`. Revoking is `UPDATE mcp_principals SET revoked_at = now() WHERE …`.
- **`contacts`**: an example of how your own tables should look: `ENABLE` and `FORCE ROW LEVEL SECURITY` plus a policy on `current_setting('app.current_tenant', true)`.

**Connect the server as a role that is not a superuser.** Superusers and roles with `BYPASSRLS` skip every policy. `FORCE` makes the policy apply to the table owner as well.

### Claude Desktop (stdio)

```json
{
  "mcpServers": {
    "numoru-office": {
      "command": "/absolute/path/to/bin/mcp-office-assistant",
      "env": {
        "DATABASE_URL": "postgres://app_role:...@host:5432/db",
        "MCP_OPAQUE_TOKEN": "the token whose sha256 is in mcp_principals"
      }
    }
  }
}
```

One process serves one principal: the token comes from `MCP_OPAQUE_TOKEN`, never from a tool argument the model could write.

### Streamable HTTP

```bash
MCP_TRANSPORT=http MCP_PORT=8080 ./bin/mcp-office-assistant
```

The endpoint is `http://localhost:8080/mcp`. Clients must send `Accept: application/json, text/event-stream` and, after `initialize`, the `Mcp-Session-Id` header the server returns.

HTTP mode uses the same single `MCP_OPAQUE_TOKEN`. There is no per-request authentication, so do not expose it to the internet as a multi-user service.

### Docker

```bash
docker build -t mcp-office-assistant .
```

`DATABASE_URL` must point at a host the container can reach (not `localhost` of your machine).

```bash
# stdio: keep stdin open with -i
docker run -i --rm -e DATABASE_URL=... -e MCP_OPAQUE_TOKEN=... mcp-office-assistant

# streamable HTTP on http://localhost:8080/mcp
docker run --rm -p 8080:8080 -e MCP_TRANSPORT=http -e DATABASE_URL=... -e MCP_OPAQUE_TOKEN=... mcp-office-assistant
```

Some clients rewrite tool names that contain dots: Claude Code lists `pg.query` as `pg_query`.

## Configuration

| Env var | Required | Default | Description |
|---|---|---|---|
| `DATABASE_URL` | yes | — | Postgres connection string (a non-superuser role) |
| `MCP_OPAQUE_TOKEN` | yes for `pg.query` | — | Opaque token of the principal this process serves |
| `MCP_TRANSPORT` | no | `stdio` | `stdio` or `http` |
| `MCP_PORT` | no | `8080` | HTTP port |
| `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | no | — | Read for the future Gmail/Calendar wiring; unused today |

## How `pg.query` protects the data

1. **Token**: the sha256 of `MCP_OPAQUE_TOKEN` must match a row in `mcp_principals` with `revoked_at IS NULL`.
2. **SELECT only**: the SQL must start with `SELECT` (`WITH …` is rejected too).
3. **Read-only transaction**: even a `SELECT` that calls a writing function (`nextval`, for example) fails.
4. **Tenant**: `set_config('app.current_tenant', <tenant>, true)` applies to that transaction only, and the RLS policy filters by it. A query like `SELECT * FROM contacts WHERE true OR tenant_id = '<other>'` still only returns the caller's rows.
5. **Row cap**: at most 500 rows.

```mermaid
sequenceDiagram
    autonumber
    participant C as MCP client
    participant Q as pg.query
    participant P as Postgres
    C->>Q: tools/call pg.query {sql, limit}
    Q->>P: SELECT … FROM mcp_principals WHERE opaque_token_hash = digest($1,'sha256')
    P-->>Q: tenant_id
    Q->>Q: SQL starts with SELECT?
    Q->>P: BEGIN READ ONLY
    Q->>P: SELECT set_config('app.current_tenant', $1, true)
    Q->>P: caller's SELECT
    P-->>Q: rows filtered by RLS
    Q->>P: COMMIT
    Q-->>C: JSON, at most limit rows
```

## Tests

```bash
go test ./...                                   # unit tests
TEST_DATABASE_URL=postgres://postgres@localhost:5432/mcp?sslmode=disable go test ./...
```

With `TEST_DATABASE_URL` (a superuser URL on a throwaway database), the test applies both migrations, creates a non-superuser role, seeds two tenants and checks that `pg.query` as tenant A only sees tenant A, honours `limit`, rejects `DELETE`, rejects a write inside a `SELECT`, and rejects a wrong or empty token. CI runs the same against Postgres 16.

You can also explore the tools with the MCP Inspector:

```bash
npx @modelcontextprotocol/inspector ./bin/mcp-office-assistant
```

## Roadmap

- [ ] Wire `gmail.*` and `calendar.*` to the Google APIs, with idempotency stored in `mcp_operations`
- [ ] Per-request authentication for the HTTP transport
- [ ] Per-tenant rate limits

## License

Apache 2.0, see [LICENSE](LICENSE).
