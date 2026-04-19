package tools

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/numoru-ia/mcp-office-assistant/internal/auth"
)

var selectOnly = regexp.MustCompile(`(?is)^\s*SELECT\b`)

func RegisterPostgres(s *server.MCPServer, pool *pgxpool.Pool, a *auth.Service) {
	s.AddTool(mcp.NewTool(
		"pg.query",
		mcp.WithDescription("SELECT sobre tablas permitidas; respeta RLS por tenant."),
		mcp.WithString("sql", mcp.Required()),
		mcp.WithNumber("limit", mcp.DefaultNumber(100)),
	), queryHandler(pool, a))
}

func queryHandler(pool *pgxpool.Pool, a *auth.Service) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		tok, _ := req.Params.Arguments["_opaque_token"].(string)
		principal, err := a.Validate(ctx, tok)
		if err != nil {
			return nil, err
		}
		sql, _ := req.Params.Arguments["sql"].(string)
		if !selectOnly.MatchString(sql) {
			return nil, errors.New("sólo SELECT")
		}
		tx, err := pool.Begin(ctx)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, "SET LOCAL app.current_tenant = $1", principal.TenantID); err != nil {
			return nil, err
		}
		rows, err := tx.Query(ctx, sql)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []map[string]any
		for rows.Next() {
			vals, err := rows.Values()
			if err != nil {
				return nil, err
			}
			row := make(map[string]any)
			for i, v := range vals {
				row[string(rows.FieldDescriptions()[i].Name)] = v
			}
			out = append(out, row)
			if len(out) >= 500 {
				break
			}
		}
		b, _ := json.Marshal(out)
		return mcp.NewToolResultText(string(b)), tx.Commit(ctx)
	}
}
