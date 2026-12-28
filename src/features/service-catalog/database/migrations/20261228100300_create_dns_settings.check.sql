SELECT 'service_catalog.dns_settings missing or RLS not forced' AS violation
WHERE NOT EXISTS (SELECT 1 FROM pg_class WHERE oid = to_regclass('service_catalog.dns_settings') AND relforcerowsecurity);
