package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// RegisterCalendar adds calendar.find_slot and calendar.create_event. Both are
// SIMULATED: nothing is read from or written to Google Calendar.
func RegisterCalendar(s *server.MCPServer) {
	s.AddTool(mcp.NewTool(
		"calendar.find_slot",
		mcp.WithDescription("SIMULATED: always returns no free slots; does not call Google Calendar."),
		mcp.WithString("timezone", mcp.DefaultString("America/Mexico_City")),
		mcp.WithString("from"),
		mcp.WithString("to"),
		mcp.WithNumber("duration_min", mcp.DefaultNumber(30)),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return simulated(map[string]any{"slots": []any{}})
	})

	s.AddTool(mcp.NewTool(
		"calendar.create_event",
		mcp.WithDescription("SIMULATED: creates nothing; returns created=false."),
		mcp.WithString("title", mcp.Required()),
		mcp.WithString("start_iso", mcp.Required()),
		mcp.WithString("end_iso", mcp.Required()),
		mcp.WithArray("attendees", mcp.WithStringItems()),
		mcp.WithString("operation_id", mcp.Required()),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		for _, k := range []string{"title", "start_iso", "end_iso", "operation_id"} {
			if _, err := req.RequireString(k); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
		}
		return simulated(map[string]any{"created": false})
	})
}
