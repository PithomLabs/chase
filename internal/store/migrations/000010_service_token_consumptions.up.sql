-- Idempotent service-token consumption receipts.
-- One row per (tenant, token JTI): the first consume records the
-- invocation identity (operation, run, request fingerprint) and a
-- receipt; an exact retry of the same invocation returns the same
-- receipt instead of a replay rejection, while any reuse with a
-- different operation/run/invocation/fingerprint is rejected.
-- This makes worker-side retries after a lost response safe
-- without weakening single-use token semantics across invocations.

CREATE TABLE IF NOT EXISTS chase_service_token_consumptions (
  tenant_id           TEXT NOT NULL,
  jti                 TEXT NOT NULL,
  invocation_key      TEXT NOT NULL,
  audience            TEXT NOT NULL,
  operation           TEXT NOT NULL,
  run_id              TEXT NOT NULL DEFAULT '',
  request_fingerprint TEXT NOT NULL,
  receipt_id          TEXT NOT NULL,
  expires_at          TIMESTAMPTZ NOT NULL,
  consumed_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, jti),
  CONSTRAINT chase_service_token_consumptions_tenant_fk
    FOREIGN KEY (tenant_id) REFERENCES chase_tenants(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS chase_service_token_consumptions_expiry_idx
  ON chase_service_token_consumptions(expires_at);

DO $$
DECLARE
  tbl TEXT := 'chase_service_token_consumptions';
  pol TEXT := 'chase_service_token_consumptions_tenant_isolation';
BEGIN
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', tbl);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', tbl);
  IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = current_schema() AND tablename = tbl AND policyname = pol) THEN
    EXECUTE format('CREATE POLICY %I ON %I USING (tenant_id = current_setting(''app.tenant_id'', true)) WITH CHECK (tenant_id = current_setting(''app.tenant_id'', true))', pol, tbl);
  END IF;
END $$;
