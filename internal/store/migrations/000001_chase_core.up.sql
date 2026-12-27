-- CHASE v0.2.12 core schema.
-- Every tenant-owned table has tenant_id and forced RLS using the
-- transaction-local GUC installed by Miniapp Studio (app.tenant_id).
CREATE TABLE IF NOT EXISTS chase_tenants (
  id                 TEXT PRIMARY KEY,
  name               TEXT NOT NULL,
  owner_email        TEXT NOT NULL,
  box_root_id       TEXT NOT NULL DEFAULT '',
  pinecone_namespace TEXT NOT NULL DEFAULT '',
  created_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS chase_memberships (
  tenant_id  TEXT NOT NULL,
  principal  TEXT NOT NULL,
  role       TEXT NOT NULL DEFAULT 'owner',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, principal)
);

CREATE TABLE IF NOT EXISTS chase_clients (
  id            TEXT PRIMARY KEY,
  tenant_id     TEXT NOT NULL,
  name          TEXT NOT NULL,
  contact_email TEXT NOT NULL,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS chase_clients_tenant_idx ON chase_clients(tenant_id);

CREATE TABLE IF NOT EXISTS chase_invoices (
  id               TEXT PRIMARY KEY,
  tenant_id        TEXT NOT NULL,
  client_id        TEXT NOT NULL,
  number           TEXT NOT NULL,
  amount_minor     BIGINT NOT NULL,
  currency         TEXT NOT NULL DEFAULT 'USD',
  due_date         TIMESTAMPTZ NOT NULL,
  payment_state    TEXT NOT NULL DEFAULT 'unpaid' CHECK (payment_state IN ('unpaid','paid')),
  collection_state TEXT NOT NULL DEFAULT 'disputed' CHECK (collection_state IN ('disputed','paused')),
  pause_reason     TEXT NOT NULL DEFAULT '',
  revision         BIGINT NOT NULL DEFAULT 1,
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS chase_invoices_tenant_idx ON chase_invoices(tenant_id);

CREATE TABLE IF NOT EXISTS chase_documents (
  id             TEXT PRIMARY KEY,
  tenant_id      TEXT NOT NULL,
  client_id      TEXT NOT NULL,
  relationship   TEXT NOT NULL,
  title          TEXT NOT NULL DEFAULT '',
  box_folder_id TEXT NOT NULL DEFAULT '',
  box_file_id   TEXT NOT NULL,
  box_version_id TEXT NOT NULL,
  content_hash   TEXT NOT NULL DEFAULT '',
  verified       BOOLEAN NOT NULL DEFAULT FALSE,
  page_count     INT NOT NULL DEFAULT 0,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS chase_documents_tenant_idx ON chase_documents(tenant_id);

CREATE TABLE IF NOT EXISTS chase_governing_sows (
  id             TEXT PRIMARY KEY,
  tenant_id      TEXT NOT NULL,
  client_id      TEXT NOT NULL,
  document_id    TEXT NOT NULL,
  box_file_id   TEXT NOT NULL,
  box_version_id TEXT NOT NULL,
  effective_from TIMESTAMPTZ NOT NULL,
  effective_to   TIMESTAMPTZ,
  active         BOOLEAN NOT NULL DEFAULT TRUE,
  verified       BOOLEAN NOT NULL DEFAULT FALSE,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS chase_sows_tenant_client_idx ON chase_governing_sows(tenant_id, client_id);

CREATE TABLE IF NOT EXISTS chase_evidence_refs (
  id             TEXT PRIMARY KEY,
  tenant_id      TEXT NOT NULL,
  document_id    TEXT NOT NULL,
  box_file_id   TEXT NOT NULL,
  box_version_id TEXT NOT NULL,
  content_hash   TEXT NOT NULL DEFAULT '',
  page           INT NOT NULL,
  section        TEXT NOT NULL DEFAULT '',
  passage        TEXT NOT NULL,
  verified       BOOLEAN NOT NULL DEFAULT FALSE,
  reason         TEXT NOT NULL DEFAULT '',
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS chase_evidence_tenant_idx ON chase_evidence_refs(tenant_id);

CREATE TABLE IF NOT EXISTS chase_gmail_connections (
  tenant_id                 TEXT PRIMARY KEY,
  owner_email               TEXT NOT NULL,
  encrypted_refresh_token   TEXT NOT NULL DEFAULT '',
  key_version               TEXT NOT NULL DEFAULT '',
  status                    TEXT NOT NULL DEFAULT 'disconnected',
  token_version             INT NOT NULL DEFAULT 1,
  updated_at                TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS chase_gmail_messages (
  tenant_id   TEXT NOT NULL,
  id          TEXT NOT NULL,
  thread_id   TEXT NOT NULL,
  from_addr   TEXT NOT NULL,
  to_addr     TEXT NOT NULL,
  subject     TEXT NOT NULL,
  snippet     TEXT NOT NULL DEFAULT '',
  body_text   TEXT NOT NULL DEFAULT '',
  received_at TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (tenant_id, id)
);
CREATE INDEX IF NOT EXISTS chase_gmail_thread_idx ON chase_gmail_messages(tenant_id, thread_id, received_at);

CREATE TABLE IF NOT EXISTS chase_agent_runs (
  id          TEXT PRIMARY KEY,
  tenant_id   TEXT NOT NULL,
  invoice_id  TEXT NOT NULL,
  status      TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','claimed','running','completed','failed')),
  claimed_by  TEXT NOT NULL DEFAULT '',
  lease_until TIMESTAMPTZ,
  error_code  TEXT NOT NULL DEFAULT '',
  revision    BIGINT NOT NULL DEFAULT 1,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS chase_agent_runs_tenant_idx ON chase_agent_runs(tenant_id, status);

CREATE TABLE IF NOT EXISTS chase_agent_run_events (
  tenant_id  TEXT NOT NULL,
  run_id     TEXT NOT NULL,
  seq        INT NOT NULL,
  step       TEXT NOT NULL,
  status     TEXT NOT NULL DEFAULT 'running',
  detail     TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, run_id, seq)
);

CREATE TABLE IF NOT EXISTS chase_proposals (
  id               TEXT PRIMARY KEY,
  tenant_id        TEXT NOT NULL,
  run_id           TEXT NOT NULL,
  invoice_id       TEXT NOT NULL,
  base_revision    BIGINT NOT NULL,
  client_email     TEXT NOT NULL,
  subject          TEXT NOT NULL,
  body             TEXT NOT NULL,
  action           TEXT NOT NULL,
  facts_json       JSONB NOT NULL DEFAULT '[]'::jsonb,
  evidence_json     JSONB NOT NULL DEFAULT '[]'::jsonb,
  explanation      TEXT NOT NULL DEFAULT '',
  limitations      TEXT NOT NULL DEFAULT '',
  digest           TEXT NOT NULL,
  status           TEXT NOT NULL DEFAULT 'pending',
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS chase_proposals_tenant_idx ON chase_proposals(tenant_id, invoice_id);
CREATE UNIQUE INDEX IF NOT EXISTS chase_proposals_run_idx ON chase_proposals(tenant_id, run_id);

CREATE TABLE IF NOT EXISTS chase_approvals (
  id                TEXT PRIMARY KEY,
  tenant_id         TEXT NOT NULL,
  proposal_id       TEXT NOT NULL,
  owner             TEXT NOT NULL,
  action            TEXT NOT NULL,
  recipient         TEXT NOT NULL,
  subject           TEXT NOT NULL,
  body_digest       TEXT NOT NULL,
  payload_digest    TEXT NOT NULL,
  flow_exec_ref     TEXT NOT NULL DEFAULT '',
  invoice_revision  BIGINT NOT NULL,
  status            TEXT NOT NULL DEFAULT 'pending',
  expires_at        TIMESTAMPTZ NOT NULL,
  consumed_at       TIMESTAMPTZ,
  created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS chase_approvals_tenant_idx ON chase_approvals(tenant_id, proposal_id);

CREATE TABLE IF NOT EXISTS chase_external_actions (
  id           TEXT PRIMARY KEY,
  tenant_id    TEXT NOT NULL,
  approval_id  TEXT NOT NULL,
  effect_id    TEXT NOT NULL,
  provider     TEXT NOT NULL DEFAULT 'gmail',
  status       TEXT NOT NULL DEFAULT 'pending',
  provider_ref TEXT NOT NULL DEFAULT '',
  thread_id    TEXT NOT NULL DEFAULT '',
  evidence     TEXT NOT NULL DEFAULT '',
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS chase_actions_tenant_idx ON chase_external_actions(tenant_id, approval_id);

CREATE TABLE IF NOT EXISTS chase_send_receipts (
  id                  TEXT PRIMARY KEY,
  tenant_id           TEXT NOT NULL,
  effect_id           TEXT NOT NULL,
  provider_message_id TEXT NOT NULL DEFAULT '',
  thread_id           TEXT NOT NULL DEFAULT '',
  raw_evidence        JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS chase_notifications (
  id          TEXT PRIMARY KEY,
  tenant_id   TEXT NOT NULL,
  kind        TEXT NOT NULL,
  recipient   TEXT NOT NULL,
  subject     TEXT NOT NULL,
  status      TEXT NOT NULL DEFAULT 'queued',
  provider_id TEXT NOT NULL DEFAULT '',
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS chase_stripe_events (
  tenant_id  TEXT NOT NULL,
  event_id   TEXT NOT NULL,
  event_type TEXT NOT NULL,
  processed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, event_id)
);

CREATE TABLE IF NOT EXISTS chase_resend_events (
  tenant_id  TEXT NOT NULL,
  event_id   TEXT NOT NULL,
  event_type TEXT NOT NULL,
  processed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, event_id)
);

CREATE TABLE IF NOT EXISTS chase_audit_records (
  id         BIGSERIAL PRIMARY KEY,
  tenant_id  TEXT NOT NULL,
  actor      TEXT NOT NULL,
  action     TEXT NOT NULL,
  object     TEXT NOT NULL DEFAULT '',
  detail     JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Core-owned operator sessions (T1 webauth.Store implementation). Tokens are
-- stored as SHA-256 hashes only; this table is pre-authentication and is not
-- tenant-RLS scoped.
CREATE TABLE IF NOT EXISTS chase_sessions (
  token_hash TEXT PRIMARY KEY,
  session_id TEXT NOT NULL,
  tenant_id  TEXT NOT NULL,
  principal  TEXT NOT NULL,
  values     JSONB NOT NULL DEFAULT '{}'::jsonb,
  expires_at TIMESTAMPTZ NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS chase_sessions_expiry_idx ON chase_sessions(expires_at);

-- Forced RLS for every tenant-owned table.
DO $$
DECLARE
  tbl TEXT;
  pol TEXT;
BEGIN
  FOREACH tbl IN ARRAY ARRAY[
    'chase_clients','chase_invoices','chase_documents','chase_governing_sows',
    'chase_evidence_refs','chase_gmail_connections','chase_gmail_messages',
    'chase_agent_runs','chase_agent_run_events','chase_proposals','chase_approvals',
    'chase_external_actions','chase_send_receipts','chase_notifications',
    'chase_stripe_events','chase_resend_events','chase_audit_records'
  ]
  LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', tbl);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', tbl);
    pol := tbl || '_tenant_isolation';
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = current_schema() AND tablename = tbl AND policyname = pol) THEN
      EXECUTE format('CREATE POLICY %I ON %I USING (tenant_id = current_setting(''app.tenant_id'', true)) WITH CHECK (tenant_id = current_setting(''app.tenant_id'', true))', pol, tbl);
    END IF;
  END LOOP;
  -- chase_tenants uses id as the tenant key.
  ALTER TABLE chase_tenants ENABLE ROW LEVEL SECURITY;
  ALTER TABLE chase_tenants FORCE ROW LEVEL SECURITY;
  IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = current_schema() AND tablename = 'chase_tenants' AND policyname = 'chase_tenants_tenant_isolation') THEN
    CREATE POLICY chase_tenants_tenant_isolation ON chase_tenants
      USING (id = current_setting('app.tenant_id', true))
      WITH CHECK (id = current_setting('app.tenant_id', true));
  END IF;
  -- memberships: allow visibility inside the tenant.
  ALTER TABLE chase_memberships ENABLE ROW LEVEL SECURITY;
  ALTER TABLE chase_memberships FORCE ROW LEVEL SECURITY;
  IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = current_schema() AND tablename = 'chase_memberships' AND policyname = 'chase_memberships_tenant_isolation') THEN
    CREATE POLICY chase_memberships_tenant_isolation ON chase_memberships
      USING (tenant_id = current_setting('app.tenant_id', true))
      WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
  END IF;
END $$;

-- Minimal SECURITY DEFINER existence probe for River tenant fencing.
-- It returns only a boolean and exposes no tenant data.
CREATE OR REPLACE FUNCTION chase_tenant_exists(p_id TEXT) RETURNS BOOLEAN
LANGUAGE sql SECURITY DEFINER SET search_path = public AS $$
  SELECT EXISTS (SELECT 1 FROM chase_tenants WHERE id = p_id)
$$;
GRANT EXECUTE ON FUNCTION chase_tenant_exists(TEXT) TO PUBLIC;
