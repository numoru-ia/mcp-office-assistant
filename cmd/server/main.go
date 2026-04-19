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
	authSvc := auth.New(pool, os.Getenv("GOOGLE_CLIENT_ID"), os.Getenv("GOOGLE_CLIENT_SECRET"))

	srv := server.NewMCPServer(
		"numoru-office-assistant", "0.2.0",
		server.WithToolCapabilities(true),
		server.WithResourceCapabilities(true),
		server.WithLogging(),
	)
	tools.RegisterPostgres(srv, pool, authSvc)
	tools.RegisterGmail(srv, authSvc)
	tools.RegisterCalendar(srv, authSvc)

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
