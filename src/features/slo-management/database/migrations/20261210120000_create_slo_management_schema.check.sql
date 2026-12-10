DO $$
DECLARE
    tbl_count INT;
    rls_count INT;
BEGIN
    SELECT count(*) INTO tbl_count
    FROM information_schema.tables
    WHERE table_schema = 'slo_management'
      AND table_name IN (
          'tenant_ref',
          'slo_definitions',
          'slo_evaluations',
          'slo_alert_dispatches',
          'error_budget_freezes',
          'budget_overrides',
          'slo_monthly_scorecards',
          'slo_outbox_events',
          'processed_events'
      );
    IF tbl_count <> 9 THEN
        RAISE EXCEPTION 'expected 9 tables in slo_management schema, found %', tbl_count;
    END IF;

    SELECT count(*) INTO rls_count
    FROM pg_class c
    JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'slo_management'
      AND c.relkind = 'r'
      AND c.relrowsecurity = TRUE
      AND c.relforcerowsecurity = TRUE;
    IF rls_count <> 9 THEN
        RAISE EXCEPTION 'expected 9 tables with ENABLE+FORCE RLS in slo_management, found %', rls_count;
    END IF;
END
$$;
