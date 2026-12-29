-- RC corrections C1: durable pre-dispatch retention anchor.
-- The 'initiated' outcome marks an attempt row created BEFORE the
-- first provider dispatch; its created_at is the immutable
-- first-attempt timestamp the 24h idempotency-retention guard
-- reads. Later outcome upserts never modify created_at.

ALTER TABLE chase_gmail_send_attempts DROP CONSTRAINT IF EXISTS chase_gmail_send_attempts_outcome_check;
ALTER TABLE chase_gmail_send_attempts ADD CONSTRAINT chase_gmail_send_attempts_outcome_check
  CHECK (outcome IN ('provider_applied','unknown','not_applied','initiated'));
