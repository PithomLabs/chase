-- Forward-only in practice: dropping consumption receipts while
-- tokens are live would re-open replay windows. Guarded to fail
-- while any unexpired receipt exists.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM chase_service_token_consumptions WHERE expires_at > now()) THEN
    RAISE EXCEPTION 'cannot drop chase_service_token_consumptions with unexpired receipts';
  END IF;
END $$;

DROP TABLE IF EXISTS chase_service_token_consumptions;
