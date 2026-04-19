CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS mcp_principals (
    user_id             uuid PRIMARY KEY,
    tenant_id           uuid NOT NULL,
    email               text NOT NULL,
    opaque_token_hash   bytea NOT NULL UNIQUE,
    oauth_access_token  text NOT NULL,
    oauth_refresh_token text NOT NULL,
    oauth_expires_at    timestamptz NOT NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    revoked_at          timestamptz
);

CREATE TABLE IF NOT EXISTS mcp_operations (
    tenant_id    uuid NOT NULL,
    operation_id text NOT NULL,
    tool         text NOT NULL,
    result_json  jsonb NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, operation_id)
);
