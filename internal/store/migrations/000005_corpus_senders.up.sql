-- Controlled corpus sender connections beside the receiver mailbox:
-- one row per (tenant, mailbox_role) where role is 'receiver' (the
-- existing Owner mailbox, default for pre-existing rows) or a demo
-- corpus sender role ('client', 'distractor', 'ap'). Sender rows hold
-- their own vaulted refresh tokens and verified mailbox identity, and
-- are used only by the dedicated corpus delivery workflow.

ALTER TABLE chase_gmail_connections
  ADD COLUMN IF NOT EXISTS mailbox_role TEXT NOT NULL DEFAULT 'receiver';

ALTER TABLE chase_gmail_connections
  DROP CONSTRAINT IF EXISTS chase_gmail_connections_pkey;

ALTER TABLE chase_gmail_connections
  ADD PRIMARY KEY (tenant_id, mailbox_role);

-- Sender OAuth flows use their own state kind so their callbacks can
-- never be confused with the receiver mailbox flow.
ALTER TABLE chase_oauth_states
  DROP CONSTRAINT IF EXISTS chase_oauth_states_kind_check;

ALTER TABLE chase_oauth_states
  ADD CONSTRAINT chase_oauth_states_kind_check
  CHECK (kind IN ('oidc', 'gmail', 'gmail_sender'));

-- Durable per-message corpus delivery attempts. One row per manifest
-- message per delivery generation; effect_id is the idempotency key
-- the Gmail send capability records outcomes against, so an ambiguous
-- result is reconciled by Message-ID search before any retry.
CREATE TABLE IF NOT EXISTS chase_corpus_sends (
  tenant_id           TEXT NOT NULL,
  manifest_hash       TEXT NOT NULL,
  generation          INT NOT NULL,
  seq                 INT NOT NULL,
  sender_role         TEXT NOT NULL,
  sender_email        TEXT NOT NULL DEFAULT '',
  recipient           TEXT NOT NULL DEFAULT '',
  subject             TEXT NOT NULL DEFAULT '',
  thread_group        TEXT NOT NULL DEFAULT '',
  effect_id           TEXT NOT NULL,
  message_id_header   TEXT NOT NULL DEFAULT '',
  status              TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending', 'applied', 'not_applied', 'unknown')),
  provider_message_id TEXT NOT NULL DEFAULT '',
  provider_thread_id  TEXT NOT NULL DEFAULT '',
  detail              TEXT NOT NULL DEFAULT '',
  attempt_count       INT NOT NULL DEFAULT 0,
  created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, manifest_hash, generation, seq),
  CONSTRAINT chase_corpus_sends_effect_unique UNIQUE (tenant_id, effect_id),
  CONSTRAINT chase_corpus_sends_tenant_fk
    FOREIGN KEY (tenant_id) REFERENCES chase_tenants(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS chase_corpus_sends_run_idx
  ON chase_corpus_sends(tenant_id, manifest_hash, generation, status);

ALTER TABLE chase_corpus_sends ENABLE ROW LEVEL SECURITY;
ALTER TABLE chase_corpus_sends FORCE ROW LEVEL SECURITY;
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_policies
    WHERE schemaname = current_schema() AND tablename = 'chase_corpus_sends'
      AND policyname = 'chase_corpus_sends_tenant_isolation') THEN
    CREATE POLICY chase_corpus_sends_tenant_isolation ON chase_corpus_sends
      USING (tenant_id = current_setting('app.tenant_id', true))
      WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
  END IF;
END $$;
