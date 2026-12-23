SELECT 'incident_management.outbox missing forced RLS' AS violation
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_class c
    JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'incident_management'
      AND c.relname = 'outbox'
      AND c.relrowsecurity
      AND c.relforcerowsecurity
)
UNION ALL
SELECT 'svc_incident_management has DELETE or TRUNCATE on incident_management.outbox' AS violation
WHERE has_table_privilege('svc_incident_management', 'incident_management.outbox', 'DELETE')
   OR has_table_privilege('svc_incident_management', 'incident_management.outbox', 'TRUNCATE');
