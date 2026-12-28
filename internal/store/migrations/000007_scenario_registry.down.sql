-- Down of 000007: remove the delivery FK and completeness CHECK,
-- then the registry table. Historical NULL-identity rows are
-- unaffected; identity-bearing rows keep their recorded values.

ALTER TABLE chase_corpus_sends
  DROP CONSTRAINT IF EXISTS chase_corpus_sends_scenario_fk;

ALTER TABLE chase_corpus_sends
  DROP CONSTRAINT IF EXISTS chase_corpus_sends_identity_complete;

DROP TABLE IF EXISTS chase_scenario_revisions;
