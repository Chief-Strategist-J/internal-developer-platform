SELECT 'service_catalog.domain_dns_record_values missing or RLS not forced' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class WHERE oid = to_regclass('service_catalog.domain_dns_record_values') AND relforcerowsecurity
);
