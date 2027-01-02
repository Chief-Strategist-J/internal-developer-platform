SELECT 'decision record tables missing or without forced row level security' AS violation
WHERE (
    SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'deployment_orchestrator' AND c.relname IN ('decision_records', 'decision_voters')
      AND c.relrowsecurity AND c.relforcerowsecurity
) <> 2;
