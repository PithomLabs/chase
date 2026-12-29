-- Application-level logical Gmail threading + sync failure recovery.
--
-- Provider thread IDs remain the provenance of record and are never
-- rewritten. logical_thread_id carries the versioned corpus's logical
-- conversation identity (thread_group from chase_corpus_sends), used
-- only to group messages that Gmail delivered as separate provider
-- threads. Backfill is authoritative: only corpus delivery records
-- (provider_message_id mapping) can set it — never subject/sender/time
-- heuristics.
--
-- chase_gmail_sync_failures records per-message fetch failures so a
-- failed message stays retry-eligible on the next sync instead of
-- being lost when a listing window moves past it.

ALTER TABLE chase_gmail_messages
  ADD COLUMN IF NOT EXISTS logical_thread_id TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS corpus_seq INT NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS chase_gmail_messages_logical_idx
  ON chase_gmail_messages(tenant_id, logical_thread_id)
  WHERE logical_thread_id <> '';

CREATE TABLE IF NOT EXISTS chase_gmail_sync_failures (
  tenant_id     TEXT NOT NULL,
  gmail_id      TEXT NOT NULL,
  error_class   TEXT NOT NULL DEFAULT '',
  attempts      INT NOT NULL DEFAULT 1,
  last_failed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, gmail_id),
  CONSTRAINT chase_gmail_sync_failures_tenant_fk
    FOREIGN KEY (tenant_id) REFERENCES chase_tenants(id) ON DELETE CASCADE
);

DO $$
DECLARE
  tbl TEXT := 'chase_gmail_sync_failures';
  pol TEXT := 'chase_gmail_sync_failures_tenant_isolation';
BEGIN
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', tbl);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', tbl);
  IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = current_schema() AND tablename = tbl AND policyname = pol) THEN
    EXECUTE format('CREATE POLICY %I ON %I USING (tenant_id = current_setting(''app.tenant_id'', true)) WITH CHECK (tenant_id = current_setting(''app.tenant_id'', true))', pol, tbl);
  END IF;
END $$;

-- Authoritative backfill from corpus delivery records (latest
-- generation per manifest). Rows with no corpus record (e.g.
-- manually sent messages) keep logical_thread_id=''.
UPDATE chase_gmail_messages g
SET logical_thread_id = cs.thread_group, corpus_seq = cs.seq
FROM chase_corpus_sends cs
WHERE cs.tenant_id = g.tenant_id
  AND cs.provider_message_id = g.id
  AND cs.status = 'applied'
  AND cs.thread_group <> ''
  AND cs.generation = (
    SELECT max(cs2.generation) FROM chase_corpus_sends cs2
    WHERE cs2.tenant_id = cs.tenant_id AND cs2.manifest_hash = cs.manifest_hash
  )
  AND g.logical_thread_id = '';
