DROP TABLE IF EXISTS chase_token_nonces;
DROP INDEX IF EXISTS chase_evidence_refs_run_idx;
ALTER TABLE chase_evidence_refs DROP COLUMN IF EXISTS run_id;
DROP TABLE IF EXISTS chase_gmail_thread_bindings;
