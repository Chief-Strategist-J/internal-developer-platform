-- migration:      20261210130000
-- description:    enable and force row level security on every tenant-scoped disaster_recovery table
-- author:         platform-core
-- date:           2026-12-10T13:00:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- lock_impact:    ALTER TABLE on 7 small disaster_recovery tables, 3s lock_timeout
-- replica_impact: negligible
-- backfill:       none
-- compatibility:  requires the app version that sets app.current_tenant_id per transaction
-- reason:         close DC-72 and DC-73 tenant isolation gap
-- entity:         disaster_recovery.*
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         FORCE RLS | POLICY

SET lock_timeout = '3s';
SET statement_timeout = '5min';

DO $$
DECLARE
    t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY['dr_plans', 'dr_incidents', 'dr_failover_operations', 'dr_drill_runs',
                             'dr_drill_evidence', 'dr_restore_operations', 'dr_breakglass_grants'] LOOP
        EXECUTE format('ALTER TABLE disaster_recovery.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE disaster_recovery.%I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('DROP POLICY IF EXISTS %I ON disaster_recovery.%I', t || '_tenant_isolation', t);
        EXECUTE format($policy$CREATE POLICY %I ON disaster_recovery.%I
            USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid OR current_setting('app.statement_scope', true) = 'platform')
            WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid OR current_setting('app.statement_scope', true) = 'platform')$policy$,
            t || '_tenant_isolation', t);
    END LOOP;
END $$;
