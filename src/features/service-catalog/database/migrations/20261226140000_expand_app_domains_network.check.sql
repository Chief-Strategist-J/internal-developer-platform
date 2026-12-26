SELECT col AS missing_object
FROM unnest(ARRAY['gateway_public_id','dns_provider','dns_zone_ref','cloud_connection_public_id']) AS col
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'service_catalog' AND table_name = 'app_domains' AND column_name = col
);
