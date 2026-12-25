package tools

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/numoru-ia/mcp-office-assistant/internal/auth"
)

// MaxRows is the hard cap on rows returned by pg.query, whatever limit is asked.
const MaxRows = 500

var selectOnly = regexp.MustCompile(`(?is)^\s*SELECT\b`)

// ErrNotSelect is returned when the SQL does not start with SELECT.
var ErrNotSelect = errors.New("pg.query: only SELECT is allowed")

// RegisterPostgres adds pg.query, the one tool backed by a real system.
func RegisterPostgres(s *server.MCPServer, pool *pgxpool.Pool, a *auth.Service, token string) {
	s.AddTool(mcp.NewTool(
		"pg.query",
		mcp.WithDescription("Runs one SELECT in a read-only transaction scoped to the caller's tenant by Postgres row-level security. At most 500 rows."),
		mcp.WithString("sql", mcp.Required(), mcp.Description("A single SELECT statement")),
		mcp.WithNumber("limit", mcp.DefaultNumber(100), mcp.Description("Rows to return, 1-500")),
	), QueryHandler(pool, a, token))
}

// QueryHandler validates the principal, then runs the SELECT in a read-only
// transaction with app.current_tenant set for that transaction only.
func QueryHandler(pool *pgxpool.Pool, a *auth.Service, token string) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		principal, err := a.Validate(ctx, token)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		sql, err := req.RequireString("sql")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if !selectOnly.MatchString(sql) {
			return mcp.NewToolResultError(ErrNotSelect.Error()), nil
		}
		limit := req.GetInt("limit", 100)
		if limit < 1 || limit > MaxRows {
			limit = MaxRows
		}
		out, err := runSelect(ctx, pool, principal.TenantID, sql, limit)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		b, err := json.Marshal(out)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(string(b)), nil
	}
}

func runSelect(ctx context.Context, pool *pgxpool.Pool, tenantID, sql string, limit int) ([]map[string]any, error) {
	// Read-only: even a SELECT that calls a writing function fails here.
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	// SET does not take bind parameters; set_config(..., true) is the
	// parameterised, transaction-local equivalent of SET LOCAL.
	if _, err := tx.Exec(ctx, "SELECT set_config('app.current_tenant', $1, true)", tenantID); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	fields := rows.FieldDescriptions()
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, err
		}
		row := make(map[string]any, len(vals))
		for i, v := range vals {
			row[fields[i].Name] = v
		}
		out = append(out, row)
		if len(out) >= limit {
			break
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}
