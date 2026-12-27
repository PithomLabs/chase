-- CHASE v0.2.12 remediation migration:
-- Owner identity binding, browser-bound OAuth state, case-scoped Gmail,
-- Stripe SaaS mapping, atomic run-event sequence, and tenant-consistent FKs.

ALTER TABLE chase_memberships ADD COLUMN IF NOT EXISTS google_sub TEXT NOT NULL DEFAULT '';
ALTER TABLE chase_memberships ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();

ALTER TABLE chase_gmail_connections ADD COLUMN IF NOT EXISTS google_sub TEXT NOT NULL DEFAULT '';
ALTER TABLE chase_gmail_connections ADD COLUMN IF NOT EXISTS mailbox_email TEXT NOT NULL DEFAULT '';
ALTER TABLE chase_gmail_connections ADD COLUMN IF NOT EXISTS revoked_at TIMESTAMPTZ;

ALTER TABLE chase_gmail_messages ADD COLUMN IF NOT EXISTS client_id TEXT NOT NULL DEFAULT '';
ALTER TABLE chase_gmail_messages ADD COLUMN IF NOT EXISTS invoice_id TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS chase_gmail_messages_case_idx
  ON chase_gmail_messages(tenant_id, client_id, invoice_id, received_at DESC);

-- Short-lived OAuth state (pre-authentication, no tenant RLS).
CREATE TABLE IF NOT EXISTS chase_oauth_states (
  state_hash       TEXT PRIMARY KEY,
  kind              TEXT NOT NULL CHECK (kind IN ('oidc','gmail')),
  tenant_id       TEXT NOT NULL DEFAULT '',
  principal        TEXT NOT NULL DEFAULT '',
  browser_hash     TEXT NOT NULL,
  nonce             TEXT NOT NULL DEFAULT '',
  code_verifier   TEXT NOT NULL DEFAULT '',
  redirect_uri    TEXT NOT NULL DEFAULT '',
  expires_at       TIMESTAMPTZ NOT NULL,
  used_at          TIMESTAMPTZ,
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS chase_oauth_states_expiry_idx ON chase_oauth_states(expires_at);

-- Monotonic, concurrent-safe run-event sequence.
ALTER TABLE chase_agent_run_events ALTER COLUMN seq TYPE BIGINT;
CREATE SEQUENCE IF NOT EXISTS chase_agent_run_event_seq;
SELECT setval('chase_agent_run_event_seq',
  GREATEST(COALESCE((SELECT max(seq) FROM chase_agent_run_events), 0), 1), true);

-- Per-call component replay guard (component identity + unique nonce).
CREATE TABLE IF NOT EXISTS chase_component_nonces (
  component  TEXT NOT NULL,
  nonce      TEXT NOT NULL,
  expires_at TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (component, nonce)
);
CREATE INDEX IF NOT EXISTS chase_component_nonces_expiry_idx ON chase_component_nonces(expires_at);

-- Stripe is CHASE SaaS subscription billing only; never Promise Ledger payment.
CREATE TABLE IF NOT EXISTS chase_stripe_customers (
  tenant_id          TEXT PRIMARY KEY,
  stripe_customer_id TEXT NOT NULL UNIQUE,
  created_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS chase_stripe_checkouts (
  session_id  TEXT PRIMARY KEY,
  tenant_id   TEXT NOT NULL,
  plan        TEXT NOT NULL DEFAULT '',
  price_id    TEXT NOT NULL DEFAULT '',
  customer_id TEXT NOT NULL DEFAULT '',
  status      TEXT NOT NULL DEFAULT 'created',
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS chase_stripe_checkouts_tenant_idx ON chase_stripe_checkouts(tenant_id);
CREATE TABLE IF NOT EXISTS chase_entitlements (
  tenant_id              TEXT PRIMARY KEY,
  plan                    TEXT NOT NULL DEFAULT '',
  status                  TEXT NOT NULL DEFAULT 'inactive',
  stripe_customer_id    TEXT NOT NULL DEFAULT '',
  stripe_subscription_id TEXT NOT NULL DEFAULT '',
  updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Tenant-consistency unique keys (parents of composite FKs).
ALTER TABLE chase_clients ADD CONSTRAINT chase_clients_tenant_id_key UNIQUE (tenant_id, id);
ALTER TABLE chase_invoices ADD CONSTRAINT chase_invoices_tenant_id_key UNIQUE (tenant_id, id);
ALTER TABLE chase_documents ADD CONSTRAINT chase_documents_tenant_id_key UNIQUE (tenant_id, id);
ALTER TABLE chase_evidence_refs ADD CONSTRAINT chase_evidence_refs_tenant_id_key UNIQUE (tenant_id, id);
ALTER TABLE chase_agent_runs ADD CONSTRAINT chase_agent_runs_tenant_id_key UNIQUE (tenant_id, id);
ALTER TABLE chase_proposals ADD CONSTRAINT chase_proposals_tenant_id_key UNIQUE (tenant_id, id);
ALTER TABLE chase_approvals ADD CONSTRAINT chase_approvals_tenant_id_key UNIQUE (tenant_id, id);
ALTER TABLE chase_external_actions ADD CONSTRAINT chase_external_actions_tenant_id_key UNIQUE (tenant_id, id);

-- Composite tenant-consistent foreign keys. Every referenced row must belong
-- to the same tenant as the referencing row.
ALTER TABLE chase_memberships
  ADD CONSTRAINT chase_memberships_tenant_fk FOREIGN KEY (tenant_id) REFERENCES chase_tenants(id) ON DELETE CASCADE;
ALTER TABLE chase_clients
  ADD CONSTRAINT chase_clients_tenant_fk FOREIGN KEY (tenant_id) REFERENCES chase_tenants(id) ON DELETE CASCADE;
ALTER TABLE chase_invoices
  ADD CONSTRAINT chase_invoices_client_fk FOREIGN KEY (tenant_id, client_id) REFERENCES chase_clients(tenant_id, id);
ALTER TABLE chase_documents
  ADD CONSTRAINT chase_documents_client_fk FOREIGN KEY (tenant_id, client_id) REFERENCES chase_clients(tenant_id, id);
ALTER TABLE chase_governing_sows
  ADD CONSTRAINT chase_sows_client_fk FOREIGN KEY (tenant_id, client_id) REFERENCES chase_clients(tenant_id, id);
ALTER TABLE chase_governing_sows
  ADD CONSTRAINT chase_sows_document_fk FOREIGN KEY (tenant_id, document_id) REFERENCES chase_documents(tenant_id, id);
ALTER TABLE chase_evidence_refs
  ADD CONSTRAINT chase_evidence_document_fk FOREIGN KEY (tenant_id, document_id) REFERENCES chase_documents(tenant_id, id);
ALTER TABLE chase_gmail_connections
  ADD CONSTRAINT chase_gmail_connections_tenant_fk FOREIGN KEY (tenant_id) REFERENCES chase_tenants(id) ON DELETE CASCADE;
ALTER TABLE chase_gmail_messages
  ADD CONSTRAINT chase_gmail_messages_tenant_fk FOREIGN KEY (tenant_id) REFERENCES chase_tenants(id) ON DELETE CASCADE;
ALTER TABLE chase_agent_runs
  ADD CONSTRAINT chase_agent_runs_invoice_fk FOREIGN KEY (tenant_id, invoice_id) REFERENCES chase_invoices(tenant_id, id);
ALTER TABLE chase_agent_run_events
  ADD CONSTRAINT chase_agent_run_events_run_fk FOREIGN KEY (tenant_id, run_id) REFERENCES chase_agent_runs(tenant_id, id) ON DELETE CASCADE;
ALTER TABLE chase_proposals
  ADD CONSTRAINT chase_proposals_run_fk FOREIGN KEY (tenant_id, run_id) REFERENCES chase_agent_runs(tenant_id, id);
ALTER TABLE chase_proposals
  ADD CONSTRAINT chase_proposals_invoice_fk FOREIGN KEY (tenant_id, invoice_id) REFERENCES chase_invoices(tenant_id, id);
ALTER TABLE chase_approvals
  ADD CONSTRAINT chase_approvals_proposal_fk FOREIGN KEY (tenant_id, proposal_id) REFERENCES chase_proposals(tenant_id, id);
ALTER TABLE chase_external_actions
  ADD CONSTRAINT chase_external_actions_approval_fk FOREIGN KEY (tenant_id, approval_id) REFERENCES chase_approvals(tenant_id, id);
ALTER TABLE chase_send_receipts
  ADD CONSTRAINT chase_send_receipts_tenant_fk FOREIGN KEY (tenant_id) REFERENCES chase_tenants(id) ON DELETE CASCADE;
ALTER TABLE chase_notifications
  ADD CONSTRAINT chase_notifications_tenant_fk FOREIGN KEY (tenant_id) REFERENCES chase_tenants(id) ON DELETE CASCADE;
ALTER TABLE chase_stripe_customers
  ADD CONSTRAINT chase_stripe_customers_tenant_fk FOREIGN KEY (tenant_id) REFERENCES chase_tenants(id) ON DELETE CASCADE;
ALTER TABLE chase_stripe_checkouts
  ADD CONSTRAINT chase_stripe_checkouts_tenant_fk FOREIGN KEY (tenant_id) REFERENCES chase_tenants(id) ON DELETE CASCADE;
ALTER TABLE chase_entitlements
  ADD CONSTRAINT chase_entitlements_tenant_fk FOREIGN KEY (tenant_id) REFERENCES chase_tenants(id) ON DELETE CASCADE;
ALTER TABLE chase_stripe_events
  ADD CONSTRAINT chase_stripe_events_tenant_fk FOREIGN KEY (tenant_id) REFERENCES chase_tenants(id) ON DELETE CASCADE;
ALTER TABLE chase_resend_events
  ADD CONSTRAINT chase_resend_events_tenant_fk FOREIGN KEY (tenant_id) REFERENCES chase_tenants(id) ON DELETE CASCADE;
ALTER TABLE chase_audit_records
  ADD CONSTRAINT chase_audit_records_tenant_fk FOREIGN KEY (tenant_id) REFERENCES chase_tenants(id) ON DELETE CASCADE;

-- RLS for the new SaaS linkage tables.
DO $$
DECLARE tbl TEXT; pol TEXT;
BEGIN
  FOREACH tbl IN ARRAY ARRAY['chase_stripe_customers','chase_stripe_checkouts','chase_entitlements']
  LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', tbl);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', tbl);
    pol := tbl || '_tenant_isolation';
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = current_schema() AND tablename = tbl AND policyname = pol) THEN
      EXECUTE format('CREATE POLICY %I ON %I USING (tenant_id = current_setting(''app.tenant_id'', true)) WITH CHECK (tenant_id = current_setting(''app.tenant_id'', true))', pol, tbl);
    END IF;
  END LOOP;
END $$;

-- Narrow SECURITY DEFINER lookups used only to attribute signed provider
-- webhooks to a known tenant resource. They expose only a tenant identifier.
CREATE OR REPLACE FUNCTION chase_tenant_for_checkout(p_session TEXT) RETURNS TEXT
LANGUAGE sql SECURITY DEFINER SET search_path = public AS $$
  SELECT tenant_id FROM chase_stripe_checkouts WHERE session_id = p_session LIMIT 1
$$;
CREATE OR REPLACE FUNCTION chase_tenant_for_stripe_customer(p_customer TEXT) RETURNS TEXT
LANGUAGE sql SECURITY DEFINER SET search_path = public AS $$
  SELECT tenant_id FROM chase_stripe_customers WHERE stripe_customer_id = p_customer LIMIT 1
$$;
CREATE OR REPLACE FUNCTION chase_tenant_for_notification(p_provider_id TEXT) RETURNS TEXT
LANGUAGE sql SECURITY DEFINER SET search_path = public AS $$
  SELECT tenant_id FROM chase_notifications WHERE provider_id = p_provider_id LIMIT 1
$$;
GRANT EXECUTE ON FUNCTION chase_tenant_for_checkout(TEXT) TO PUBLIC;
GRANT EXECUTE ON FUNCTION chase_tenant_for_stripe_customer(TEXT) TO PUBLIC;
GRANT EXECUTE ON FUNCTION chase_tenant_for_notification(TEXT) TO PUBLIC;
