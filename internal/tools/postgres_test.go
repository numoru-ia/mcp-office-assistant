package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mark3labs/mcp-go/mcp"

	"github.com/numoru-ia/mcp-office-assistant/internal/auth"
)

const (
	tenantA = "00000000-0000-0000-0000-00000000000a"
	tenantB = "00000000-0000-0000-0000-00000000000b"
	tokenA  = "token-tenant-a"
)

func TestSelectOnly(t *testing.T) {
	for sql, want := range map[string]bool{
		"SELECT 1":                             true,
		"  select * from contacts":             true,
		"DELETE FROM contacts":                 false,
		"WITH x AS (SELECT 1) SELECT * FROM x": false,
		"UPDATE contacts SET name='x'":         false,
	} {
		if got := selectOnly.MatchString(sql); got != want {
			t.Errorf("selectOnly(%q) = %v, want %v", sql, got, want)
		}
	}
}

// TestPgQueryRLS needs a Postgres superuser URL in TEST_DATABASE_URL. It
// creates a non-superuser role (superusers bypass RLS), applies the
// migrations, seeds two tenants and calls pg.query as tenant A.
func TestPgQueryRLS(t *testing.T) {
	adminURL := os.Getenv("TEST_DATABASE_URL")
	if adminURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()

	for _, f := range []string{"0001_init.sql", "0002_example_rls.sql"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "migrations", f))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := admin.Exec(ctx, string(b)); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
	}
	setup := []string{
		`TRUNCATE contacts, mcp_principals, mcp_operations`,
		`DO $$ BEGIN
		   IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mcp_app') THEN
		     CREATE ROLE mcp_app LOGIN PASSWORD 'mcp_app';
		   END IF;
		 END $$`,
		`GRANT SELECT ON contacts, mcp_principals TO mcp_app`,
		`GRANT USAGE ON SEQUENCE contacts_id_seq TO mcp_app`,
		fmt.Sprintf(`INSERT INTO contacts (tenant_id, name) VALUES ('%s','Ana A'), ('%s','Beto A'), ('%s','Carla B')`, tenantA, tenantA, tenantB),
		fmt.Sprintf(`INSERT INTO mcp_principals (user_id, tenant_id, email, opaque_token_hash, oauth_access_token, oauth_refresh_token, oauth_expires_at)
		 VALUES (gen_random_uuid(), '%s', 'a@example.com', digest('%s','sha256'), 'x', 'y', now() + interval '1 hour')`, tenantA, tokenA),
	}
	for _, q := range setup {
		if _, err := admin.Exec(ctx, q); err != nil {
			t.Fatalf("setup %q: %v", q, err)
		}
	}

	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword("mcp_app", "mcp_app")
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	a := auth.New(pool, "", "")

	call := func(token string, args map[string]any) *mcp.CallToolResult {
		t.Helper()
		req := mcp.CallToolRequest{}
		req.Params.Name = "pg.query"
		req.Params.Arguments = args
		res, err := QueryHandler(pool, a, token)(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	text := func(r *mcp.CallToolResult) string { return r.Content[0].(mcp.TextContent).Text }

	// Tenant A asks for every row, even with an OR that tries to escape: RLS keeps only A.
	res := call(tokenA, map[string]any{"sql": fmt.Sprintf("SELECT name FROM contacts WHERE true OR tenant_id = '%s' ORDER BY name", tenantB)})
	if res.IsError {
		t.Fatalf("unexpected error: %s", text(res))
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(text(res)), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0]["name"] != "Ana A" || rows[1]["name"] != "Beto A" {
		t.Fatalf("RLS leak or wrong rows: %v", rows)
	}

	// limit is honoured.
	res = call(tokenA, map[string]any{"sql": "SELECT name FROM contacts ORDER BY name", "limit": 1})
	if err := json.Unmarshal([]byte(text(res)), &rows); err != nil || len(rows) != 1 {
		t.Fatalf("limit: %v %v", rows, err)
	}

	// Not a SELECT: rejected before reaching Postgres.
	if res = call(tokenA, map[string]any{"sql": "DELETE FROM contacts"}); !res.IsError {
		t.Fatal("DELETE was not rejected")
	}
	// A SELECT that writes is stopped by the read-only transaction.
	if res = call(tokenA, map[string]any{"sql": "SELECT nextval('contacts_id_seq')"}); !res.IsError {
		t.Fatal("write inside SELECT was not rejected")
	}
	// Unknown and missing tokens are rejected.
	if res = call("wrong", map[string]any{"sql": "SELECT 1"}); !res.IsError {
		t.Fatal("wrong token accepted")
	}
	if res = call("", map[string]any{"sql": "SELECT 1"}); !res.IsError {
		t.Fatal("empty token accepted")
	}
}
