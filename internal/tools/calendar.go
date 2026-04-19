package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/numoru-ia/mcp-office-assistant/internal/auth"
)

func RegisterCalendar(s *server.MCPServer, a *auth.Service) {
	s.AddTool(mcp.NewTool(
		"calendar.find_slot",
		mcp.WithDescription("Encuentra huecos respetando TZ."),
		mcp.WithString("timezone", mcp.DefaultString("America/Mexico_City")),
		mcp.WithString("from"),
		mcp.WithString("to"),
		mcp.WithNumber("duration_min", mcp.DefaultNumber(30)),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return mcp.NewToolResultText(`{"slots":[]}`), nil
	})

	s.AddTool(mcp.NewTool(
		"calendar.create_event",
		mcp.WithDescription("Crea evento con invitados."),
		mcp.WithString("title", mcp.Required()),
		mcp.WithString("start_iso", mcp.Required()),
		mcp.WithString("end_iso", mcp.Required()),
		mcp.WithArray("attendees"),
		mcp.WithString("operation_id", mcp.Required()),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return mcp.NewToolResultText(`{"event_id":"stub"}`), nil
	})
}
