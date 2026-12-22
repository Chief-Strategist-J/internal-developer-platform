SELECT 'service_catalog.app_domains missing FORCE RLS' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'service_catalog' AND c.relname = 'app_domains'
      AND c.relrowsecurity AND c.relforcerowsecurity
)
UNION ALL
SELECT 'sc_ssl_domain_fk missing ON DELETE RESTRICT' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_constraint
    WHERE conname = 'sc_ssl_domain_fk'
      AND conrelid = 'service_catalog.ssl_certificates'::regclass
      AND confdeltype = 'r'
      AND convalidated
);
