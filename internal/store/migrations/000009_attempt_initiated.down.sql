-- Restores the 3-outcome check. Fails while 'initiated' rows exist
-- (by design: never silently rewrite attempt history).
ALTER TABLE chase_gmail_send_attempts DROP CONSTRAINT IF EXISTS chase_gmail_send_attempts_outcome_check;
ALTER TABLE chase_gmail_send_attempts ADD CONSTRAINT chase_gmail_send_attempts_outcome_check
  CHECK (outcome IN ('provider_applied','unknown','not_applied'));
