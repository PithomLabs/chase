-- Forward-only in practice while sync failures are outstanding or
-- logical associations are in use. Guarded to fail while either exists.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM chase_gmail_sync_failures) THEN
    RAISE EXCEPTION 'cannot drop chase_gmail_sync_failures with recorded failures';
  END IF;
  IF EXISTS (SELECT 1 FROM chase_gmail_messages WHERE logical_thread_id <> '') THEN
    RAISE EXCEPTION 'cannot drop logical_thread_id while associations exist';
  END IF;
END $$;

DROP TABLE IF EXISTS chase_gmail_sync_failures;
DROP INDEX IF EXISTS chase_gmail_messages_logical_idx;
ALTER TABLE chase_gmail_messages
  DROP COLUMN IF EXISTS logical_thread_id,
  DROP COLUMN IF EXISTS corpus_seq;
