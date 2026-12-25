package tools

import (
	"context"
	"encoding/json"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// RegisterGmail adds gmail.search and gmail.send. Both are SIMULATED: they
// validate their arguments and return a fixed answer marked "simulated":
// true. Nothing is read from or sent to Google.
func RegisterGmail(s *server.MCPServer) {
	s.AddTool(mcp.NewTool(
		"gmail.search",
		mcp.WithDescription("SIMULATED: always returns no threads; does not call Gmail."),
		mcp.WithString("query", mcp.Required()),
		mcp.WithNumber("max", mcp.DefaultNumber(20)),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if _, err := req.RequireString("query"); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return simulated(map[string]any{"threads": []any{}})
	})

	s.AddTool(mcp.NewTool(
		"gmail.send",
		mcp.WithDescription("SIMULATED: sends nothing; returns sent=false."),
		mcp.WithString("to", mcp.Required()),
		mcp.WithString("subject", mcp.Required()),
		mcp.WithString("body", mcp.Required()),
		mcp.WithString("operation_id", mcp.Required()),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		for _, k := range []string{"to", "subject", "body", "operation_id"} {
			if _, err := req.RequireString(k); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
		}
		return simulated(map[string]any{"sent": false})
	})
}

func simulated(payload map[string]any) (*mcp.CallToolResult, error) {
	payload["simulated"] = true
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return mcp.NewToolResultText(string(b)), nil
}
