-- Remove only the grants this migration seeded. Guarded on the
-- framework grants table existing (chase-only databases skip).
DO $$
DECLARE
  t RECORD;
BEGIN
  IF to_regclass('miniapp_effect_grants') IS NULL THEN
    RETURN;
  END IF;
  FOR t IN SELECT id FROM chase_tenants LOOP
    PERFORM set_config('app.tenant_id', t.id, false);
    DELETE FROM miniapp_effect_grants
    WHERE tenant = t.id AND subject = 'chase-agent'
      AND object IN ('op:chase.agent.proposal.persist', 'op:chase.approval.flow.start')
      AND operation = 'chase.proposal.submit';
  END LOOP;
  PERFORM set_config('app.tenant_id', '', false);
END $$;
