> Read the full article on Numoru: https://numoru.com/en/contributions/mcp-desde-cero-go-postgres-gmail

# mcp-office-assistant

Minimal Go MCP server exposing Postgres (with RLS), Gmail and Google Calendar as tools.
Works with Claude Desktop, Cursor, Claude Code and any MCP client.

Companion to: [MCP desde cero: servidor en Go con Postgres, Gmail y Calendar](https://numoru.com/contribuciones/mcp-desde-cero-go-postgres-gmail).

## Build

```bash
go build -o bin/mcp-office-assistant ./cmd/server
```

## Run

```bash
# stdio for Claude Desktop
./bin/mcp-office-assistant

# streamable-http
MCP_TRANSPORT=http ./bin/mcp-office-assistant
```

## Env

```
DATABASE_URL=postgres://...
GOOGLE_CLIENT_ID=...
GOOGLE_CLIENT_SECRET=...
```

## Deploy to Cloudflare Workers

```bash
npx wrangler deploy
```
