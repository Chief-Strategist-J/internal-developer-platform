SET lock_timeout = '3s';
SET statement_timeout = '5min';

DO $$
DECLARE
    t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY['dr_plans', 'dr_incidents', 'dr_failover_operations', 'dr_drill_runs',
                             'dr_drill_evidence', 'dr_restore_operations', 'dr_breakglass_grants'] LOOP
        EXECUTE format('DROP POLICY IF EXISTS %I ON disaster_recovery.%I', t || '_tenant_isolation', t);
        EXECUTE format('ALTER TABLE disaster_recovery.%I NO FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE disaster_recovery.%I DISABLE ROW LEVEL SECURITY', t);
    END LOOP;
END $$;
