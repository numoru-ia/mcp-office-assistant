// Command server runs mcp-office-assistant over stdio (default) or streamable HTTP.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mark3labs/mcp-go/server"

	"github.com/numoru-ia/mcp-office-assistant/internal/auth"
	"github.com/numoru-ia/mcp-office-assistant/internal/tools"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))

	pool, err := pgxpool.New(context.Background(), os.Getenv("DATABASE_URL"))
	if err != nil {
		logger.Error("pgxpool", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	authSvc := auth.New(pool, os.Getenv("GOOGLE_CLIENT_ID"), os.Getenv("GOOGLE_CLIENT_SECRET"))

	// One process serves one principal: the opaque token comes from the
	// environment, never from tool arguments the model could write.
	token := os.Getenv("MCP_OPAQUE_TOKEN")

	srv := server.NewMCPServer(
		"numoru-office-assistant", "0.3.0",
		server.WithToolCapabilities(false),
		server.WithLogging(),
	)
	tools.RegisterPostgres(srv, pool, authSvc, token)
	tools.RegisterGmail(srv)
	tools.RegisterCalendar(srv)

	switch os.Getenv("MCP_TRANSPORT") {
	case "http":
		addr := ":" + getenv("MCP_PORT", "8080")
		logger.Info("http", "addr", addr)
		if err := server.NewStreamableHTTPServer(srv).Start(addr); err != nil {
			logger.Error("http", "err", err)
			os.Exit(1)
		}
	default:
		if err := server.ServeStdio(srv); err != nil {
			logger.Error("stdio", "err", err)
			os.Exit(1)
		}
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
