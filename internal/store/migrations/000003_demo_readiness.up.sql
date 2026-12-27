-- CHASE demo-readiness migration:
-- trusted Gmail thread-to-case bindings, run-bound server evidence refs, and
-- durable Core-issued token replay protection.

CREATE TABLE IF NOT EXISTS chase_gmail_thread_bindings (
  tenant_id      TEXT NOT NULL,
  thread_id      TEXT NOT NULL,
  client_id      TEXT NOT NULL,
  invoice_id     TEXT NOT NULL,
  binding_source TEXT NOT NULL DEFAULT 'config',
  confirmed_by   TEXT NOT NULL DEFAULT '',
  confirmed_at   TIMESTAMPTZ,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, thread_id),
  CONSTRAINT chase_gmail_thread_bindings_tenant_fk
    FOREIGN KEY (tenant_id) REFERENCES chase_tenants(id) ON DELETE CASCADE,
  CONSTRAINT chase_gmail_thread_bindings_client_fk
    FOREIGN KEY (tenant_id, client_id) REFERENCES chase_clients(tenant_id, id),
  CONSTRAINT chase_gmail_thread_bindings_invoice_fk
    FOREIGN KEY (tenant_id, invoice_id) REFERENCES chase_invoices(tenant_id, id)
);
CREATE INDEX IF NOT EXISTS chase_gmail_thread_bindings_case_idx
  ON chase_gmail_thread_bindings(tenant_id, client_id, invoice_id);

ALTER TABLE chase_evidence_refs ADD COLUMN IF NOT EXISTS run_id TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS chase_evidence_refs_run_idx
  ON chase_evidence_refs(tenant_id, run_id);

CREATE TABLE IF NOT EXISTS chase_token_nonces (
  tenant_id  TEXT NOT NULL,
  jti        TEXT NOT NULL,
  audience   TEXT NOT NULL,
  operation  TEXT NOT NULL,
  expires_at TIMESTAMPTZ NOT NULL,
  consumed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, jti, operation),
  CONSTRAINT chase_token_nonces_tenant_fk
    FOREIGN KEY (tenant_id) REFERENCES chase_tenants(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS chase_token_nonces_expiry_idx
  ON chase_token_nonces(expires_at);

DO $$
DECLARE
  tbl TEXT;
  pol TEXT;
BEGIN
  FOREACH tbl IN ARRAY ARRAY['chase_gmail_thread_bindings','chase_token_nonces']
  LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', tbl);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', tbl);
    pol := tbl || '_tenant_isolation';
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = current_schema() AND tablename = tbl AND policyname = pol) THEN
      EXECUTE format('CREATE POLICY %I ON %I USING (tenant_id = current_setting(''app.tenant_id'', true)) WITH CHECK (tenant_id = current_setting(''app.tenant_id'', true))', pol, tbl);
    END IF;
  END LOOP;
END $$;
