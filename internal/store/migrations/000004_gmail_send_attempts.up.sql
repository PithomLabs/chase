-- Durable Gmail provider-attempt guard so a framework-level post-call
-- failure cannot leave an approved action silently pending without UNKNOWN
-- reconciliation evidence.

CREATE TABLE IF NOT EXISTS chase_gmail_send_attempts (
  tenant_id           TEXT NOT NULL,
  action_id           TEXT NOT NULL,
  effect_id           TEXT NOT NULL,
  outcome             TEXT NOT NULL CHECK (outcome IN ('provider_applied','unknown','not_applied')),
  provider_message_id TEXT NOT NULL DEFAULT '',
  thread_id           TEXT NOT NULL DEFAULT '',
  detail              TEXT NOT NULL DEFAULT '',
  created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, action_id),
  CONSTRAINT chase_gmail_attempts_tenant_fk
    FOREIGN KEY (tenant_id) REFERENCES chase_tenants(id) ON DELETE CASCADE,
  CONSTRAINT chase_gmail_attempts_action_fk
    FOREIGN KEY (tenant_id, action_id) REFERENCES chase_external_actions(tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS chase_gmail_attempts_outcome_idx
  ON chase_gmail_send_attempts(tenant_id, outcome, updated_at);

ALTER TABLE chase_gmail_send_attempts ENABLE ROW LEVEL SECURITY;
ALTER TABLE chase_gmail_send_attempts FORCE ROW LEVEL SECURITY;
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_policies
    WHERE schemaname = current_schema() AND tablename = 'chase_gmail_send_attempts'
      AND policyname = 'chase_gmail_send_attempts_tenant_isolation') THEN
    CREATE POLICY chase_gmail_send_attempts_tenant_isolation ON chase_gmail_send_attempts
      USING (tenant_id = current_setting('app.tenant_id', true))
      WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
  END IF;
END $$;
