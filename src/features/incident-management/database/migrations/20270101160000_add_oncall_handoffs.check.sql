SELECT 'incident_management.' || t.name || ' missing forced RLS' AS violation
FROM (VALUES ('oncall_handoffs'), ('oncall_handoff_notes')) AS t(name)
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_class c
    JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'incident_management'
      AND c.relname = t.name
      AND c.relrowsecurity
      AND c.relforcerowsecurity
);
