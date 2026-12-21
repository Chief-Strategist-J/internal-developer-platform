SELECT 'is_trans_scan_fk missing ON DELETE RESTRICT' AS violation
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_constraint
    WHERE conname = 'is_trans_scan_fk'
      AND conrelid = 'image_security.image_scan_transitions'::regclass
      AND confdeltype = 'r'
      AND convalidated
)
UNION ALL
SELECT 'image_security.outbox missing forced RLS' AS violation
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_class c
    JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'image_security'
      AND c.relname = 'outbox'
      AND c.relrowsecurity
      AND c.relforcerowsecurity
)
UNION ALL
SELECT 'svc_image_security has DELETE or TRUNCATE on image_security.outbox' AS violation
WHERE has_table_privilege('svc_image_security', 'image_security.outbox', 'DELETE')
   OR has_table_privilege('svc_image_security', 'image_security.outbox', 'TRUNCATE');
