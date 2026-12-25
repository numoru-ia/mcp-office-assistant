// Package auth resolves an opaque token to a principal (user, tenant) stored in Postgres.
package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

// Service validates opaque tokens against mcp_principals.
type Service struct {
	pool *pgxpool.Pool
	cfg  *oauth2.Config
}

// Principal is the caller behind an opaque token.
type Principal struct {
	UserID   string
	TenantID string
	Email    string
	Token    *oauth2.Token // Google OAuth token, kept for the Gmail/Calendar tools
}

// ErrInvalidToken is returned for unknown or revoked tokens.
var ErrInvalidToken = errors.New("auth: invalid or revoked token")

// ErrNoToken is returned when no opaque token was configured.
var ErrNoToken = errors.New("auth: no opaque token (set MCP_OPAQUE_TOKEN)")

// New builds a Service. The OAuth config is only used by TokenSource.
func New(pool *pgxpool.Pool, clientID, clientSecret string) *Service {
	return &Service{
		pool: pool,
		cfg: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			Endpoint:     google.Endpoint,
			Scopes: []string{
				"https://www.googleapis.com/auth/gmail.modify",
				"https://www.googleapis.com/auth/calendar",
			},
		},
	}
}

// Validate looks up the sha256 of the opaque token; revoked tokens are rejected.
// Only the hash is stored, never the token itself.
func (s *Service) Validate(ctx context.Context, opaque string) (*Principal, error) {
	if opaque == "" {
		return nil, ErrNoToken
	}
	row := s.pool.QueryRow(ctx, `
		SELECT user_id::text, tenant_id::text, email,
		       oauth_access_token, oauth_refresh_token, oauth_expires_at
		FROM mcp_principals
		WHERE opaque_token_hash = digest($1, 'sha256') AND revoked_at IS NULL
	`, opaque)
	var p Principal
	var at, rt string
	var exp time.Time
	if err := row.Scan(&p.UserID, &p.TenantID, &p.Email, &at, &rt, &exp); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInvalidToken
		}
		return nil, fmt.Errorf("auth: lookup: %w", err)
	}
	p.Token = &oauth2.Token{AccessToken: at, RefreshToken: rt, Expiry: exp}
	return &p, nil
}

// TokenSource returns a Google token source that refreshes the principal's
// token when it expires. Not used yet: Gmail and Calendar are simulated.
func (s *Service) TokenSource(ctx context.Context, p *Principal) oauth2.TokenSource {
	return s.cfg.TokenSource(ctx, p.Token)
}
