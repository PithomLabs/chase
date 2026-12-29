-- Forward-only by design (director review, Issue #1): grant rows
-- seeded here are indistinguishable from rows later re-granted by
-- seed paths or pre-existing operator state, so a rollback cannot
-- prove ownership of any row it might delete. Deleting ambiguous
-- authorization rows could erase legitimate grant/revocation
-- history. The down migration therefore refuses explicitly; remove
-- grants manually per tenant if ever required.
DO $$
BEGIN
  RAISE EXCEPTION 'migration 000012 is forward-only: grant rows cannot be proven migration-owned';
END $$;
