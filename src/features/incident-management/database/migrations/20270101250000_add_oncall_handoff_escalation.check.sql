SELECT 'incident_management.oncall_handoff_settings missing forced RLS' AS violation
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_class c
    JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'incident_management'
      AND c.relname = 'oncall_handoff_settings'
      AND c.relrowsecurity
      AND c.relforcerowsecurity
);
