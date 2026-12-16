-- Fails when any tenant-scoped disaster_recovery table is missing forced row level security or its policy.
DO $$
DECLARE
    missing TEXT;
BEGIN
    SELECT string_agg(t, ', ') INTO missing
    FROM unnest(ARRAY['dr_plans', 'dr_incidents', 'dr_failover_operations', 'dr_drill_runs',
                      'dr_drill_evidence', 'dr_restore_operations', 'dr_breakglass_grants']) AS t
    WHERE NOT EXISTS (
        SELECT 1 FROM pg_class c
        JOIN pg_namespace n ON n.oid = c.relnamespace
        JOIN pg_policy p ON p.polrelid = c.oid
        WHERE n.nspname = 'disaster_recovery' AND c.relname = t AND c.relrowsecurity AND c.relforcerowsecurity
    );
    IF missing IS NOT NULL THEN
        RAISE EXCEPTION 'row level security missing on: %', missing;
    END IF;
END $$;
