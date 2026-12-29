-- Seed chase-agent grants for the split proposal operations.
--
-- The signed deployment plan deliberately excludes the `seed`
-- operation, so grants for chase.agent.proposal.persist and
-- chase.approval.flow.start must arrive through the already
-- authorized `migrate` step. Inserts are per-tenant (identity is
-- tenant-local) and idempotent (re-grant un-revokes and bumps
-- version, mirroring fx.GrantStore.Grant). Guarded on the framework
-- grants table existing: on a chase-only fresh database the
-- framework schema is absent and seeding is a no-op (SeedDemo /
-- SeedLive grant through GrantStore instead).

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
    ON CONFLICT (tenant, subject, object, operation) DO UPDATE SET
      revoked_at = NULL, version = miniapp_effect_grants.version + 1;
    INSERT INTO miniapp_effect_grants (tenant, subject, object, operation, version, revoked_at)
    VALUES (t.id, 'chase-agent', 'op:chase.approval.flow.start', 'chase.proposal.submit', 1, NULL)
    ON CONFLICT (tenant, subject, object, operation) DO UPDATE SET
      revoked_at = NULL, version = miniapp_effect_grants.version + 1;
  END LOOP;
  PERFORM set_config('app.tenant_id', '', false);
END $$;
