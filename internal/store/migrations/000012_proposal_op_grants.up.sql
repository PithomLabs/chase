-- Seed chase-agent grants for the split proposal operations.
--
-- The signed deployment plan deliberately excludes the `seed`
-- operation, so grants for chase.agent.proposal.persist and
-- chase.approval.flow.start must arrive through the already
-- authorized `migrate` step. Inserts are per-tenant (identity is
-- tenant-local) and conflict-preserving: ON CONFLICT DO NOTHING
-- never modifies a pre-existing row, so a deliberately revoked
-- grant stays revoked (fail closed) and an active grant keeps its
-- version/history. Guarded on the framework grants table existing:
-- production order (host.migrate) runs fx migrations before chase
-- migrations, so the table is present there; on a chase-only fresh
-- database it is absent and seeding is a no-op (SeedDemo / SeedLive
-- grant through GrantStore instead).

DO $$
DECLARE
  t RECORD;
BEGIN
  IF to_regclass('miniapp_effect_grants') IS NULL THEN
    RAISE NOTICE 'miniapp_effect_grants absent; grant seeding deferred to seed paths';
    RETURN;
  END IF;
  FOR t IN SELECT id FROM chase_tenants LOOP
    PERFORM set_config('app.tenant_id', t.id, false);
    INSERT INTO miniapp_effect_grants (tenant, subject, object, operation, version, revoked_at)
    VALUES (t.id, 'chase-agent', 'op:chase.agent.proposal.persist', 'chase.proposal.submit', 1, NULL)
    ON CONFLICT (tenant, subject, object, operation) DO NOTHING;
    INSERT INTO miniapp_effect_grants (tenant, subject, object, operation, version, revoked_at)
    VALUES (t.id, 'chase-agent', 'op:chase.approval.flow.start', 'chase.proposal.submit', 1, NULL)
    ON CONFLICT (tenant, subject, object, operation) DO NOTHING;
  END LOOP;
  PERFORM set_config('app.tenant_id', '', false);
END $$;
