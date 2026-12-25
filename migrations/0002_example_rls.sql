-- Example application table protected by row-level security.
-- FORCE makes the policy apply to the table owner too; without it, a server
-- connecting as the owner would see every tenant's rows.
CREATE TABLE IF NOT EXISTS contacts (
    id        bigserial PRIMARY KEY,
    tenant_id uuid NOT NULL,
    name      text NOT NULL,
    email     text
);

ALTER TABLE contacts ENABLE ROW LEVEL SECURITY;
ALTER TABLE contacts FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS tenant_isolation ON contacts;
CREATE POLICY tenant_isolation ON contacts
  USING (tenant_id::text = current_setting('app.current_tenant', true));
