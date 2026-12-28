-- Separate scenario identity from content integrity on corpus
-- delivery records. Columns are intentionally nullable: historical
-- rows written before this migration keep scenario identity unknown
-- (NULL) rather than fabricated values. Every new row written through
-- EnsureCorpusRun must provide the complete identity triple
-- (scenario_id, scenario_revision, manifest_hash as content digest).
-- manifest_hash continues to store the content digest unchanged.

ALTER TABLE chase_corpus_sends
  ADD COLUMN IF NOT EXISTS scenario_id TEXT;

ALTER TABLE chase_corpus_sends
  ADD COLUMN IF NOT EXISTS scenario_revision INT;

CREATE INDEX IF NOT EXISTS chase_corpus_sends_identity_idx
  ON chase_corpus_sends(tenant_id, scenario_id, scenario_revision);
