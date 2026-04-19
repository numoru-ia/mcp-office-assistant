package auth

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

type Service struct {
	pool *pgxpool.Pool
	cfg  *oauth2.Config
}

type Principal struct {
	UserID    string
	TenantID  string
	Email     string
	Token     *oauth2.Token
}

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

func (s *Service) Validate(ctx context.Context, opaque string) (*Principal, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT user_id::text, tenant_id::text, email,
		       oauth_access_token, oauth_refresh_token, oauth_expires_at
		FROM mcp_principals WHERE opaque_token_hash = digest($1,'sha256') AND revoked_at IS NULL
	`, opaque)
	var p Principal
	var at, rt string
	var exp time.Time
	if err := row.Scan(&p.UserID, &p.TenantID, &p.Email, &at, &rt, &exp); err != nil {
		return nil, err
	}
	p.Token = &oauth2.Token{AccessToken: at, RefreshToken: rt, Expiry: exp}
	if time.Until(p.Token.Expiry) < 5*time.Minute {
		fresh, err := s.cfg.TokenSource(ctx, p.Token).Token()
		if err != nil {
			return nil, err
		}
		p.Token = fresh
	}
	return &p, nil
}
