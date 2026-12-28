-- Immutable scenario-revision registry (prompt9.1 F-01).
--
-- A dedicated registry row per (tenant, scenario, revision) separates
-- scenario identity from individual delivery records: many delivery
-- generations may reference one revision, and the composite foreign
-- key from chase_corpus_sends guarantees a delivery can only be
-- recorded against a registered revision. Registration is insert-only
-- in the application (ON CONFLICT DO NOTHING plus digest comparison),
-- so a conflicting digest for the same revision is rejected by
-- EnsureCorpusRun rather than silently accepted.
--
-- Historical chase_corpus_sends rows written before migration 000006
-- carry NULL scenario identity and are exempt (composite FKs do not
-- constrain rows with any NULL component). The both-or-none CHECK
-- enforces the approved safeguard: scenario_id and
-- scenario_revision are either both NULL (historical) or both
-- populated (every new delivery row).

CREATE TABLE IF NOT EXISTS chase_scenario_revisions (
  tenant_id          TEXT NOT NULL REFERENCES chase_tenants(id) ON DELETE CASCADE,
  scenario_id        TEXT NOT NULL,
  scenario_revision  INT  NOT NULL CHECK (scenario_revision >= 1),
  content_digest     TEXT NOT NULL CHECK (char_length(content_digest) = 64),
  digest_algorithm   TEXT NOT NULL,
  created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, scenario_id, scenario_revision)
);

ALTER TABLE chase_scenario_revisions ENABLE ROW LEVEL SECURITY;
ALTER TABLE chase_scenario_revisions FORCE ROW LEVEL SECURITY;
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_policies
    WHERE schemaname = current_schema() AND tablename = 'chase_scenario_revisions'
      AND policyname = 'chase_scenario_revisions_tenant_isolation') THEN
    CREATE POLICY chase_scenario_revisions_tenant_isolation ON chase_scenario_revisions
      USING (tenant_id = current_setting('app.tenant_id', true))
      WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
  END IF;
END $$;

ALTER TABLE chase_corpus_sends
  ADD CONSTRAINT chase_corpus_sends_identity_complete
  CHECK ((scenario_id IS NULL) = (scenario_revision IS NULL));

ALTER TABLE chase_corpus_sends
  ADD CONSTRAINT chase_corpus_sends_scenario_fk
  FOREIGN KEY (tenant_id, scenario_id, scenario_revision)
  REFERENCES chase_scenario_revisions(tenant_id, scenario_id, scenario_revision)
  ON DELETE CASCADE;
