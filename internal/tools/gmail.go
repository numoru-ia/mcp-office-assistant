package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/numoru-ia/mcp-office-assistant/internal/auth"
)

func RegisterGmail(s *server.MCPServer, a *auth.Service) {
	s.AddTool(mcp.NewTool(
		"gmail.search",
		mcp.WithDescription("Busca hilos con query tipo Gmail."),
		mcp.WithString("query", mcp.Required()),
		mcp.WithNumber("max", mcp.DefaultNumber(20)),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return mcp.NewToolResultText(`{"threads":[]}`), nil
	})

	s.AddTool(mcp.NewTool(
		"gmail.send",
		mcp.WithDescription("Envía correo desde la cuenta del usuario."),
		mcp.WithString("to", mcp.Required()),
		mcp.WithString("subject", mcp.Required()),
		mcp.WithString("body", mcp.Required()),
		mcp.WithString("operation_id", mcp.Required()),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return mcp.NewToolResultText(`{"sent":true}`), nil
	})
}
