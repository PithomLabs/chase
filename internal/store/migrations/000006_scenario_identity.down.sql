DROP INDEX IF EXISTS chase_corpus_sends_identity_idx;

ALTER TABLE chase_corpus_sends
  DROP COLUMN IF EXISTS scenario_revision;

ALTER TABLE chase_corpus_sends
  DROP COLUMN IF EXISTS scenario_id;
